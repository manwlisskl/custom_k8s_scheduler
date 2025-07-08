import kopf
import yaml
import logging
import threading
import sys
import os
import requests
from flask import Flask, jsonify, request, abort
from validator import validate_runtime_spec, validate_structure, SCHEMA
from collections import defaultdict
from threading import Lock

# === Global Logger Setup ===
logger = logging.getLogger("runtime-policy-operator")
logger.setLevel(logging.INFO)
handler = logging.StreamHandler(sys.stdout)
formatter = logging.Formatter('%(asctime)s - %(levelname)s - %(message)s')
handler.setFormatter(formatter)
logger.addHandler(handler)

# === Thread-safe log storage ===
validation_summary = {}
validation_log_map = defaultdict(list)
log_lock = Lock()

# === Flask App Setup ===
app = Flask("Application Policy Validator")


def k8s_get(path, token, ca, timeout=5):
    host = f"https://{os.environ['KUBERNETES_SERVICE_HOST']}:{os.environ['KUBERNETES_SERVICE_PORT']}"
    headers = {"Authorization": f"Bearer {token}", "Accept": "application/json"}
    return requests.get(f"{host}{path}", headers=headers, verify=ca, timeout=timeout)


@app.route('/deployments/<namespace>/<deployment>/policies', methods=['GET'])
def get_policies_for_deployment(namespace, deployment):
    try:
        summary_mode = request.args.get("summary", "false").lower() == "true"
        token_path = "/var/run/secrets/kubernetes.io/serviceaccount/token"
        ca_path = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
        with open(token_path, 'r') as f:
            token = f.read()

        # Fetch deployment
        deploy_resp = k8s_get(
            f"/apis/apps/v1/namespaces/{namespace}/deployments/{deployment}",
            token, ca_path
        )
        if deploy_resp.status_code != 200:
            return jsonify({"error": f"Deployment not found: {deploy_resp.text}"}), 404

        deploy_labels = deploy_resp.json().get("metadata", {}).get("labels", {})

        # Fetch RuntimePolicies
        policy_resp = k8s_get(
            f"/apis/enact.eu/v1alpha1/namespaces/{namespace}/runtimepolicies",
            token, ca_path
        )
        if policy_resp.status_code != 200:
            return jsonify({"error": f"Failed to fetch RuntimePolicies: {policy_resp.text}"}), 500

        matched = []
        for policy in policy_resp.json().get("items", []):
            try:
                if policy.get("status", {}).get("validation") != "success":
                    continue
                spec = policy.get("spec", {})
                app_spec = spec.get("application", {})
                match_labels = app_spec.get("matchLabels", {})
                if not isinstance(match_labels, dict):
                    continue
                if all(deploy_labels.get(k) == v for k, v in match_labels.items()):
                    if summary_mode:
                        matched.append({
                            "name": policy.get("metadata", {}).get("name"),
                            "namespace": policy.get("metadata", {}).get("namespace"),
                            "matchLabels": match_labels,
                            "summary": {
                                "cpu": app_spec.get("performance", {}).get("cpu", {}),
                                "gpu": app_spec.get("performance", {}).get("hardware", {}).get("gpu", {}),
                                "ram": app_spec.get("performance", {}).get("ram", {}),
                                "storage": app_spec.get("data_storage", {}),
                                "network": app_spec.get("network", {}).get("capacity", {}),
                                "security": app_spec.get("security", {}),
                                "privacy": app_spec.get("privacy", {}),
                            }
                        })
                    else:
                        matched.append(policy)
            except Exception as e:
                logger.warning(f"Policy match failed for '{policy.get('metadata', {}).get('name')}': {e}")

        if not matched:
            return jsonify({"message": f"No policies matched for deployment '{deployment}'."}), 200
        return jsonify({"matched_policies": matched}), 200

    except Exception as e:
        logger.error(f"Internal error: {e}")
        return jsonify({"error": "Internal server error"}), 500


@app.route('/healthz')
def healthz():
    return jsonify({"status": "ok"})


