import yaml
# from threading import thread
# import argparse as arpg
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


def validate_structure(yaml_data, schema, recursive_limit, path="", ):
    """
    Recursively validates that `yaml_data` matches the structure
    defined in `schema`. Raises a ValueError if any check fails.
    
    :param yaml_data: The data loaded from YAML (as a Python object).
    :param schema: The expected schema (Python dict or type).
    :param path: Keeps track of the current nested path for error messages.
    """
    if recursive_limit > 10:
        raise Exception("Recursive call limit reached(5).")
    if isinstance(schema, dict):
        if isinstance(yaml_data, dict):  # recursion
            for key, expected_value in schema.items():
                print(key, "><", schema[key])
                print(f"Now check key: {key} of {schema[key]} for ")
                # input()
                # if key in ['required', 'type']:
                #     pass
                if 'regex' in schema[key]:
                    print("Now I check a string regex")
                    if re.fullmatch(schema[key]['regex'], yaml_data[key]) is None:
                        raise ValueError(f"Regex pattern [ {schema[key]['regex']} ] not matcing for {path}.{key} (value: {yaml_data[key]})")
                subpath = f"{path}.{key}"
                if schema[key]['required'] is True:
                    if schema[key]['type'] == 'dict':
                        n = recursive_limit + 1
                        validate_structure(yaml_data[key], expected_value['schema'], n, subpath)
        else:
            raise ValueError(f"Schema and yaml {path} are not the same type ({schema.__name__}, {type(yaml_data).__name__})")
        # else:
        #     raise ValueError(f"Schema and yaml {path} are not the same type")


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

