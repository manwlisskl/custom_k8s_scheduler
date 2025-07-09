#  Application Runtime Operator (Kopf-based)
## Overview

The **Application Policy Model Validator** provides [Kubernetes](https://kubernetes.io)-native validation and monitoring of `RuntimePolicy` custom resources in support of ENACT’s cloud-edge continuum. The purpose of this project is to ensure that runtime execution policies are syntactically and semantically correct before orchestration, enabling secure and adaptive deployment of applications.

The validator includes, but is not limited to, the following features:

- **Kubernetes Custom Resources:** Watches and validates `RuntimePolicy` CRs that describe expected runtime behavior for distributed applications (e.g., compute, network, storage, energy, security constraints).
  
- **Automated Policy Validation:** Automatically detects creation and modification events for RuntimePolicy resources and blocks invalid specifications using a custom recursive validation engine.

- **Policy-Driven Orchestration Support:** Enforces alignment between developer-defined execution requirements and the runtime context across heterogeneous Kubernetes environments.

- **REST API for Manual Validation:** Exposes HTTP endpoints for policy checking (`/check`), service status (`/healthz`), and log inspection (`/logs`).


This operator is designed to validate **ApplicationRuntime** resources in a Kubernetes cluster, ensuring they conform to strict schema and format rules. The operator is implemented using [Kopf (Kubernetes Operator Pythonic Framework)](https://kopf.readthedocs.io/en/stable/)


---

## Dependencies

This system is based on several open-source tools and technologies:

- Python (Flask, kopf)
- Kubernetes (CRDs, RBAC, Services)
- Helm
- Docker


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

## Deployment

All components are deployed within the `enact` namespace by default. If you wish to use a different namespace, update `values.yaml` accordingly.

---

##  Operator Lifecycle


| Event | Action |
|-------|--------|
| `on.create` | Validates spec on resource creation |
| `on.update` | Re-validates on changes |
| `on.delete` | Logs deletion |
| `@on.startup` | Logs when the operator starts |


---


## Helm Installation

Ensure you have access to the internal GitLab Docker registry before proceeding.

```bash
helm upgrade --install runtimepolicy-enact-eu ./chart/ \
  --namespace enact --create-namespace

```
---

## Docker Image

To build and run locally (or in CI):

```bash
docker build -t application-policy-model-validator:latest .
docker run -p 8080:8080 application-policy-model-validator:latest
```
  ---

 ## Custom Resource Definition (CRD)

The system defines a custom resource: RuntimePolicy (group: enact.eu, version: v1alpha1).

Apply the CRD manually (optional, Helm does this by default):

```bash
kubectl apply -f chart/runtimepolicies.yaml

  ---
```
  ---

 ## API Endpoints

Once deployed, the Flask API provides these endpoints:

| Endpoint | Description |
|-------|--------|
| /healthz	 | Returns health status of the service |
| /check (POST) | Validates a given application policy (YAML) |
| /logs | Shows logs from validation events |


 ## Development Notes

The validation logic is in validator.py, which enforces schema rules using recursion and regex matching.

The operator (using Kopf) watches for create/update/delete events on RuntimePolicy resources.

  ---

 ## Uninstall

To remove all APMV resources:

```bash
helm uninstall runtimepolicy-enact-eu -n enact
```
  ---