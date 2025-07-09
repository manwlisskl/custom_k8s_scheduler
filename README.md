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

## Architecture

The operator follows a lightweight architecture using the [Kopf](https://kopf.readthedocs.io/en/latest/) Python framework:

- Watches for `RuntimePolicy` resource `create` and `update` events
- Validates incoming objects using the `validator.py` module
- Logs results and exposes a Flask REST API with endpoints for manual checks
- Packaged as a Docker container and deployed via Helm

```plaintext
                     ┌────────────────────────────┐
                     │  Applications / Services   │
                     └────────────┬───────────────┘
                                  │
                                  │ Request runtime policies
                                  ▼
                   ┌───────────────────────────────┐
                   │ Application Policy Model      │
                   │         Operator              │
                   └────┬──────────────┬────────────┘
                        │              │
            Tracking    │              │  Change events
                        ▼              ▼
              ┌────────────────────────────────┐
              │     Kubernetes API Server      │
              └────┬──────────────────┬────────┘
                   │                  │
                   │ Validate         │ Update/Modify CRDs
                   ▼                  ▲
         ┌──────────────────┐         │
         │ Application      │◄────────┘
         │ Policy CRD       │
         └──────────────────┘
                         ▲
                         │
                  Write / Validate runtime policies
                         │
                ┌───────────────────┐
                │    Developer      │
                └───────────────────┘

``` 
## Project Layout

| File/Directory        | Description                                                       |
|-----------------------|-------------------------------------------------------------------|
| `main.py`             | Entry point: Kopf-based operator logic for resource watching      |
| `validator.py`        | Schema-based validator for RuntimePolicy CRD                      |
| `requirements.txt`    | Python dependencies                                               |
| `Dockerfile`          | Builds the operator container                                     |
| `chart/`              | Helm chart with CRD, deployment, and example policy               |
| `chart/runtimepolicies.yaml` | Defines the CRD for RuntimePolicy resources             |
| `chart/test-policy.yaml`     | Example policy to validate                             |
| `.gitlab-ci.yml`      | CI pipeline definition for GitLab      
## RuntimePolicy CRD

To support Kubernetes-based environments, the Application Policy model is offered as a CRD named ‘RuntimePolicy’. To avoid naming conflicts the CRD is grouped under the ‘enact.eu’ group. This provides a structured way to define detailed operational and resource requirements for applications deployed in a Kubernetes environment, ranging from specific CPU features, GPU models, and network characteristics such as bandwidth and latency, placement of data storage volumes. Moreover, security parameters, privacy considerations (such as the nature of data), energy consumption, and required software environments are also supported enabling developed to fully express the runtime characteristics of their application to management systems and where their workloads should execute based on performance, hardware, and regulatory needs. 

## API Endpoints

## API Endpoints

| Endpoint                                                      | Method | Description                                                     |
|---------------------------------------------------------------|--------|-----------------------------------------------------------------|
| `/check`                                                      | POST   | Submit a policy JSON for validation                             |
| `/healthz`                                                    | GET    | Liveness and readiness probe                                    |
| `/logs`                                                       | GET    | Returns recent validation logs                                  |
| `/deployments/<namespace>/<deployment>/policies?summary=true` | GET    | Lists policies matching a deployment’s labels (optional summary) |

## Uninstall

To remove the operator from the cluster:

```bash
helm uninstall runtimepolicy-enact-eu --namespace enact
```
## References

- [ENACT GitLab Repository](https://gitlab.eclipse.org/eclipse-research-labs/enact-project)
- [Kopf Python Operator Framework](https://kopf.readthedocs.io/en/latest/)