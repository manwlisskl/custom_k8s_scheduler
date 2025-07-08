import re
import traceback

SCHEMA = {
    'application': {'type': 'dict', "required": True, 'schema': {
        'matchLabels': {
            'required': True,
            'type': 'dict',
            'schema': {}  # Accept any key-value pairs, string to string
        },
        'performance': {'required': True, 'type': 'dict', 'schema': {
            'cpu': {'required': True, 'type': 'dict', 'schema': {
                    'family': {'type': 'string', 'required': True},
                    'instructions': {'type': 'list', 'required': True, 'schema': {'type': 'string'}},
                    'cores': {'type': 'dict', 'required': True, 'schema': {
                        'min': {'type': 'int', 'required': True},
                        'max': {'type': 'int', 'required': True}
                    }
                    }}
                    },
            'hardware': {'required': True, 'type': 'dict', 'schema': {
                'gpu': {'required': True, 'type': 'dict', 'schema': {
                        'model': {'required': True, 'type': 'string'},
                        'memory': {'required': True, 'type': 'string', 'regex': r'\b\d+(\.\d+)?Gi\b'},
                        'tensor_units': {'required': False, 'type': 'int'}
                        }
                        },
                'fpga': {'required': True, 'type': 'dict', 'schema': {
                    'gates': {'required': True, 'type': 'int'},
                    'interfaces': {'type': 'list', 'required': True, 'schema': {'type': 'string'}}
                }
                },
                'nic': {'required': True, 'type': 'dict', 'schema': {
                        'speed': {'required': True, 'type': 'string', 'regex': r'\b\d+(\.\d+)?GbE\b'},
                        'supported_technologies': {'type': 'list', 'required': True, 'schema': {'type': 'string'}}
                        }
                        }}
            },
            'ram': {'required': True, 'type': 'dict', 'schema': {
                    'capacity': {'required': True, 'type': 'string', 'regex': r'\b\d+(\.\d+)?Gi\b'},
                    'timings': {'required': True, 'type': 'string', 'regex': r'\b\d+(\.\d+)?Mhz\b'},
                    }
                    }}
        },
        'data_storage': {'required': True, 'type': 'dict', 'schema': {
            'storage_medium_type': {'required': True, 'type': 'string'},
            'volume': {'required': True, 'type': 'string', 'regex': r'\b\d+(\.\d+)?TB\b'},
            'locations': {'type': 'list', 'required': True, 'schema': {'type': 'string'}}
        }},
        'network': {'required': True, 'type': 'dict', 'schema': {
            'capacity': {'required': True, 'type': 'dict', 'schema': {
                    'bandwidth': {'required': True, 'type': 'string', 'regex': r'\b\d+(\.\d+)?Gbps\/\d+(\.\d+)?Gbps\b'},
                    'latency': {'required': True, 'type': 'string', 'regex': r'\b\d+(\.\d+)?ms\b'},
                    'jitter': {'required': True, 'type': 'string', 'regex': r'\b\d+(\.\d+)?ms\b'},
                    }
            }}
        },
        'security': {'required': True, 'type': 'dict', 'schema': {
            'encryption': {'required': True, 'type': 'string'}
        }},
        'privacy': {'required': True, 'type': 'dict', 'schema': {
            'data_nature': {'type': 'list', 'required': True, 'schema': {'type': 'string'}},
            'legal_frameworks': {'type': 'list', 'required': True, 'schema': {'type': 'string'}}
        }},
        'energy': {'required': True, 'type': 'dict', 'schema': {
            'consumption': {'required': True, 'type': 'string', 'regex': r'\b\d+(\.\d+)?KW\b'},
            'green_energy_mix': {'required': True, 'type': 'number', 'min': 0.0, 'max': 1.0}
        }},
        'technical_details': {'required': True, 'type': 'dict', 'schema': {
            'development_environment': {'type': 'list', 'required': True, 'schema': {'type': 'string'}},
            'os': {'type': 'list', 'required': True, 'schema': {'type': 'string'}},
            'execution_env': {'required': True, 'type': 'dict', 'schema': {
                'runtime': {'type': 'list', 'required': True, 'schema': {'type': 'string'}},
                'libs': {'type': 'list', 'required': True, 'schema': {'type': 'string'}}
            }}
        }}

    }
    }
}

