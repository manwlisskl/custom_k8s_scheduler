import re
import traceback
from typing import Any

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
                    'capacity': {'required': True, 'type': 'string', 'regex': r'\b\d+(\.\d+)?GB\b'},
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
            'consumption': {'required': True, 'type': 'string', 'regex': r'\b\d+(\.\d+)?K?W\b'},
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
    hints = {
        r"\b\d+(\.\d+)?Gbps/\d+(\.\d+)?Gbps\b": "Expected format like '1Gbps/10Gbps'",
        r"\b\d+(\.\d+)?Gi\b": "Expected format like '4Gi'",
        r"\b\d+(\.\d+)?TB\b": "Expected format like '1.5TB'",
        r"\b\d+(\.\d+)?Mhz\b": "Expected format like '3200Mhz'",
        r"\b\d+(\.\d+)?ms\b": "Expected format like '5ms'",
        r"\b\d+(\.\d+)?GbE\b": "Expected format like '1GbE'",
        r"\b\d+(\.\d+)?KW\b": "Expected format like '0.5KW'",
    }
    return hints.get(pattern, "")

def validate_runtime_spec(spec: dict, name: str, logger) -> None:
    app = spec.get("application")
    if not app:
        raise ValueError("Missing 'application' field in spec.")
    errors = validate_structure(app, SCHEMA["application"]["schema"], recursive_limit=0)
    if errors:
        raise ValueError("\n".join(sorted(set(errors))))

def validate_structure(yaml_data: Any, schema: dict, recursive_limit: int, path: str = "", errors: list = None) -> list:
    if errors is None:
        errors = []

    if recursive_limit > 10:
        errors.append(f"[ERROR] Recursive limit exceeded at '{path}'")
        return errors

    if not isinstance(yaml_data, dict) or not isinstance(schema, dict):
        errors.append(f"[ERROR] Expected dict at '{path}'")
        return errors

    for key, expected in schema.items():
        current_path = f"{path}.{key}" if path else key
        if expected.get("required", False) and key not in yaml_data:
            errors.append(f"[ERROR] Missing key '{key}' at '{current_path}'")
            continue
        if key not in yaml_data:
            continue

        value = yaml_data[key]
        expected_type = expected.get("type")
        type_map = {"string": str, "int": int, "number": (int, float), "dict": dict, "list": list}
        if expected_type and not isinstance(value, type_map.get(expected_type, object)):
            errors.append(f"[ERROR] Type mismatch at '{current_path}': expected {expected_type}, got {type(value).__name__}")
            continue

        if expected_type == "string" and "regex" in expected:
            if not isinstance(value, str) or not re.fullmatch(expected["regex"], value):
                hint = get_hint_for_pattern(expected["regex"])
                errors.append(f"[ERROR] Regex mismatch at '{current_path}': value='{value}'. {hint}")

        if expected_type == "dict":
            validate_structure(value, expected.get("schema", {}), recursive_limit + 1, current_path, errors)

        elif expected_type == "list":
            item_schema = expected.get("schema")
            if item_schema:
                for i, item in enumerate(value):
                    item_path = f"{current_path}[{i}]"
                    item_type = item_schema.get("type")
                    if item_type and not isinstance(item, type_map.get(item_type, object)):
                        errors.append(f"[ERROR] Type mismatch at '{item_path}': expected {item_type}, got {type(item).__name__}")
                        continue
                    if item_type == "string" and "regex" in item_schema and not re.fullmatch(item_schema["regex"], item):
                        errors.append(f"[ERROR] Regex mismatch at '{item_path}': value='{item}'")
                    elif item_type == "dict":
                        validate_structure(item, item_schema.get("schema", {}), recursive_limit + 1, item_path, errors)

    return errors