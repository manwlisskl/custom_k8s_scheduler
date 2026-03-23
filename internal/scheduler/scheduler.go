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
*/

package scheduler

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/kube-scheduler/framework"

	enacteuv1alpha1 "gitlab.ithaca.ece.uowm.gr/enact/application-policy-model-validator/api/v1alpha1"
	"gitlab.ithaca.ece.uowm.gr/enact/application-policy-model-validator/internal/controller"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	Name             = "CustomScheduler"
	PolicyAnnotation = "runtimepolicy.eu/policy"
)

type CustomScheduler struct {
	handle  framework.Handle
	client  client.Client
	metrics controller.MetricsProvider
}

var _ framework.FilterPlugin = &CustomScheduler{}
var _ framework.ScorePlugin = &CustomScheduler{}

func New(ctx context.Context, obj runtime.Object, h framework.Handle) (framework.Plugin, error) {
	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(enacteuv1alpha1.AddToScheme(scheme))

	c, err := client.New(h.KubeConfig(), client.Options{Scheme: scheme})
	if err != nil {
		return nil, err
	}

	metrics := controller.NewApiMetricsFromEnv()
	var mp controller.MetricsProvider = metrics
	if metrics == nil {
		mp = controller.NoopMetrics{}
	}

	return &CustomScheduler{
		handle:  h,
		client:  c,
		metrics: mp,
	}, nil
}

func (s *CustomScheduler) Name() string {
	return Name
}

func (s *CustomScheduler) Filter(ctx context.Context, state framework.CycleState, pod *corev1.Pod, nodeInfo framework.NodeInfo) *framework.Status {
	policyName := pod.Annotations[PolicyAnnotation]
	if policyName == "" {
		return nil
	}

	node := nodeInfo.Node()
	if node == nil {
		return framework.NewStatus(framework.Error, "node not found")
	}

	var rp enacteuv1alpha1.RuntimePolicy
	if err := s.client.Get(ctx, client.ObjectKey{Name: policyName, Namespace: pod.Namespace}, &rp); err != nil {
		return framework.NewStatus(framework.Error, fmt.Sprintf("failed to get policy %s: %v", policyName, err))
	}

	// NEW: Strictly follow the controller's decision if it has chosen a node
	if rp.Status.ChosenNode != "" && node.Name != rp.Status.ChosenNode {
		return framework.NewStatus(framework.Unschedulable, fmt.Sprintf("node %s is not the chosen node %s from policy status", node.Name, rp.Status.ChosenNode))
	}

	// Dynamic metrics from provider
	clusterAvgMs, _ := s.metrics.GetClusterLatency(ctx)
	clusterAvailPtr, _ := s.metrics.GetClusterAvailability(ctx)
	clusterAvail := 1.0
	if clusterAvailPtr != nil {
		clusterAvail = *clusterAvailPtr
	}

	m, err := s.metrics.GetNodeMetrics(ctx, node.Name)
	if err != nil {
		return framework.NewStatus(framework.Error, fmt.Sprintf("failed to get metrics for node %s: %v", node.Name, err))
	}
	m.Ready = isNodeReady(node)
	var podList corev1.PodList
	if err := s.client.List(ctx, &podList, client.MatchingFields{"spec.nodeName": node.Name}); err != nil {
		_ = s.client.List(ctx, &podList)
	}

	allocCPU := float64(node.Status.Allocatable.Cpu().MilliValue()) / 1000.0
	allocMem := float64(node.Status.Allocatable.Memory().Value()) / (1024 * 1024)
	reqCPU := 0.0
	reqMem := 0.0
	for _, p := range podList.Items {
		if p.Spec.NodeName != node.Name || p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
			continue
		}
		for _, c := range p.Spec.Containers {
			reqCPU += float64(c.Resources.Requests.Cpu().MilliValue()) / 1000.0
			reqMem += float64(c.Resources.Requests.Memory().Value()) / (1024 * 1024)
		}
	}
	m.CPUAvailable = math.Max(0, allocCPU-reqCPU)
	m.MemoryAvailable = math.Max(0, allocMem-reqMem)
	m.GreenRatio = greenRatioOfLabels(node.Labels)

	if ok, reason := rp.PassesHard(m, clusterAvail, clusterAvgMs); !ok {
		return framework.NewStatus(framework.Unschedulable, reason)
	}

	return nil
}

func (s *CustomScheduler) Score(ctx context.Context, state framework.CycleState, pod *corev1.Pod, nodeInfo framework.NodeInfo) (int64, *framework.Status) {
	policyName := pod.Annotations[PolicyAnnotation]
	if policyName == "" {
		return 0, nil
	}

	var rp enacteuv1alpha1.RuntimePolicy
	if err := s.client.Get(ctx, client.ObjectKey{Name: policyName, Namespace: pod.Namespace}, &rp); err != nil {
		return 0, framework.NewStatus(framework.Error, fmt.Sprintf("failed to get policy %s: %v", policyName, err))
	}

	node := nodeInfo.Node()

	clusterAvgMs, _ := s.metrics.GetClusterLatency(ctx)
	m, err := s.metrics.GetNodeMetrics(ctx, node.Name)
	if err != nil {
		return 0, framework.NewStatus(framework.Error, fmt.Sprintf("failed to get metrics for node %s: %v", node.Name, err))
	}
	m.Ready = isNodeReady(node)
	m.GreenRatio = greenRatioOfLabels(node.Labels)

	var podList corev1.PodList
	if err := s.client.List(ctx, &podList, client.MatchingFields{"spec.nodeName": node.Name}); err != nil {
		_ = s.client.List(ctx, &podList)
	}

	allocCPU := float64(node.Status.Allocatable.Cpu().MilliValue()) / 1000.0
	allocMem := float64(node.Status.Allocatable.Memory().Value()) / (1024 * 1024)
	reqCPU := 0.0
	reqMem := 0.0
	for _, p := range podList.Items {
		if p.Spec.NodeName != node.Name || p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
			continue
		}
		for _, c := range p.Spec.Containers {
			reqCPU += float64(c.Resources.Requests.Cpu().MilliValue()) / 1000.0
			reqMem += float64(c.Resources.Requests.Memory().Value()) / (1024 * 1024)
		}
	}
	m.CPUAvailable = math.Max(0, allocCPU-reqCPU)
	m.MemoryAvailable = math.Max(0, allocMem-reqMem)

	score := rp.CalculateScore(m, clusterAvgMs)

	// Scheduling framework scores are usually in range [0, 100] or [0, MaxNodeScore]
	// CalculateScore returns a distance (lower is better). We need to invert it.
	// For now, let's do a simple inversion.
	normalizedScore := int64(100 - score)
	if normalizedScore < 0 {
		normalizedScore = 0
	}

	return normalizedScore, nil
}

func (s *CustomScheduler) ScoreExtensions() framework.ScoreExtensions {
	return nil
}

func isNodeReady(node *corev1.Node) bool {
	for _, condition := range node.Status.Conditions {
		if condition.Type == corev1.NodeReady {
			return condition.Status == corev1.ConditionTrue
		}
	}
	return false
}

func greenRatioOfLabels(labels map[string]string) float64 {
	if gr := strings.TrimSpace(labels[controller.LabelGreenRatio]); gr != "" {
		if f, err := strconv.ParseFloat(gr, 64); err == nil {
			return f
		}
	}
	return 0
}