@app.route('/check', methods=['POST'])
def check_application_policy():
    try:
        yaml_data = request.get_data(as_text=True)
        if len(yaml_data) > 100 * 1024:
            abort(413, "Payload too large")
        yaml_content = yaml.safe_load(yaml_data)
        validate_structure(yaml_content, SCHEMA, 1)
        return "Application Policy is valid", 200
    except ValueError as v:
        return f"Error: {str(v)}", 400
    except Exception as e:
        logger.exception("Unexpected error in /check")
        return f"Internal Error {str(e)}", 500


@app.route('/logs', methods=['GET'])
def get_validation_logs():
    with log_lock:
        policy = request.args.get("policy")
        if policy:
            return jsonify({policy: validation_log_map.get(policy, [])})
        return jsonify(dict(validation_log_map))


def run_flask_app():
    app.run(host='0.0.0.0', port=8080, debug=False, use_reloader=False)


@kopf.on.startup()
def startup(**_):
    logger.info("ENACT Runtime Policy Operator starting...")
    thread = threading.Thread(target=run_flask_app)
    thread.daemon = True
    thread.start()
    logger.info("Flask server started in background.")


def log_policy_result(name, messages, status, patch):
    with log_lock:
        validation_summary[name] = status

        # Avoid appending duplicate messages
        existing_messages = set(validation_log_map.get(name, []))
        new_messages = [msg for msg in messages if msg not in existing_messages]
        validation_log_map[name].extend(new_messages)

        # Update status
        patch.status['validation'] = status

        # Log just this policy's messages
        logger.info(f"=== Validation Report for '{name}' ({status}) ===")
        for line in new_messages:
            logger.info(f"  {line}")
        logger.info("==============================================")




@kopf.on.create('runtimepolicies.enact.eu', version='v1alpha1')
def validate_on_create(spec, name, namespace, status, patch, **kwargs):
    if status.get("validation") in ["success", "failure"] or status.get("validation", "").startswith("failed:"):
        logger.info(f"Skipping re-validation for '{name}', already processed.")
        return

    messages = [
        f"[INSERT] RuntimePolicy '{name}' created in namespace '{namespace}'.",
        f"[TRACE] Starting validation for '{name}'"
    ]
    try:
        validate_runtime_spec(dict(spec), name, logger)
        messages.append(f"[TRACE] Finished validation logic for '{name}'")
        messages.append(f"Validation passed for RuntimePolicy '{name}'.")
        log_policy_result(name, messages, "success", patch)
    except ValueError as e:
        error_lines = str(e).splitlines()
        messages.append(f"Skipping invalid policy '{name}' due to validation errors:")
        messages.extend(error_lines)
        log_policy_result(name, messages, f"failed: {error_lines[0]}", patch)




@kopf.on.update('runtimepolicies.enact.eu', version='v1alpha1')
def validate_on_update(spec, name, namespace, status, patch, **kwargs):
    if status.get("validation") in ["success", "failure"] or status.get("validation", "").startswith("failed:"):
        logger.info(f"Skipping re-validation for updated '{name}', already processed.")
        return

    messages = [
        f"[UPDATE] RuntimePolicy '{name}' updated in namespace '{namespace}'.",
        f"[TRACE] Starting validation for updated policy '{name}'"
    ]
    try:
        validate_runtime_spec(dict(spec), name, logger)
        messages.append(f"[TRACE] Finished validation logic for updated policy '{name}'")
        messages.append(f"Updated spec passed validation for RuntimePolicy '{name}'.")
        log_policy_result(name, messages, "success", patch)
    except ValueError as e:
        error_lines = str(e).splitlines()
        messages.append(f"Skipping invalid updated policy '{name}' due to validation errors:")
        messages.extend(error_lines)
        log_policy_result(name, messages, f"failed: {error_lines[0]}", patch)



@kopf.on.delete('runtimepolicies.enact.eu', version='v1alpha1')
def on_delete(name, namespace, **kwargs):
    logger.info(f"[DELETE] RuntimePolicy '{name}' deleted from namespace '{namespace}'.")
    with log_lock:
        validation_log_map.setdefault(name, []).append("[DELETE] policy deleted.")


if __name__ == "__main__":
    kopf.run(standalone=True, clusterwide=True)

