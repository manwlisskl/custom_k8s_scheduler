import kopf
# import handler  # Register event handlers
import yaml
from validator import validate_runtime_spec, validate_structure, SCHEMA
import logging
import threading
from flask import Flask, jsonify, request


@kopf.on.create('runtimepolicies.enact.eu', version='v1alpha1')
def validate_on_create(spec, name, namespace, logger, **kwargs):
    logger.info(f"[INSERT] New sApplicationRuntimePolicy '{name}' in namespace '{namespace}'")
    try:
        validate_runtime_spec(spec, name, logger)
        logger.info(f"\u2705 Validation passed for {name} in.")
    except ValueError as e:
        logger.error(str(e))
        raise kopf.PermanentError(f"Validation failed: {e}")


@kopf.on.update('runtimepolicies.enact.eu', version='v1alpha1')
def on_update(spec, name, namespace, logger, **kwargs):
    logger.info(f"[UPDATE] ApplicationRuntimePolicy '{name}' updated in namespace '{namespace}'")
    try:
        validate_runtime_spec(spec, name, logger)
        logger.info(f"\u2705 Updated spec passed validation for {name}.")
    except ValueError as e:
        logger.error(f"\u274c Validation failed on update: {e}")
        raise kopf.PermanentError(f"Validation failed: {e}")


@kopf.on.delete('runtimepolicies.enact.eu', version='v1alpha1')
def on_delete(name, namespace, logger, **kwargs):
    logger.info(f"[DELETE] ApplicationRuntimePolicy '{name}' deleted from namespace '{namespace}'")


@kopf.on.startup()
def startup(logger, **_):
    logger.info("\ud83d\ude80 ENACT Runtime Policy Operator Operator is starting...")
    flask_thread = threading.Thread(target=run_flask_app, args=(logger,))
    flask_thread.daemon = True
    flask_thread.start()
    logger.info("API server thread started.")


app = Flask("Application Policy Validator")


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


def run_flask_app(logger: kopf.Logger):
    logger.info("Starting Flask API server on port 8080...")
    app.run(host='0.0.0.0', port=8080, debug=False, use_reloader=False)


if __name__ == "__main__":
    logger = logging.Logger("Runtime Policy Operator")
    # logger.info("Starting Flask API server on port 8080...")
    # kopf.run(log_level=logging.INFO, standalone=True)
    startup(logger)
    # app.run(host='0.0.0.0', port=8080, debug=False, use_reloader=False)
    print("started")
