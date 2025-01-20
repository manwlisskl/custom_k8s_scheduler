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
                        'memory': {'required': True, 'type': 'string', 'regex': '\b\d+(\.\d+)?Gi\b'},
                        'tensor_units': {'required': False, 'type': 'int'}
                        }
                        },
                'fpga': {'required': True, 'type': 'dict', 'schema': {
                    'gates': {'required': True, 'type': 'int'},
                    'interfaces': {'type': 'list', 'required': True, 'schema': {'type': 'string'}}
                }
                },
                'nic': {'required': True, 'type': 'dict', 'schema': {
                        'speed': {'required': True, 'type': 'string', 'regex': '\b\d+(\.\d+)?GbE\b'},
                        'supported_technologies': {'type': 'list', 'required': True, 'schema': {'type': 'string'}}
                        }
                        }}
            },
            'ram': {'required': True, 'type': 'dict', 'schema': {
                    'capacity': {'required': True, 'type': 'string', 'regex': '\b\d+(\.\d+)?Gi\b'},
                    'timings': {'required': True, 'type': 'string', 'regex': '\b\d+(\.\d+)?Mhz\b'},
                    }
                    }}
        },
        'data_storage': {'required': True, 'type': 'dict', 'schema': {
            'storage_medium_type': {'required': True, 'type': 'string'},
            'volume': {'required': True, 'type': 'string', 'regex': '\b\d+(\.\d+)?MGi\b'},
            'locations': {'type': 'list', 'required': True, 'schema': {'type': 'string'}}
        }},
        'network': {'required': True, 'type': 'dict', 'schema': {
            'capacity': {'required': True, 'type': 'dict', 'schema': {
                    'bandwidth': {'required': True, 'type': 'string', 'regex': '\b\d+(\.\d+)?Gbps\/\d+(\.\d+)?Gbps\b'},
                    'latency': {'required': True, 'type': 'string', 'regex': '\b\d+(\.\d+)?ms\b'},
                    'jitter': {'required': True, 'type': 'string', 'regex': '\b\d+(\.\d+)?ms\b'},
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
            'consumption': {'required': True, 'type': 'string', 'regex': '\b\d+(\.\d+)?KW\b'},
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

