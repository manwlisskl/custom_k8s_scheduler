import kopf
import yaml
import logging
import threading
import sys
import os
import requests
import time

from fastapi import FastAPI, HTTPException, Request, Depends, Query
import uvicorn
from validator import validate_runtime_spec, validate_structure, SCHEMA
from collections import defaultdict, deque
from threading import Lock
import json

# === Global Logger Setup ===
logger = logging.getLogger("runtime-policy-operator")
logger.setLevel(logging.INFO)
handler = logging.StreamHandler(sys.stdout)
formatter = logging.Formatter('%(asctime)s - %(levelname)s - %(message)s')
handler.setFormatter(formatter)
logger.addHandler(handler)

# === Thread-safe log storage ===
LOG_LIMIT = 15  # <--- Set your desired limit here
validation_summary = {}
validation_log_map = defaultdict(lambda: deque(maxlen=LOG_LIMIT))
log_lock = Lock()

# === FastAPI App Setup ===
app = FastAPI(title="Application Policy Validator")

def k8s_get(path: str, token: str, ca: str, timeout: int = 5):
    host = f"https://{os.environ['KUBERNETES_SERVICE_HOST']}:{os.environ['KUBERNETES_SERVICE_PORT']}"
    headers = {"Authorization": f"Bearer {token}", "Accept": "application/json"}
    return requests.get(f"{host}{path}", headers=headers, verify=ca, timeout=timeout)


def log_policy_result(name, messages, status, patch):
    """
    Logs the validation result, adds messages to the in-memory deque,
    and reports whether old logs were rotated out.
    """
    with log_lock:
        validation_summary[name] = status

        # Get the specific deque for this policy
        log_deque = validation_log_map[name]
        
        # --- Start of new logic ---
        initial_len = len(log_deque)
        num_to_add = len(messages)

        # Add the new messages; the deque handles rotation automatically
        log_deque.extend(messages)
        
        final_len = len(log_deque)

        # Calculate how many logs were dropped and create a status message
        num_deleted = (initial_len + num_to_add) - final_len
        
        if num_deleted > 0:
            # This message is added if the deque was full and old logs were dropped
            status_message = f"[SYSTEM] Added {num_to_add} log(s) and removed {num_deleted} oldest log(s) to stay within the {LOG_LIMIT} limit."
        else:
            # This message is added if there was still space
            space_left = LOG_LIMIT - final_len
            status_message = f"[SYSTEM] Added {num_to_add} log(s). No logs were deleted. {space_left} log slots remaining."
        
        # Add the status message itself to the deque
        log_deque.append(status_message)
        # --- End of new logic ---

        # Update the policy status in Kubernetes
        patch.status['validation'] = status

        # Log the new messages and the system status to the operator's main log
        logger.info(f"=== Validation Report for '{name}' ({status}) ===")
        for line in messages:
            logger.info(f"  {line}")
        logger.info(f"  {status_message}") # Also print the system message
        logger.info("==============================================")

@app.get('/deployments/{namespace}/{deployment}/policies')
def get_policies_for_deployment(
    namespace: str,
    deployment: str,
    summary: bool = Query(False, alias="summary")
):
    try:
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
            raise HTTPException(status_code=404, detail=f"Deployment not found: {deploy_resp.text}")

        deploy_labels = deploy_resp.json().get("metadata", {}).get("labels", {})

        # Fetch RuntimePolicies
        policy_resp = k8s_get(
            f"/apis/enact.eu/v1alpha1/namespaces/{namespace}/runtimepolicies",
            token, ca_path
        )
        if policy_resp.status_code != 200:
            raise HTTPException(status_code=500, detail=f"Failed to fetch RuntimePolicies: {policy_resp.text}")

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
                    if summary:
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
            return {"message": f"No policies matched for deployment '{deployment}'."}
        return {"matched_policies": matched}

    except Exception as e:
        logger.error(f"Internal error: {e}")
        raise HTTPException(status_code=500, detail="Internal server error")


@app.get('/healthz')
def healthz():
    return {"status": "ok"}


@app.post('/check')
async def check_application_policy(request: Request):
    try:
        yaml_data = await request.body()
        if len(yaml_data) > 100 * 1024:
            raise HTTPException(status_code=413, detail="Payload too large")
        yaml_content = yaml.safe_load(yaml_data)
        validate_structure(yaml_content, SCHEMA, 1)
        return "Application Policy is valid"
    except ValueError as v:
        raise HTTPException(status_code=400, detail=f"Error: {str(v)}")
    except Exception as e:
        logger.exception("Unexpected error in /check")
        raise HTTPException(status_code=500, detail=f"Internal Error {str(e)}")


@app.get('/logs')
def get_validation_logs(policy: str | None = None):
    with log_lock:
        if policy:
            return {policy: validation_log_map.get(policy, [])}
        return dict(validation_log_map)


@kopf.on.startup()
def startup(**_):
    logger.info("ENACT Runtime Policy Operator starting...")
    thread = threading.Thread(target=uvicorn.run, args=(app,), kwargs={"host": "0.0.0.0", "port": 8080})
    thread.daemon = True
    thread.start()
    logger.info("Flask server started in background.")


@kopf.on.create('runtimepolicies.enact.eu', version='v1alpha1')
def validate_on_create(spec, name, namespace, patch, **kwargs):
    messages = [f"[INSERT] RuntimePolicy '{name}' created in namespace '{namespace}'.",
                f"[TRACE] Starting validation for '{name}'"]
    try:
        validate_runtime_spec(dict(spec), name, logger)
        messages.append(f"[TRACE] Finished validation logic for '{name}'")
        messages.append(f"Validation passed for RuntimePolicy '{name}'.")
        log_policy_result(name, messages, "success", patch)
    except ValueError as e:
        messages.append(f"Skipping invalid policy '{name}': {e}")
        log_policy_result(name, messages, f"failed: {e}", patch)


@kopf.on.update('runtimepolicies.enact.eu', version='v1alpha1')
def validate_on_update(spec, name, namespace, patch, **kwargs):
    messages = [f"[UPDATE] RuntimePolicy '{name}' updated in namespace '{namespace}'.",
                f"[TRACE] Starting validation for updated policy '{name}'"]
    try:
        validate_runtime_spec(dict(spec), name, logger)
        messages.append(f"[TRACE] Finished validation logic for updated policy '{name}'")
        messages.append(f"Updated spec passed validation for RuntimePolicy '{name}'.")
        log_policy_result(name, messages, "success", patch)
    except ValueError as e:
        messages.append(f"Skipping invalid policy '{name}': {e}")
        log_policy_result(name, messages, "failure", patch)


@kopf.on.delete('runtimepolicies.enact.eu', version='v1alpha1')
def on_delete(name, namespace, **kwargs):
    logger.info(f"[DELETE] RuntimePolicy '{name}' deleted from namespace '{namespace}'.")
    with log_lock:
        validation_log_map.setdefault(name, []).append("[DELETE] policy deleted.")


if __name__ == "__main__":
    kopf.run(standalone=True, clusterwide=True)