def get_hint_for_pattern(pattern: str) -> str:
    regex_hints = {
        r"\b\d+(\.\d+)?Gbps/\d+(\.\d+)?Gbps\b": "Hint: Expected format like '1Gbps/10Gbps'",
        r"\b\d+(\.\d+)?Gi\b": "Hint: Expected format like '4Gi' (e.g. memory)",
        r"\b\d+(\.\d+)?TB\b": "Hint: Expected format like '1.5TB'",
        r"\b\d+(\.\d+)?Mhz\b": "Hint: Expected format like '3200Mhz'",
        r"\b\d+(\.\d+)?ms\b": "Hint: Expected format like '5ms'",
        r"\b\d+(\.\d+)?GbE\b": "Hint: Expected format like '1GbE' (network speed)",
        r"\b\d+(\.\d+)?KW\b": "Hint: Expected format like '0.5KW' (energy consumption)"
    }

    # Normalize backslashes
    for key, hint in regex_hints.items():
        if pattern == key or pattern.encode().decode("unicode_escape") == key:
            return hint
    return ""

def validate_runtime_spec(spec: dict, name: str, logger) -> None:
    try:
        application = spec.get("application", None)
        if not application:
            raise ValueError("Missing 'application' field in spec.")

        logger.debug(f"[DEBUG] SCHEMA keys: {list(SCHEMA['application']['schema'].keys())}")
        logger.debug(f"[DEBUG] Application keys to validate: {list(application.keys())}")

        errors = validate_structure(application, SCHEMA['application']['schema'], recursive_limit=0)

        if errors:
            full_error_msg = "\n".join(errors)
            raise ValueError(full_error_msg)

        logger.info(f"Full validation complete for '{name}'")

    except Exception as e:
        logger.error(f"Validation failed for '{name}': {e}")
        logger.error(traceback.format_exc())
        raise

def validate_structure(yaml_data, schema, recursive_limit, path="", errors=None):
    if errors is None:
        errors = []

    if recursive_limit > 10:
        errors.append(f"[ERROR] Recursive call limit reached at '{path}' (limit: 10).")
        return errors

    if not isinstance(schema, dict):
        errors.append(f"[ERROR] Invalid schema at '{path}'. Expected a dict but got {type(schema).__name__}.")
        return errors

    if not isinstance(yaml_data, dict):
        errors.append(f"[ERROR] Schema and YAML at '{path}' are not the same type: expected dict, got {type(yaml_data).__name__}.")
        return errors

    for key, expected_value in schema.items():
        current_path = f"{path}.{key}" if path else key
        print(f"[DEBUG] Now checking key: '{current_path}' with schema: {expected_value}")

        if expected_value.get('required', False) and key not in yaml_data:
            errors.append(f"[ERROR] Missing required key '{key}' at '{current_path}'. Expected type: {expected_value.get('type')}.")
            continue

        if key not in yaml_data:
            continue  # Skip optional keys not present

        value = yaml_data[key]

        # Regex validation for single string values
        if expected_value.get('type') == 'string' and 'regex' in expected_value:
            pattern = expected_value['regex']
            if isinstance(value, str) and re.fullmatch(pattern, value) is None:
                hint = get_hint_for_pattern(pattern)
                errors.append(
                    f"[ERROR] Regex pattern [{pattern}] not matching at '{current_path}' (value: {value})." +
                    (f" {hint}" if hint else "")
                )

        # Recurse for dicts
        if expected_value.get('type') == 'dict':
            validate_structure(
                value,
                expected_value.get('schema', {}),
                recursive_limit + 1,
                current_path,
                errors
            )

        # Recurse for lists
        elif expected_value.get('type') == 'list':
            item_schema = expected_value.get('schema')
            if item_schema:
                for i, item in enumerate(value):
                    item_path = f"{current_path}[{i}]"
                    if item_schema.get('type') == 'string' and 'regex' in item_schema:
                        pattern = item_schema['regex']
                        if isinstance(item, str) and re.fullmatch(pattern, item) is None:
                            hint = get_hint_for_pattern(pattern)
                            errors.append(
                                f"[ERROR] Regex pattern [{pattern}] not matching at '{item_path}' (value: {item})." +
                                (f" {hint}" if hint else "")
                            )
                    elif item_schema.get('type') == 'dict':
                        validate_structure(
                            item,
                            item_schema.get('schema', {}),
                            recursive_limit + 1,
                            item_path,
                            errors
                        )

        print(f"[DEBUG] Finished validating key '{current_path}'.")

    return errors

