from flask import Flask, request
import yaml
from validator import validate_structure, SCHEMA


app = Flask("Application Policy Validator")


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


if __name__ == "__main__":
    app.run(debug=True, port=8089)