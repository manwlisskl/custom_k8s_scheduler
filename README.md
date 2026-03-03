# Application Policy Model Validator

The **Application Policy Model Validator** is a Kubernetes Operator designed to enforce intelligent application placement policies. It continually validates and indicates the best candidate nodes for workloads based on a rich set of runtime constraints, including **availability**, **network latency**, **green energy usage**, and **geographic location**.
This project has received funding from the European Union’s “Horizon Europe” Programme Under Grant Agreement No 101135423 (ENACT).

It consists of two main components:
1.  **Policy Controller**: A Kubernetes Controller that reconciles `RuntimePolicy` custom resources, evaluating nodes against defined constraints and selecting the optimal candidate (e.g., the "greenest" node).
2.  **Label API**: The Label API is a service running alongside the Controller. It provides a direct mechanism to dynamically add, update, or remove labels on Kubernetes nodes via standard HTTP requests, facilitating external systems and administrators/users to update node metadata (like real-time green energy ratios) easily.

## Key Features

-   **Custom Policy Definitions**: Define placement rules using the `RuntimePolicy` CRD.
-   **Multi-Dimensional Constraints**:
    -   **Availability**: Enforce minimum cluster or node availability levels (e.g., "99.9%").
    -   **Network Latency**: Hard or soft limits on average cluster RTT.
    -   **Green Energy**: Select nodes based on renewable energy availability (Green Ratio).
    -   **Location**: Restrict workloads to specific regions or zones.
    -   **Hardware**: Definition of requested hardware resources (CPU,Memory,GPU).
    -   **Node Selector**: Indicate nodes based on specific labels.
-   **Hard Constraints**: Hard constraints act as strict filters that a node must satisfy to be considered.
-   **Soft Constraints**: Soft constraints are used to score and rank eligible nodes when multiple candidates are available.
-   **Smart Tie-Breaking**: Automatically indicate the best node among valid candidates (e.g., `tiebreaker: highest-green`).
-   **Prometheus Integration**: Fetches real-time metrics (like latency and historic availability) directly from a Prometheus instance.
-   **Label API**: A REST interface to update node labels without needing direct `kubectl` access.

## Dependencies

-   **Kubernetes**: v1.23+ recommended.
-   **Prometheus**: Required for latency and availability-based metrics.
-   **Helm**: v3+ (for deployment).

## Note 
Telemetry Data Collector and Monitoring Engine (TDCME) must be deployed.


### 1. Deployment

The project allows for easy deployment using **Helm**. The chart includes all necessary components, including the Controller, RBAC roles, and the Custom Resource Definitions (CRDs).

**Deploy the Chart:**

1.  Navigate to the chart directory:
    ```sh
    cd /application-policy-model-validator/dist/chart
    ```

2.  Install the chart (this installs the Controller and CRDs together):
    ```sh
    helm upgrade --install appl ./chart \
      --namespace {namespace} {--create-namespace} \ 
      --set controllerManager.container.env.METRICS_API_URL="" \
      --set controllerManager.container.env.CLUSTER_NAME=""
    ```

3.  Verify the installation:
    ```sh
    kubectl get pods -n {namespace}
    ```

Configuration is managed via the Helm chart's `values.yaml`. You can override these values during installation using `--set` or by providing a custom values file.

### Endpoints

### API Endpoints

| Endpoint | Description |
| :--- | :--- |
| `/api/v1/policies?{key}={value}` | Returns policies matching label `{key}: {value}` cluster-wide. |
| `/api/v1/namespaces/{namespace}/policies` | Returns all policies in the specified namespace. |
| `/api/v1/namespaces/{namespace}/policies?{key}={value}` | Returns policies matching label `{key}: {value}` in the specified namespace. |
| `GET /api/v1/policies?{k1}={v1}&{k2}={v2}` | Returns policies matching **multiple** labels simultaneously. |

**Example Usage:**
* Find policies for a specific app: `/api/v1/policies?app=my-service`
* Find production policies managed by 'foo': `/api/v1/policies?foo=bar&env=prod`

### Defining a RuntimePolicy

Create a `RuntimePolicy` custom resource to define placement preferences for your application.
The following example demonstrates a policy for a high-performance, green-aware edge workload.

**Goal:** Select the best available **edge node** in the **EU West** region that meets strict availability and green energy requirements, prioritizing the node with the highest green energy usage. Also it contains hardware resource requirements.

**This policy enforces the following:**
1.  **Role**: The node must have the label `enact.eu/role: edge`.
2.  **Availability**: Both the node and its cluster must have at least **70% availability**.
3.  **Location**: The node must be in the `eu-west-1` region and `eu-west-1a` zone.
4.  **Green Energy**: The node is required to run on at least **70% renewable energy**.
5.  **Performance**:
    *   **Latency**: Soft preference for avg cluster latency under **50ms**.
    *   **Hardware**: Preference for 2-4 CPUs, 4-8Gi RAM, and an NVIDIA A100 GPU.
6.  **Tiebreaker**: If multiple nodes satisfy all hard constraints, the one with the **highest green energy ratio** is chosen.

```yaml
apiVersion: enact.eu/v1alpha1
kind: RuntimePolicy
metadata:
  name: appl-test-1
  namespace: default
spec:
  nodeSelector:
    enact.eu/role: edge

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

How to apply it:

```sh
   kubectl apply -f {policy-file-name}.yaml
```

Check the status to see the chosen node:

```sh
kubectl get runtimepolicy {policy-name} -o yaml
```

###  Label API

```
1. Label nodes so the policy can match the node labels defined in it. 
Kubernetes node labels are the primary source of truth for the Controller's decision-making.

2. The controller exposes an HTTP API (default port 8080) to update node labels. 
Administrators/users can send HTTP `POST` requests to the API to modify labels for a specific node. 
The request body allows you to specify labels to add and remove in a single operation. See example below.
```

**Example Request:**
The following example adds labels for a node and removes an outdated label:

```bash
curl -X POST http://<service-api-name>.<namespace>.svc.cluster.local:8080/api/v1/nodes/{node-name}/labels \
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


