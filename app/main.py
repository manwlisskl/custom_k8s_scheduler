import kopf
import yaml
import logging
import threading
import sys
from flask import Flask, jsonify, request
from validator import validate_runtime_spec, validate_structure, SCHEMA
import os
import requests
 
# === Global Logger Setup ===
logger = logging.getLogger("runtime-policy-operator")
logger.setLevel(logging.INFO)
handler = logging.StreamHandler(sys.stdout)  # Send logs to stdout (for kubectl logs)
formatter = logging.Formatter('%(asctime)s - %(levelname)s - %(message)s')
handler.setFormatter(formatter)
logger.addHandler(handler)

validation_summary = {}  # Tracks per-policy validation result
validation_log_map = {}  # Maps policy name → list of logs
 
# === Global Log Storage for Flask API ===
validation_logs = []
 
# === Flask App Setup ===
app = Flask("Application Policy Validator")

@app.route('/deployments/<namespace>/<deployment>/policies', methods=['GET'])
def get_policies_for_deployment(namespace, deployment):
    try:
        # Check if user asked for summary
        summary_mode = request.args.get("summary", "false").lower() == "true"

        # === Get Deployment Labels ===
        k8s_host = f"https://{os.environ['KUBERNETES_SERVICE_HOST']}:{os.environ['KUBERNETES_SERVICE_PORT']}"
        token_path = "/var/run/secrets/kubernetes.io/serviceaccount/token"
        ca_path = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"

        with open(token_path, 'r') as f:
            token = f.read()

        headers = {
            "Authorization": f"Bearer {token}",
            "Accept": "application/json"
        }

        # Get Deployment metadata
        deploy_url = f"{k8s_host}/apis/apps/v1/namespaces/{namespace}/deployments/{deployment}"
        resp = requests.get(deploy_url, headers=headers, verify=ca_path)
        if resp.status_code != 200:
            return jsonify({"error": f"Deployment not found: {resp.text}"}), 404

        deploy_labels = resp.json().get("metadata", {}).get("labels", {})

        # === Get All RuntimePolicies ===
        policy_url = f"{k8s_host}/apis/enact.eu/v1alpha1/namespaces/{namespace}/runtimepolicies"
        resp = requests.get(policy_url, headers=headers, verify=ca_path)
        if resp.status_code != 200:
            return jsonify({"error": f"Failed to fetch RuntimePolicies: {resp.text}"}), 500

        all_policies = resp.json().get("items", [])

        # === Filter out invalid RuntimePolicies ===
        valid_policies = []
        for policy in all_policies:
            status = policy.get("status", {})
            validation_result = status.get("validation")

            if validation_result == "success":
                valid_policies.append(policy)
            # Do not log again — validation messages are logged in Kopf handlers

        # === Match valid policies against Deployment labels ===
        matched = []
        for policy in valid_policies:
            try:
                spec = policy.get("spec", {})
                app = spec.get("application", {})
                match_labels = app.get("matchLabels", {})

                if all(k in deploy_labels and deploy_labels[k] == v for k, v in match_labels.items()):
                    if summary_mode:
                        matched.append({
                            "name": policy.get("metadata", {}).get("name"),
                            "namespace": policy.get("metadata", {}).get("namespace"),
                            "matchLabels": match_labels,
                            "summary": {
                                "cpu": app.get("performance", {}).get("cpu", {}),
                                "gpu": app.get("performance", {}).get("hardware", {}).get("gpu", {}),
                                "ram": app.get("performance", {}).get("ram", {}),
                                "storage": app.get("data_storage", {}),
                                "network": app.get("network", {}).get("capacity", {}),
                                "security": app.get("security", {}),
                                "privacy": app.get("privacy", {}),
                            }
                        })
                    else:
                        matched.append(policy)
            except Exception as e:
                logger.error(f"Error while matching policy '{policy.get('metadata', {}).get('name')}': {e}")

        if not matched:
            return jsonify({"message": f"No policies matched for deployment '{deployment}'."}), 200

        return jsonify({"matched_policies": matched}), 200

    except Exception as e:
        logger.error(f"Internal error in policy matcher: {e}")
        return jsonify({"error": "Internal server error"}), 500      
   
