import yaml
# from Flask import Flask, Response
# from threading import thread
import argparse as arpg
from schema import SCHEMA
import re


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
    print(f"Entered ({recursive_limit}), for yaml_data:'''{yaml_data}''' and schema:'''{schema}\n\n'''")
    if recursive_limit > 10:
        raise Exception("Recursive call limit reached(5).")
    # If the schema is a type (like int, str), just compare directly.
    if not isinstance(schema, dict):
        if not isinstance(yaml_data, schema):
            raise ValueError(
                f"Expected type '{schema.__name__}' at {path}, "
                f"but got '{type(yaml_data).__name__}'."
            )
        if 'regex' in schema[key]['regex']:
            if not re.fullmatch(schema[key]['regex'], yaml_data[key]):
                raise ValueError(f"Regex pattern ({schema[key]['regex']}) not matcing for {key}:{yaml_data[key]}")
        return

    # If we expect a dict in the schema, yaml_data must be a dict as well.
    if not isinstance(yaml_data, dict):
        raise ValueError(
            f"Expected a dictionary at {path}, but got '{type(yaml_data).__name__}'."
        )

    # Check that all required keys exist and validate each recursively.
    for key, expected_value in schema.items():
        if key in ['required', 'type']:
            continue
        subpath = f"{path}.{key}"
        if schema[key]['required'] is True:
            # t = MAPPING[schema[key]['type']]
            # if isinstance(yaml_data[key], t):

            #     elif t == dict:
            #         print(f"Now working on {yaml_data[key]}")
            #         input()
            if schema[key]['type'] == 'dict':
                n = recursive_limit + 1
                validate_structure(yaml_data[key], expected_value['schema'], n, subpath)
        if key not in yaml_data:
            raise ValueError(f"Missing required key '{key}' at {subpath}.")
        

def main(c):
    config_path = c
    # Load the YAML
    config_data = load_yaml(config_path)

    # Validate the structure
    try:
        validate_structure(config_data, SCHEMA, 1)
        print("YAML structure is valid!")
    except ValueError as e:
        print(f"Validation failed: {e}")
    except Exception as e:
        print(f"Recursion Limit reached{e}")


if __name__ == "__main__":
    parser = arpg.ArgumentParser(
        description="Validate a YAML config file against an environment-based schema."
    )
    parser.add_argument(
        "--config", required=False, default="config.yaml", help="Path to the YAML config file to be validated.")
    args = vars(parser.parse_args())
    # print(SCHEMA)
    main(args['config'])

