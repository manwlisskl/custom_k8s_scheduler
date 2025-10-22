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

// NOTE: json tags must be lowerCamelCase; changed to strings with regex 0..1.
type AvailabilityConstraint struct {
	// Require NodeReady == True
	// +optional
	RequireReady *bool `json:"requireReady,omitempty"`

	// Cluster availability minimum [0..1] as string
	// +kubebuilder:validation:Pattern=`^(0(\.\d+)?|1(\.0+)?)$`
	// +optional
	ClusterAvailability *string `json:"clusterAvailability,omitempty"`

	// Minimum per-node availability over the lookback window (ratio 0..1) as string
	// +kubebuilder:validation:Pattern=`^(0(\.\d+)?|1(\.0+)?)$`
	// +optional
	NodeAvailability *string `json:"nodeAvailability,omitempty"`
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
	// availability ratio 0..1 serialized as string
	// +kubebuilder:validation:Pattern=`^(0(\.\d+)?|1(\.0+)?)$`
	Availability *string `json:"availability,omitempty"`
}

type ClusterMetricsSnapshot struct {
	// ratio 0..1 serialized as string
	// +kubebuilder:validation:Pattern=`^(0(\.\d+)?|1(\.0+)?)$`
	Availability string `json:"availability"`
}

// RuntimePolicyStatus defines the observed state of RuntimePolicy.
type RuntimePolicyStatus struct {
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// +optional
	Candidates []NodeMetricsSnapshot `json:"candidates,omitempty"`

	// +optional
	ChosenNode string `json:"chosenNode,omitempty"`
	// +optional
	ChosenCluster string `json:"chosenCluster,omitempty"`

	// +optional
	Cluster ClusterMetricsSnapshot `json:"cluster,omitempty"`

	// +optional
	Reason string `json:"reason,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

type RuntimePolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   RuntimePolicySpec   `json:"spec"`
	Status RuntimePolicyStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
type RuntimePolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []RuntimePolicy `json:"items"`
}

func init() {
	SchemeBuilder.Register(&RuntimePolicy{}, &RuntimePolicyList{})
}