@app.route('/healthz')
def healthz():
    return jsonify({"status": "ok"})
 
@app.route('/check', methods=['POST'])
def check_application_policy():
    if request.method == 'POST':
        try:
            yaml_data = request.get_data(as_text=True)
            yaml_content = yaml.safe_load(yaml_data)
            validate_structure(yaml_content, SCHEMA, 1)
            return "Application Policy is valid", 200
        except ValueError as v:
            return f"Error: {str(v)}", 400
        except Exception as e:
            return f"Internal Error {str(e)}", 500
 
@app.route('/logs', methods=['GET'])
def get_validation_logs():
    return jsonify(validation_logs)
 
def run_flask_app():
    app.run(host='0.0.0.0', port=8080, debug=False, use_reloader=False)
 
# === Kopf Handlers ===
 
@kopf.on.startup()
def startup(**_):
    logger.info("ENACT Runtime Policy Operator is starting")
    flask_thread = threading.Thread(target=run_flask_app)
    flask_thread.daemon = True
    flask_thread.start()
    logger.info("Flask API server thread started.")

'''
@kopf.on.create('runtimepolicies.enact.eu', version='v1alpha1')
def validate_on_create(spec, name, namespace, patch, **kwargs):
    message = f"[INSERT] RuntimePolicy '{name}' created in namespace '{namespace}'."
    logger.info(message)

    validation_summary[name] = "unknown"
    validation_log_map[name] = [message]

    try:
        logger.info(f"[TRACE] Starting validation for '{name}'")
        validation_log_map[name].append(f"[TRACE] Starting validation for '{name}'")
        
        validate_runtime_spec(dict(spec), name, logger)

        logger.info(f"[TRACE] Finished validation logic for '{name}'")
        validation_log_map[name].append(f"[TRACE] Finished validation logic for '{name}'")

        success_message = f"Validation passed for RuntimePolicy '{name}'."
        summary_message = f"Valid policy found: {name}"

        patch.status['validation'] = "success"
        validation_summary[name] = "success"

        logger.info(success_message)
        logger.info(summary_message)

        validation_log_map[name].append(success_message)
        validation_log_map[name].append(summary_message)

    except ValueError as e:
        validation_summary[name] = "failed"
        patch.status['validation'] = f"failed: {str(e)}"

        skip_message = f"Skipping invalid policy '{name}' due to failed validation: {e}"
        logger.warning(skip_message)
        validation_log_map[name].append(skip_message)

    finally:
        logger.info("=== RuntimePolicy Validation Summary ===")
        for policy_name, result in validation_summary.items():
            logger.info(f"- {policy_name}: {result}")
            for line in validation_log_map.get(policy_name, []):
                logger.info(f"  {line}")
        logger.info("========================================")



@kopf.on.update('runtimepolicies.enact.eu', version='v1alpha1')
def on_update(spec, name, namespace, patch, **kwargs):
    message = f"[UPDATE] RuntimePolicy '{name}' updated in namespace '{namespace}'."
    logger.info(message)

    validation_summary[name] = "unknown"
    validation_log_map[name] = [message]

    try:
        logger.info(f"[TRACE] Starting validation for updated policy '{name}'")
        validation_log_map[name].append(f"[TRACE] Starting validation for updated policy '{name}'")
        
        validate_runtime_spec(dict(spec), name, logger)

        logger.info(f"[TRACE] Finished validation logic for updated policy '{name}'")
        validation_log_map[name].append(f"[TRACE] Finished validation logic for updated policy '{name}'")

        success_message = f"Updated spec passed validation for RuntimePolicy '{name}'."
        summary_message = f"Valid policy found: {name}"

        patch.status['validation'] = "success"
        validation_summary[name] = "success"

        logger.info(success_message)
        logger.info(summary_message)

        validation_log_map[name].append(success_message)
        validation_log_map[name].append(summary_message)

    except ValueError as e:
        validation_summary[name] = "failed"
        patch.status['validation'] = "failure"

        skip_message = f"Skipping invalid policy '{name}' due to failed validation:\n{e}"
        logger.warning(skip_message)
        validation_log_map[name].append(skip_message)

    finally:
        logger.info("=== RuntimePolicy Validation Summary ===")
        for policy_name, result in validation_summary.items():
            logger.info(f"- {policy_name}: {result}")
            for line in validation_log_map.get(policy_name, []):
                logger.info(f"  {line}")
        logger.info("========================================")

''' 
@kopf.on.create('runtimepolicies.enact.eu', version='v1alpha1')
def validate_on_create(spec, name, namespace, patch, **kwargs):
    message = f"[INSERT] RuntimePolicy '{name}' created in namespace '{namespace}'."
    logger.info(message)
    validation_log_map.setdefault(name, []).append(message)

    try:
        logger.info(f"[TRACE] Starting validation for '{name}'")
        validate_runtime_spec(dict(spec), name, logger)
        logger.info(f"[TRACE] Finished validation logic for '{name}'")

        success_msg = f"Validation passed for RuntimePolicy '{name}'."
        summary_msg = f"Valid policy found: {name}"

        patch.status['validation'] = "success"
        validation_summary[name] = "success"

        logger.info(success_msg)
        logger.info(summary_msg)

        validation_log_map[name].append(success_msg)
        validation_log_map[name].append(summary_msg)

    except ValueError as e:
        validation_summary[name] = "failure"
        validation_log_map[name] = validation_log_map.get(name, [])
        
        log_header = f"Validation failed for '{name}':"
        skip_message = f"Skipping invalid policy '{name}' due to failed validation:\n{log_header}\n{e}"

        logger.warning(skip_message)
        validation_log_map[name].append(skip_message)

        patch.status['validation'] = f"failed: {str(e)}"
        raise kopf.PermanentError(f"Validation failed: {e}")

    finally:
        print_final_validation_summary()

