import re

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


def validate_runtime_spec(spec: dict, name: str, logger) -> None:
    try:
        application = spec.get("application", None)
        if not application:
            raise ValueError("Missing 'application' field in spec.")

        # 🔍 Debugging: show actual vs expected schema keys
        logger.debug(f"[DEBUG] SCHEMA keys: {list(SCHEMA['application']['schema'].keys())}")
        logger.debug(f"[DEBUG] Application keys to validate: {list(application.keys())}")

        # ✅ Correct structure call: keep the 'application' key in both
        validate_structure(
            {"application": application},
            {"application": SCHEMA["application"]},
            recursive_limit=0
        )

        logger.info(f"[✓] Validation passed for '{name}'")

    except Exception as e:
        logger.error(f"[✗] Validation failed for '{name}': {e}")
        raise




def validate_structure(yaml_data, schema, recursive_limit, path=""):
    if recursive_limit > 10:
        raise Exception(f"Recursive call limit reached at '{path}' (limit: 10).")

    if isinstance(schema, dict):
        if isinstance(yaml_data, dict):
            for key, expected_value in schema.items():
                current_path = f"{path}.{key}" if path else key
                print(f"[DEBUG] Now checking key: '{current_path}' with schema: {expected_value}")

                if 'regex' in expected_value:
                    print(f"[DEBUG] Checking regex for key '{current_path}'")
                    if key in yaml_data:
                        if re.fullmatch(expected_value['regex'], yaml_data[key]) is None:
                            raise ValueError(
                                f"[ERROR] Regex pattern [{expected_value['regex']}] not matching at '{current_path}' "
                                f"(value: {yaml_data[key]})."
                            )
                    else:
                        raise ValueError(
                            f"[ERROR] Missing key for regex check: '{current_path}' (expected type: string)."
                        )

                if expected_value.get('required', False) is True:
                    if key not in yaml_data:
                        raise ValueError(
                            f"[ERROR] Missing required key '{key}' at '{current_path}'. "
                            f"Expected type: {expected_value.get('type')}."
                        )

                if key in yaml_data:
                    if expected_value['type'] == 'dict':
                        if not isinstance(yaml_data[key], dict):
                            raise ValueError(
                                f"[ERROR] Type mismatch at '{current_path}': expected dict, got {type(yaml_data[key]).__name__} "
                                f"(value: {yaml_data[key]})."
                            )
                        n = recursive_limit + 1
                        validate_structure(
                            yaml_data[key], expected_value.get('schema', {}), n, current_path)
                    else:
                        print(f"[DEBUG] Key '{current_path}' passed non-dict validation.")

                print(f"[DEBUG] Finished validating key '{current_path}'.")
        else:
            raise ValueError(
                f"[ERROR] Schema and YAML at '{path}' are not the same type: expected dict, got {type(yaml_data).__name__}."
            )
    else:
        raise ValueError(
            f"[ERROR] Invalid schema at '{path}'. Expected a dict but got {type(schema).__name__}."
        )