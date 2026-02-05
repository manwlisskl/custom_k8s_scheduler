# Application Policy Model Validator

The **Application Policy Model Validator** is a Kubernetes Operator designed to enforce intelligent application placement policies. It continually validates and selects the best candidate nodes for workloads based on a rich set of runtime constraints, including **availability**, **network latency**, **green energy usage**, and **geographic location**.
This project has received funding from the European Union’s “Horizon Europe” Programme Under Grant Agreement No 101135423 (ENACT).

It consists of two main components:
1.  **Policy Controller**: A Kubernetes Controller that reconciles `RuntimePolicy` custom resources, evaluating nodes against defined constraints and selecting the optimal candidate (e.g., the "greenest" node).
2.  **Label API**: A sidecar HTTP service that allows for dynamic, programmatic updates to node labels, facilitating external systems to update node metadata (like real-time green energy ratios) easily.

## Key Features

-   **Custom Policy Definitions**: Define placement rules using the `RuntimePolicy` CRD.
-   **Multi-Dimensional Constraints**:
    -   **Availability**: Enforce minimum cluster or node availability levels (e.g., "99.9%").
    -   **Network Latency**: Hard or soft limits on average cluster RTT.
    -   **Green Energy**: Select nodes based on renewable energy availability (Green Ratio).
    -   **Location**: Restrict workloads to specific regions or zones.
    -   **Hardware**: basic CPU/Memory/GPU checks (extensible).
    -   **Node Selector**: Select nodes based on specific labels.
-   **Hard Constraints**: Hard constraints act as strict filters that a node must satisfy to be considered.
-   **Soft Constraints**: Soft constraints are used to score and rank eligible nodes when multiple candidates are available.
-   **Smart Tie-Breaking**: Automatically select the best node among valid candidates (e.g., `tiebreaker: highest-green`).
-   **Prometheus Integration**: Fetches real-time metrics (like latency and historic availability) directly from a Prometheus instance.
-   **Dynamic Labeling API**: A REST interface to update node labels without needing direct `kubectl` access.

## Dependencies

-   **Kubernetes**: v1.23+ recommended.
-   **Prometheus**: Required for latency and availability-based metrics.
-   **Helm**: v3+ (for deployment).


### 1. Deployment

The project allows for easy deployment using **Helm**. The chart includes all necessary components, including the Controller, RBAC roles, and the Custom Resource Definitions (CRDs).

**Deploy the Chart:**

1.  Navigate to the chart directory:
    ```sh
    cd /application-policy-model-validator/dist/chart
    ```

2.  Install the chart (this installs the Controller and CRDs together):
    ```sh
helm upgrade --install rpmv ./charts/rpmv \
  --namespace {namespace} {--create-namespace} \
  --set env.PROM_URL=http://{prometheus-service-name}:{prometheus-service-port}
    ```

3.  Verify the installation:
    ```sh
    kubectl get pods -n enact
    ```

> **Note:** The CRDs are managed by the Helm chart. If you uninstall the chart, the CRDs may remain or be removed depending on the `crd.keep` value in `values.yaml`.

### 2. Configuration

Configuration is managed via the Helm chart's `values.yaml`. You can override these values during installation using `--set` or by providing a custom values file.

## Usage

### Defining a RuntimePolicy

Create a `RuntimePolicy` to find the best node for your application.

```yaml
apiVersion: enact.eu.enact.runtime.policies/v1alpha1
kind: RuntimePolicy
metadata:
  name: appl-test-1
  namespace: default
spec:
  nodeSelector:
    enact.eu/role: edge
    enact.eu/region: eu-west-1
    enact.eu/zone: eu-west-1a

  availability:
    requireReady: true
    clusterAvailability: "0.70"
    nodeAvailability: "0.70"

  location:
    mode: Hard
    regions:
      - eu-west-1
    zones:
      - eu-west-1a

  greenEnergy:
    minRatio: "0.7"
    mode: Hard

  clusterLatency:
    maxAvgMs: 50
    mode: Soft

  cpu:
    min: "2"
    max: "4"

  memory:
    min: "4Gi"
    max: "8Gi"

  gpu:
    model: "NVIDIA A100"
    memory: "40Gi"


  tiebreaker: highest-green
```

Apply it:
```sh
kubectl apply -f my-policy.yaml
```

Check the status to see the chosen node:
```sh
kubectl get runtimepolicy critical-green-workload -o yaml
```

### Using the Label API

The controller exposes an HTTP API (default port 8080) to update node labels. This is useful for external agents pushing dynamic metrics (like current solar output) to node labels.

**Update endpoint:** `POST /api/v1/nodes/:name/labels`

**Example Request:**
```bash
curl -X POST http://localhost:8080/api/v1/nodes/worker-node-1/labels \
  -H "Content-Type: application/json" \
  -d '{
    "add": {
        "enact.eu/green-ratio": "0.75",
        "enact.eu/region": "eu-south",
        "enact.eu/zone": "eu-west-1a",
        "enact.eu/role": "cloud-node"
    },
    "remove": ["old-label"]
  }'
```

---

## Development & Contribution

## License

Copyright 2025 UOWM.
Licensed under the Apache License, Version 2.0.
