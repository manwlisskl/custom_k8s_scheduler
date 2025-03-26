#  Application Runtime Operator (Kopf-based)


This operator is designed to validate **ApplicationRuntime** resources in a Kubernetes cluster, ensuring they conform to strict schema and format rules. The operator is implemented using [Kopf (Kubernetes Operator Pythonic Framework)](https://kopf.readthedocs.io/en/stable/)


---


##  Project Goal


This project implements the **Kubernetes Operator pattern**, as described in the [official documentation](https://kubernetes.io/docs/concepts/extend-kubernetes/operator/).


The goal is to
- Extend Kubernetes functionality using **Custom Resource Definitions (CRDs)
- React to the lifecycle of custom resources (`create`, `update`, `delete`)
- Validate the resource spec based on a structured schema
- Block or warn against invalid configurations


---


##  How It Works


- The operator listens for changes to resources of kind `ApplicationRuntime` (defined via CRD).
- When a resource is created or updated:
  - The operator extracts the `spec`
  - It passes it to a deep validator module (`validator.py`) that checks:
    - Structure (nested dictionaries)
    - Data formats (regex for fields like `volume: 4TB`, `gpu: 40Gi`)
    - Required fields and value constraints (e.g., `cpu.cores.min` ≥ 4)
- If validation fails:
  - The operator raises a `PermanentError` and blocks the resource
- If successful:
  - A log entry is written and the resource is accepted


---


##  Operator Lifecycle


| Event | Action |
|-------|--------|
| `on.create` | Validates spec on resource creation |
| `on.update` | Re-validates on changes |
| `on.delete` | Logs deletion |
| `@on.startup` | Logs when the operator starts |


---


## REquirements


- Python 3.14 (Alpine)
- Kopf
- PyYAML
- Kubernetes Python client


---


