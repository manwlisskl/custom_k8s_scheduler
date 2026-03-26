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
	"fmt"
	"math"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type HardSoft string

const (
	Hard HardSoft = "Hard"
	Soft HardSoft = "Soft"
)

// NOTE: json tags must be lowerCamelCase.
type AvailabilityConstraint struct {
	// Require NodeReady == True
	// +optional
	RequireReady *bool `json:"requireReady,omitempty"`

	// Cluster availability minimum [0..1]
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=1
	// +optional
	ClusterAvailability *float64 `json:"clusterAvailability,omitempty"`

	// Minimum per-node availability over the lookback window (ratio 0..1)
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=1
	// +optional
	NodeAvailability *float64 `json:"nodeAvailability,omitempty"`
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
	Min *float64 `json:"min,omitempty"`

	// +optional
	Max *float64 `json:"max,omitempty"`
}

type MemoryConstraint struct {
	// +optional
	Min *float64 `json:"min,omitempty"`

	// +optional
	Max *float64 `json:"max,omitempty"`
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
	// Minimum renewable share ratio [0..1] (e.g., 0.6 == 60%)
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=1
	// +optional
	MinRatio *float64 `json:"minRatio,omitempty"`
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
	Name string `json:"name"`

	// characteristics
	Ready  bool   `json:"ready"`
	Region string `json:"region,omitempty"`
	Zone   string `json:"zone,omitempty"`

	// metrics
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=1
	// +optional
	GreenRatio *float64 `json:"greenRatio,omitempty"`
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=1
	// +optional
	Availability *float64 `json:"availability,omitempty"`

	// scoring result (vector distance)
	// +optional
	Score *float64 `json:"score,omitempty"`
}

type ClusterMetricsSnapshot struct {
	// ratio 0..1
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=1
	Availability float64 `json:"availability"`
	// New: operator’s last measured cluster avg latency (ms) over the window.
	// +optional
	AvgLatencyMs *int64 `json:"avgLatencyMs,omitempty"`
}

// NodeMetrics is a high-level structure containing characteristis and float64 metric values.
type NodeMetrics struct {
	Name           string  `json:"name"`
	Ready          bool    `json:"ready"`
	Region         string  `json:"region"`
	Zone           string  `json:"zone"`
	Availability   float64 `json:"availability"`
	GreenRatio     float64 `json:"greenRatio"`
	CPUAvailable   float64 `json:"cpuAvailable"`    // in cores
	MemoryAvailable float64 `json:"memoryAvailable"` // in MB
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

func (r *RuntimePolicy) PassesHard(m *NodeMetrics, clusterAvail float64, clusterAvgMs *int64) (bool, string) {
	spec := r.Spec

	// Cluster-level gates
	if spec.Availability != nil && spec.Availability.ClusterAvailability != nil {
		if clusterAvail < *spec.Availability.ClusterAvailability {
			return false, fmt.Sprintf("cluster availability %.2f below min %.2f", clusterAvail, *spec.Availability.ClusterAvailability)
		}
	}

	if spec.ClusterLatency != nil && spec.ClusterLatency.Mode == Hard && spec.ClusterLatency.MaxAvgMs != nil {
		if clusterAvgMs == nil || *clusterAvgMs > *spec.ClusterLatency.MaxAvgMs {
			cur := int64(-1)
			if clusterAvgMs != nil {
				cur = *clusterAvgMs
			}
			return false, fmt.Sprintf("cluster avg latency %dms exceeds max %dms", cur, *spec.ClusterLatency.MaxAvgMs)
		}
	}

	// Node-level gates
	if spec.Availability != nil && spec.Availability.RequireReady != nil && *spec.Availability.RequireReady && !m.Ready {
		return false, "node not ready"
	}

	if spec.Availability != nil && spec.Availability.NodeAvailability != nil {
		if m.Availability < *spec.Availability.NodeAvailability {
			return false, fmt.Sprintf("node availability %.2f below min %.2f", m.Availability, *spec.Availability.NodeAvailability)
		}
	}

	if spec.GreenEnergy != nil && spec.GreenEnergy.Mode == Hard && spec.GreenEnergy.MinRatio != nil {
		if m.GreenRatio < *spec.GreenEnergy.MinRatio {
			return false, fmt.Sprintf("green ratio %.2f below min %.2f", m.GreenRatio, *spec.GreenEnergy.MinRatio)
		}
	}

	if spec.CPU != nil {
		if spec.CPU.Min != nil && m.CPUAvailable < *spec.CPU.Min {
			return false, fmt.Sprintf("node CPU available %.2f below min %.2f", m.CPUAvailable, *spec.CPU.Min)
		}
		if spec.CPU.Max != nil && m.CPUAvailable > *spec.CPU.Max {
			return false, fmt.Sprintf("node CPU available %.2f exceeds max %.2f", m.CPUAvailable, *spec.CPU.Max)
		}
	}

	if spec.Memory != nil {
		if spec.Memory.Min != nil && m.MemoryAvailable < *spec.Memory.Min {
			return false, fmt.Sprintf("node memory available %.2f below min %.2f", m.MemoryAvailable, *spec.Memory.Min)
		}
		if spec.Memory.Max != nil && m.MemoryAvailable > *spec.Memory.Max {
			return false, fmt.Sprintf("node memory available %.2f exceeds max %.2f", m.MemoryAvailable, *spec.Memory.Max)
		}
	}

	if spec.Location != nil && spec.Location.Mode == Hard {
		if len(spec.Location.Regions) > 0 {
			found := false
			for _, r := range spec.Location.Regions {
				if r == m.Region {
					found = true
					break
				}
			}
			if !found {
				return false, fmt.Sprintf("node region %q not in allowed regions %v", m.Region, spec.Location.Regions)
			}
		}
		if len(spec.Location.Zones) > 0 {
			found := false
			for _, z := range spec.Location.Zones {
				if z == m.Zone {
					found = true
					break
				}
			}
			if !found {
				return false, fmt.Sprintf("node zone %q not in allowed zones %v", m.Zone, spec.Location.Zones)
			}
		}
	}

	return true, ""
}


func (r *RuntimePolicy) CalculateScore(m *NodeMetrics, clusterAvgMs *int64) float64 {
	spec := r.Spec
	var sumSq float64

	// 1. Latency (Lower is better): Penalize if actual > target
	if spec.ClusterLatency != nil && spec.ClusterLatency.MaxAvgMs != nil {
		target := float64(*spec.ClusterLatency.MaxAvgMs)
		actual := 0.0
		if clusterAvgMs != nil {
			actual = float64(*clusterAvgMs)
		}
		// Only penalize if actual > target (0-clipping)
		diff := math.Max(0, actual-target)
		sumSq += diff * diff
	}

	// 2. Availability (Higher is better): Penalize if actual < target
	if spec.Availability != nil && spec.Availability.NodeAvailability != nil {
		target := *spec.Availability.NodeAvailability
		actual := m.Availability
		// Only penalize if actual < target (0-clipping)
		diff := math.Max(0, target-actual)
		sumSq += diff * diff
	}

	// 3. Green Energy (Higher is better): Penalize if actual < target
	if spec.GreenEnergy != nil && spec.GreenEnergy.MinRatio != nil {
		target := *spec.GreenEnergy.MinRatio
		actual := m.GreenRatio
		// Only penalize if actual < target (0-clipping)
		diff := math.Max(0, target-actual)
		sumSq += diff * diff
	}

	return math.Sqrt(sumSq)
}

func init() {
	SchemeBuilder.Register(&RuntimePolicy{}, &RuntimePolicyList{})
}
