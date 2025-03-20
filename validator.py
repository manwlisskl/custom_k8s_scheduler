import yaml
# from threading import thread
import argparse as arpg
import re

SCHEMA = {
    'application': {'type': 'dict', "required" : True, 'schema': {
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
            'green_energy_mix':  {'required': True, 'type': 'number', 'min': 0.0, 'max': 1.0}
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




def load_yaml(filepath):
    """
    Loads and parses a YAML file into a Python dict.
    Uses safe_load to avoid executing any potential
    malicious code in YAML.
    """
    try:
        with open(filepath, 'r', encoding='utf-8') as f:
            data = yaml.safe_load(f)
            return data
    except yaml.YAMLError as e:
        raise ValueError(f"Error parsing YAML file {filepath}: {e}")
    except FileNotFoundError:
        raise ValueError(f"File not found: {filepath}")



def validate_structure(yaml_data, schema, recursive_limit, path=""):
    """
    Recursively validates that `yaml_data` matches the structure defined in `schema`.
    Raises a ValueError if any check fails.
    
    :param yaml_data: The data loaded from YAML (as a Python object).
    :param schema: The expected schema (Python dict or type).
    :param path: Keeps track of the current nested path for error messages.
    :param recursive_limit: Current recursion level.
    """

    #inlcudes the path helps. identify where in the nested structure is the limit
    if recursive_limit > 10:
        raise Exception(f"Recursive call limit reached at '{path}' (limit: 10).")
    
    if isinstance(schema, dict):
        if isinstance(yaml_data, dict):  # recursion
            for key, expected_value in schema.items():
                #Create s a full nested path for each key
                current_path = f"{path}.{key}" if path else key
                #showing both the key and its expected schema.
                print(f"[DEBUG] Now checking key: '{current_path}' with schema: {expected_value}")
                
                # Check if a regex validation is required.
                if 'regex' in expected_value:
                    print(f"[DEBUG] Checking regex for key '{current_path}'")
                    if key in yaml_data:
                        #provides a detailed error if value != regex
                        if re.fullmatch(expected_value['regex'], yaml_data[key]) is None:
                            raise ValueError(
                                #includes the key’s full path and value details
                                f"[ERROR] Regex pattern [{expected_value['regex']}] not matching at '{current_path}' "
                                f"(value: {yaml_data[key]})."
                            )
                    else:
                        #enriched error for missing key (current path)
                        raise ValueError(
                            f"[ERROR] Missing key for regex check: '{current_path}' (expected type: string)."
                        )
                
                # Check if key is required.
                if expected_value.get('required', False) is True:
                    if key not in yaml_data:
                       # error with an informative message that includes the key's name, full path, and expected type.
                        raise ValueError(
                            f"[ERROR] Missing required key '{key}' at '{current_path}'. "
                            f"Expected type: {expected_value.get('type')}."
                        )
                
                # Proceed if the key exists in the YAML data.
                if key in yaml_data:
                    # For dict type, recursively validate.
                    if expected_value['type'] == 'dict':
                        if not isinstance(yaml_data[key], dict):
                            raise ValueError(
                                f"[ERROR] Type mismatch at '{current_path}': expected dict, got {type(yaml_data[key]).__name__} "
                                f"(value: {yaml_data[key]})."
                            )
                        n = recursive_limit + 1
                        validate_structure(yaml_data[key], expected_value['schema'], n, current_path)
                    else:
                        
                        print(f"[DEBUG] Key '{current_path}' passed non-dict validation.")
                        
                print(f"[DEBUG] Finished validating key '{current_path}'.")
        else:
            raise ValueError(
                f"[ERROR] Schema and YAML at '{path}' are not the same type: expected dict, got {type(yaml_data).__name__}."
            )
    else:
        raise ValueError(f"[ERROR] Invalid schema at '{path}'. Expected a dict but got {type(schema).__name__}.")


def main(c):
    # TODO this will change
    config_path = c
    # Load the YAML
    config_data = load_yaml(config_path)

    # Validate the structure
    try:
        validate_structure(config_data, SCHEMA, 1)
        print("YAML structure is valid!")
    except ValueError as e:
        print(e)
    # except Exception as e:
    #     print(f"Recursion Limit reached{e}")



if __name__ == "__main__":
    parser = arpg.ArgumentParser(
        description="Validate a YAML config file against an environment-based schema."
    )
    parser.add_argument(
        "--config", required=False, default="config.yaml", help="Path to the YAML config file to be validated.")
    args = vars(parser.parse_args())
    main(args['config'])


