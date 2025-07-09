#  Application Runtime Operator (Kopf-based)
## What is Application Runtime Operator?
The Application Policy Model Validator is a Kubernetes operator developed as part of the ENACT project to ensure the correctness and compliance of RuntimePolicy custom resources, which describe how distributed applications should operate across cloud and edge infrastructures.
These policies include parameters for performance, network, storage, energy, and execution environments.

The validator continuously monitors and validates RuntimePolicy objects to ensure syntactic and semantic correctness. As a result, this prevents misconfigurations that could disrupt orchestration.

Built using the Kopf framework, the operator implements a loop that detects and handles changes to policy objects in real-time. It supports policy-driven orchestration aligned with ENACT’s platform requirements. It is deployable across heterogeneous Kubernetes environments.

As part of ENACT’s ecosystem, the validator ensures alignment between developer-defined application needs and runtime deployment contexts. It enables both proactive validation of policies and reactive enforcement mechanisms, supporting the adaptive and secure execution of distributed applications across the cloud continuum.

This operator is designed to validate **ApplicationRuntime** resources in a Kubernetes cluster, ensuring they conform to strict schema and format rules. The operator is implemented using [Kopf (Kubernetes Operator Pythonic Framework)](https://kopf.readthedocs.io/en/stable/)

---
## Quick Start

For a more detailed walkthrough, please refer to the [Deployment](https://www.kubeflow.org/docs/components/spark-operator/getting-started/) section.

### Install the Operator using Helm

```bash
# Add the repository 
# helm repo add application-policy https://MANOLI.example.com/helm-charts

# Install the operator into the 'enact' namespace and wait for the deployment to complete
helm install runtimepolicy-enact-eu ./chart/ \
    --namespace enact \
    --create-namespace \
    --wait

# Apply a sample RuntimePolicy CR
kubectl apply -f chart/test-policy.yaml

# Check if the validation succeeded or failed
kubectl logs -n enact deployment/runtimepolicy-enact-eu

kubectl delete -f chart/test-policy.yaml
``` 
## Features

The Application Policy Model Validator currently supports the following features:

- Supports Kubernetes 1.20+ and any CRD-compatible cluster.
- Continuously monitors `RuntimePolicy` custom resources for creation and updates.
- Validates policies against a defined recursive schema with strict field rules.
- Prevents the orchestration of misconfigured or incomplete runtime policies.
- Enables declarative specification of runtime requirements for applications, including performance, energy, networking, and security.
- Exposes a RESTful API for manual policy validation (`/check`), health monitoring (`/healthz`), and log access (`/logs`).
- Logs validation attempts with detailed schema violation information.
- Integrates seamlessly with ENACT's platform for policy-driven orchestration of hyper-distributed applications.

## Project Status

**Project status: beta**

Current CRD API version: `enact.eu/v1`

The Application Policy Model Validator is under active development as part of the ENACT platform. While the core validation functionality is stable and fully operational, the operator is still undergoing integration testing across diverse Kubernetes environments.

## Prerequisites

- **Kubernetes ≥ 1.20**  
  Required for stable support of CustomResourceDefinitions (CRDs) and controller-runtime compatibility with recent Python-based operators.

- **Python 3.8+**  
  Required for local development or testing the operator outside Kubernetes (e.g., for validating YAML via the Flask API).

- **Helm 3+**  
  Required for deploying the operator using the provided Helm chart.

- **Docker**  
  Required to build and package the operator container if not using pre-built images.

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