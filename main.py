import kopf
import handler  # Register event handlers

@kopf.on.startup()
def startup(logger, **_):
    logger.info("\ud83d\ude80 ApplicationRuntime Operator is starting...")