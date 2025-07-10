##  Application Runtime Operator (Kopf-based)
## What is an Application Runtime Operator?

The Application Policy Model Validator is a Kubernetes operator developed as part of the ENACT project to ensure the correctness and compliance of RuntimePolicy custom resources, which describe how distributed applications should operate across cloud and edge infrastructures. These policies include parameters such as compute, network, storage, energy characteristics of distributed applications
The operator monitors the cluster for newly registered RuntimePolicy objects and notifies other components and services for updates. It provides an API for other services to request policies related to distributed applications
The application runtime operator is built using the Kopf python framework [Kopf]](https://kopf.readthedocs.io/en/latest/) and is distrbiuted as a Helm chart.
As part of ENACT’s ecosystem, the validator ensures alignment between developer-defined application needs and runtime deployment contexts. It enables both proactive validation of policies and reactive enforcement mechanisms, supporting the adaptive and secure execution of distributed applications across the cloud continuum.
---

## RuntimePolicy CRD

To support Kubernetes-based environments, the Application Policy model is offered as a CRD named ‘RuntimePolicy’. To avoid naming conflicts the CRD is grouped under the ‘enact.eu’ group. This provides a structured way to define detailed operational and resource requirements for applications deployed in a Kubernetes environment, ranging from specific CPU features, GPU models, and network characteristics such as bandwidth and latency, placement of data storage volumes. Moreover, security parameters, privacy considerations (such as the nature of data), energy consumption, and required software environments are also supported enabling developed to fully express the runtime characteristics of their application to management systems and where their workloads should execute based on performance, hardware, and regulatory needs. 
---

## Project Status

**Project status: beta**

Current CRD API version: `enact.eu/v1`

The Application Policy Model Validator is under active development as part of the ENACT platform. While the core validation functionality is stable and fully operational, the operator is still undergoing integration testing across diverse Kubernetes environments.

## Deployment
 
## Install the operator into the 'enact' namespace and wait for the deployment to complete
```bash
cd application-policy-model-validator
helm install runtimepolicy-enact-eu ./chart/ \
    --namespace enact \
    --create-namespace \
    --wait
```
## Apply a sample RuntimePolicy
```bash
kubectl apply -f chart/test-policy.yaml
```
## Check if the validation succeeded or failed
```bash
kubectl logs -n enact deployment/runtimepolicy-enact-eu
```
## Delete a RuntimePolicy 
```bash
kubectl delete -f runtimepolicy-name.yaml
```

## Features

The Application Policy Model Validator currently supports the following features:

- Supports Kubernetes 1.29+.
- Validates policies against a defined recursive schema with strict field rules.
- Enables declarative specification of runtime requirements for applications, including performance, energy, networking, and security.
- Exposes a RESTful API for manual policy validation (`/check`), health monitoring (`/healthz`), log access (`/logs`), and a list of policies matching a deployment's label (`/deployments/<namespace>/<deployment>/policies?summary=true`).
- Logs validation attempts with detailed schema violation information.


## Architecture

The operator follows a lightweight architecture:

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
         │  RuntimePolicy   │◄────────┘
         │                  │
         └──────────────────┘


``` 

## Uninstall

To remove the operator from the cluster:

```bash
helm uninstall runtimepolicy-enact-eu --namespace enact
```
