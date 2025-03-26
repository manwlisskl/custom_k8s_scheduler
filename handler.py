import kopf
from validator import validate_runtime_spec


@kopf.on.create('applicationruntimes.example.com', version='v1alpha1')
def validate_on_create(spec, name, namespace, logger, **kwargs):
    try:
        validate_runtime_spec(spec, name, logger)
        logger.info(f"\u2705 Validation passed for {name}.")
    except ValueError as e:
        logger.error(str(e))
        raise kopf.PermanentError(f"Validation failed: {e}")


@kopf.on.update('applicationruntimes.example.com', version='v1alpha1')
def on_update(spec, name, namespace, logger, **kwargs):
    logger.info(f"[UPDATE] ApplicationRuntime '{name}' updated in namespace '{namespace}'")
    try:
        validate_runtime_spec(spec, name, logger)
        logger.info(f"\u2705 Updated spec passed validation for {name}.")
    except ValueError as e:
        logger.error(f"\u274c Validation failed on update: {e}")
        raise kopf.PermanentError(f"Validation failed: {e}")


@kopf.on.delete('applicationruntimes.example.com', version='v1alpha1')
def on_delete(name, namespace, logger, **kwargs):
    logger.info(f"[DELETE] ApplicationRuntime '{name}' deleted from namespace '{namespace}'")