@kopf.on.update('runtimepolicies.enact.eu', version='v1alpha1')
def on_update(spec, name, namespace, patch, **kwargs):
    message = f"[UPDATE] RuntimePolicy '{name}' updated in namespace '{namespace}'."
    logger.info(message)
    validation_log_map.setdefault(name, []).append(message)

    try:
        validate_runtime_spec(dict(spec), name, logger)

        success_msg = f"Updated spec passed validation for RuntimePolicy '{name}'."
        summary_msg = f"Valid policy found: {name}"

        patch.status['validation'] = "success"
        validation_summary[name] = "success"

        logger.info(success_msg)
        logger.info(summary_msg)

        validation_log_map[name].append(success_msg)
        validation_log_map[name].append(summary_msg)

    except ValueError as e:
        validation_summary[name] = "failure"
        validation_log_map[name] = validation_log_map.get(name, [])
        
        log_header = f"Validation failed for '{name}':"
        skip_message = f"Skipping invalid policy '{name}' due to failed validation:\n{log_header}\n{e}"

        logger.warning(skip_message)
        validation_log_map[name].append(skip_message)

        patch.status['validation'] = f"failed: {str(e)}"
        raise kopf.PermanentError(f"Validation failed: {e}")


    finally:
        print_final_validation_summary()


 
@kopf.on.delete('runtimepolicies.enact.eu', version='v1alpha1')
def on_delete(name, namespace, **kwargs):
    message = f"[DELETE] RuntimePolicy '{name}' deleted from namespace '{namespace}'."
    logger.info(message)
    validation_log_map.setdefault(name, []).append(message)
    
# === Final Validation Summary ===
def print_final_validation_summary():
    logger.info("\n========= RuntimePolicy Validation Report =========")

    for status in ("success", "failure"):
        logger.info(f"\n--- Policies with status: {status.upper()} ---")
        for policy_name, result in validation_summary.items():
            if result == status:
                logger.info(f"\n{policy_name}:")
                for line in validation_log_map.get(policy_name, []):
                    logger.info(line)

    logger.info("===================================================")
 
# === Main Entrypoint ===
if __name__ == "__main__":
    kopf.run(standalone=True, clusterwide=True)
