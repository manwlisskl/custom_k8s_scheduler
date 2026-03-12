/*
Copyright (c) 2025 UOWM

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.

SPDX-License-Identifier: Apache-2.0

Contributors:

	Athanasios Liatifis - lead developer, quality checks
	Emmanouil Skoularikis - developer, initial Dockerfile setup
	Dimitrios Pliatsios - developer, Dockerfile testing
	Panagiotis Sarigiannidis - academic supervision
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

type GPURequest struct {
	// If specified, AC must find a node with this exact capability (future logic).
	// For now: stored as-is in the CR.
	// +optional
	Model string `json:"model,omitempty"`

	// For now: stored as-is in the CR (e.g., "40Gi")
	// +optional
	Memory string `json:"memory,omitempty"`
}

type CPUConstraint struct {
	// +optional
	Min string `json:"min,omitempty"`

	// +optional
	Max string `json:"max,omitempty"`
}

type MemoryConstraint struct {
	// +optional
	Min string `json:"min,omitempty"`

	// +optional
	Max string `json:"max,omitempty"`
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
	// Minimum renewable share ratio [0..1] as string (e.g., "0.6" == 60%)
	// +kubebuilder:validation:Pattern=`^(0(\.\d+)?|1(\.0+)?)$`
	// +optional
	MinRatio *string `json:"minRatio,omitempty"`
	// +kubebuilder:validation:Enum=Hard;Soft
	// +optional
	Mode HardSoft `json:"mode,omitempty"`
}

type ClusterLatencyConstraint struct {
	// Max average cluster RTT in ms (computed by the operator periodically).
	// +optional
	MaxAvgMs *int64 `json:"maxAvgMs,omitempty"`
	// +kubebuilder:validation:Enum=Hard;Soft
	// +optional
	Mode HardSoft `json:"mode,omitempty"`
}

// RuntimePolicySpec defines the desired state of RuntimePolicy
type RuntimePolicySpec struct {
	// +optional
	NodeSelector map[string]string `json:"nodeSelector,omitempty"`

	// +optional
	CPU *CPUConstraint `json:"cpu,omitempty"`

	// +optional
	Memory *MemoryConstraint `json:"memory,omitempty"`

	// +optional
	GPU *GPURequest `json:"gpu,omitempty"`

	// +optional
	Availability *AvailabilityConstraint `json:"availability,omitempty"`
	// +optional
	Location *LocationConstraint `json:"location,omitempty"`
	// +optional
	GreenEnergy *GreenEnergyConstraint `json:"greenEnergy,omitempty"`
	// +optional
	ClusterLatency *ClusterLatencyConstraint `json:"clusterLatency,omitempty"`

	// Arbitrary workload labels for documentation/UI only (not used by controller).
	// +optional
	AppLabels map[string]string `json:"appLabels,omitempty"`

	// (Decorative) Namespace of the application this policy refers to.
	// Not used by the controller logic.
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	// +optional
	AppNamespace string `json:"appNamespace,omitempty"`

	// Declarative AI compliance preferences.
	// +optional
	AICompliance *AICompliance `json:"aiCompliance,omitempty"`
}

type AICompliance struct {
	// A list of AI regulations or frameworks.
	// Examples: "EU-AI-Act", "NIST-AI-RMF", "ISO-42001", "Canada-AIDA"
	// +optional
	Frameworks []string `json:"frameworks,omitempty"`

	// The self-declared risk category of the AI system under those frameworks (e.g., "High", "Minimal").
	// +optional
	RiskTier string `json:"riskTier,omitempty"`
}

type NodeMetricsSnapshot struct {
	Name   string `json:"name"`
	Ready  bool   `json:"ready"`
	Region string `json:"region,omitempty"`
	Zone   string `json:"zone,omitempty"`
	// green ratio 0..1 serialized as string (from label)
	// +kubebuilder:validation:Pattern=`^(0(\.\d+)?|1(\.0+)?)$`
	GreenRatio *string `json:"greenRatio,omitempty"`
	// availability ratio 0..1 serialized as string
	// +kubebuilder:validation:Pattern=`^(0(\.\d+)?|1(\.0+)?)$`
	Availability *string `json:"availability,omitempty"`
	// scoring result (vector distance)
	// +optional
	Score *string `json:"score,omitempty"`
}

type ClusterMetricsSnapshot struct {
	// ratio 0..1 serialized as string
	// +kubebuilder:validation:Pattern=`^(0(\.\d+)?|1(\.0+)?)$`
	Availability string `json:"availability"`
	// New: operator’s last measured cluster avg latency (ms) over the window.
	// +optional
	AvgLatencyMs *int64 `json:"avgLatencyMs,omitempty"`
}

// RejectedNode records a candidate that survived hard constraints but was not
// selected as the winner by the vector-distance ranking.
type RejectedNode struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// RuntimePolicyStatus defines the observed state of RuntimePolicy.
type RuntimePolicyStatus struct {
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// +optional
	Candidates []NodeMetricsSnapshot `json:"candidates,omitempty"`

	// RejectedNodes lists the candidates that passed hard constraints but were
	// not chosen, together with a short human-readable reason.
	// +optional
	RejectedNodes []RejectedNode `json:"rejectedNodes,omitempty"`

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
