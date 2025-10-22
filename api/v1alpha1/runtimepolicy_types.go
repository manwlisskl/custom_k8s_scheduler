/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type HardSoft string

const (
	Hard HardSoft = "Hard"
	Soft HardSoft = "Soft"
)

type LatencyConstraint struct {
	// Max average RTT in ms from an anchor to the node (implementation-defined anchor).
	// +optional
	MaxAvgMs *int64 `json:"maxAvgMs,omitempty"`
	// +kubebuilder:validation:Enum=Hard;Soft
	// +optional
	Mode HardSoft `json:"mode,omitempty"`
}

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

type AvailabilityConstraint struct {
	// Require NodeReady == True
	// +optional
	RequireReady *bool `json:"requireReady,omitempty"`
	// Cluster availability minimum [0..1]
	// +optional
	MinClusterAvailability *int32 `json:"minClusterAvailability,omitempty"`
}

type LocationConstraint struct {
	// Match any of these regions/zones (standard topology labels) if provided.
	// +optional
	Regions []string `json:"regions,omitempty"`
	// +optional
	Zones []string `json:"zones,omitempty"`
	// +kubebuilder:validation:Enum=Hard;Soft
	// +optional
	Mode HardSoft `json:"mode,omitempty"`
}

type GreenEnergyConstraint struct {
	// Minimum renewable share percent [0..100]
	// +optional
	MinPercent *int64 `json:"minPercent,omitempty"`
	// +kubebuilder:validation:Enum=Hard;Soft
	// +optional
	Mode HardSoft `json:"mode,omitempty"`
}

// RuntimePolicySpec defines the desired state of RuntimePolicy
type RuntimePolicySpec struct {
	// INSERT ADDITIONAL SPEC FIELDS - desired state of cluster
	// Important: Run "make" to regenerate code after modifying this file
	// The following markers will use OpenAPI v3 schema to validate the value
	// More info: https://book.kubebuilder.io/reference/markers/crd-validation.html

	// foo is an example field of RuntimePolicy. Edit runtimepolicy_types.go to remove/update
	// +optional
	NodeSelector map[string]string `json:"nodeSelector,omitempty"`

	// Constraints
	// +optional
	Availability *AvailabilityConstraint `json:"availability,omitempty"`
	// +optional
	Latency *LatencyConstraint `json:"latency,omitempty"`
	// +optional
	Location *LocationConstraint `json:"location,omitempty"`
	// +optional
	GreenEnergy *GreenEnergyConstraint `json:"greenEnergy,omitempty"`

	// Source used to compute latency (impl-defined; e.g., service/pod/ip)
	// +optional
	LatencyAnchor string `json:"latencyAnchor,omitempty"`

	// Tie-breaker when multiple nodes pass hard constraints.
	// +kubebuilder:validation:Enum=lowest-latency;highest-green;random
	// +optional
	Tiebreaker string `json:"tiebreaker,omitempty"`
}

type NodeMetricsSnapshot struct {
	Name         string `json:"name"`
	Ready        bool   `json:"ready"`
	AvgLatencyMs *int64 `json:"avgLatencyMs,omitempty"`
	Region       string `json:"region,omitempty"`
	Zone         string `json:"zone,omitempty"`
	GreenPercent *int64 `json:"greenPercent,omitempty"`
}

type ClusterMetricsSnapshot struct {
	Availability int32 `json:"availability"`
}

// RuntimePolicyStatus defines the observed state of RuntimePolicy.
type RuntimePolicyStatus struct {
	// INSERT ADDITIONAL STATUS FIELD - define observed state of cluster
	// Important: Run "make" to regenerate code after modifying this file

	// For Kubernetes API conventions, see:
	// https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md#typical-status-properties

	// conditions represent the current state of the RuntimePolicy resource.
	// Each condition has a unique type and reflects the status of a specific aspect of the resource.
	//
	// Standard condition types include:
	// - "Available": the resource is fully functional
	// - "Progressing": the resource is being created or updated
	// - "Degraded": the resource failed to reach or maintain its desired state
	//
	// The status of each condition is one of True, False, or Unknown.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// Candidates considered (you may trim to top N to keep status small)
	// +optional
	Candidates []NodeMetricsSnapshot `json:"candidates,omitempty"`

	// Final decision (node name; add cluster if you later go multi-cluster)
	// +optional
	ChosenNode string `json:"chosenNode,omitempty"`
	// +optional
	ChosenCluster string `json:"chosenCluster,omitempty"`

	// Snapshot of cluster-level metrics used in the decision
	// +optional
	Cluster ClusterMetricsSnapshot `json:"cluster,omitempty"`

	// Human readable explanation
	// +optional
	Reason string `json:"reason,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// RuntimePolicy is the Schema for the runtimepolicies API
type RuntimePolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   RuntimePolicySpec   `json:"spec"`
	Status RuntimePolicyStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// RuntimePolicyList contains a list of RuntimePolicy
type RuntimePolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []RuntimePolicy `json:"items"`
}

func init() {
	SchemeBuilder.Register(&RuntimePolicy{}, &RuntimePolicyList{})
}
