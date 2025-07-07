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
            policy_name = policy["metadata"]["name"]

            if validation_result == "success":
                logger.info(f"[✓] Valid policy found: {policy_name}")
                valid_policies.append(policy)
            else:
                logger.warning(f"[✗] Skipping invalid policy '{policy_name}' due to failed validation: {validation_result}")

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
                logger.error(f"[✗] Error while matching policy '{policy.get('metadata', {}).get('name')}': {e}")

        # Return result outside the loop and try
        if not matched:
            return jsonify({"message": f"No policies matched for deployment '{deployment}'."}), 200

        return jsonify({"matched_policies": matched}), 200

    except Exception as e:
        logger.error(f"[✗] Internal error in policy matcher: {e}")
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
    logger.info("Starting Flask API server on port 8080...")
    app.run(host='0.0.0.0', port=8080, debug=False, use_reloader=False)
 
# === Kopf Handlers ===
 
@kopf.on.startup()
def startup(**_):
    logger.info("🚀 ENACT Runtime Policy Operator is starting...")
    flask_thread = threading.Thread(target=run_flask_app)
    flask_thread.daemon = True
    flask_thread.start()
    logger.info("✅ Flask API server thread started.")
 
@kopf.on.create('runtimepolicies.enact.eu', version='v1alpha1')
def validate_on_create(spec, name, namespace, patch, logger, **kwargs):
    message = f"[INSERT] RuntimePolicy '{name}' created in namespace '{namespace}'."
    logger.info(message)
    validation_logs.append(message)

    try:
        validate_runtime_spec(dict(spec), name, logger)
        success_message = f"[✓] Validation passed for RuntimePolicy '{name}'."
        logger.info(success_message)
        validation_logs.append(success_message)

        # ✅ Update status
        patch.status['validation'] = "success"
        logger.info(f"📌 Patch status update requested: {patch.status}")


    except ValueError as e:
        error_message = f"[✗] Validation failed for '{name}': {e}"
        logger.error(error_message)
        validation_logs.append(error_message)

        # ❌ Still patch status even on error
        patch.status['validation'] = f"failed: {str(e)}"
        logger.info(f"📌 Patch status update requested: {patch.status}")
        raise kopf.PermanentError(f"Validation failed: {e}")
    
@kopf.on.update('runtimepolicies.enact.eu', version='v1alpha1')
def on_update(spec, name, namespace, patch, logger, **kwargs):
    message = f"[UPDATE] RuntimePolicy '{name}' updated in namespace '{namespace}'."
    logger.info(message)
    validation_logs.append(message)

    try:
        validate_runtime_spec(dict(spec), name, logger)
        success_message = f"[✓] Updated spec passed validation for RuntimePolicy '{name}'."
        logger.info(success_message)
        validation_logs.append(success_message)

        patch.status['validation'] = "success"

    except ValueError as e:
        error_message = f"[✗] Validation failed on update for '{name}': {e}"
        logger.error(error_message)
        validation_logs.append(error_message)

        patch.status['validation'] = f"failed: {str(e)}"
        raise kopf.PermanentError(f"Validation failed: {e}")
 
@kopf.on.delete('runtimepolicies.enact.eu', version='v1alpha1')
def on_delete(name, namespace, **kwargs):
    message = f"[DELETE] RuntimePolicy '{name}' deleted from namespace '{namespace}'."
    logger.info(message)
    validation_logs.append(message)
 
# === Main Entrypoint ===
if __name__ == "__main__":
    kopf.run(standalone=True, clusterwide=True)
