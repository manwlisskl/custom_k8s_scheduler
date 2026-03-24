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

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/sets"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/kube-scheduler/framework"
	enacteuv1alpha1 "gitlab.ithaca.ece.uowm.gr/enact/application-policy-model-validator/api/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	Name             = "CustomScheduler"
	PolicyAnnotation = "runtimepolicy.eu/policy"
)

type CustomScheduler struct {
	handle framework.Handle
	client client.Client
}

var _ framework.PreFilterPlugin = &CustomScheduler{}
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

	return &CustomScheduler{
		handle: h,
		client: c,
	}, nil
}

func (s *CustomScheduler) Name() string {
	return Name
}

func (s *CustomScheduler) PreFilter(ctx context.Context, state framework.CycleState, pod *corev1.Pod, nodes []framework.NodeInfo) (*framework.PreFilterResult, *framework.Status) {
	policyName := pod.Annotations[PolicyAnnotation]
	if policyName == "" {
		return nil, nil
	}

	var rp enacteuv1alpha1.RuntimePolicy
	if err := s.client.Get(ctx, client.ObjectKey{Name: policyName, Namespace: pod.Namespace}, &rp); err != nil {
		return nil, framework.NewStatus(framework.Error, fmt.Sprintf("failed to get policy %s: %v", policyName, err))
	}

	if rp.Status.ChosenNode == "" {
		return nil, framework.NewStatus(framework.Unschedulable, "controller has not yet chosen a node for this policy")
	}

	// Surgically target ONLY the chosen node.
	// The scheduler will skip scanning all other nodes for this pod.
	return &framework.PreFilterResult{
		NodeNames: sets.New(rp.Status.ChosenNode),
	}, nil
}

func (s *CustomScheduler) PreFilterExtensions() framework.PreFilterExtensions {
	return nil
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

	// Although PreFilter already limited the pool to the ChosenNode, we keep this for consistency.
	// In the hybrid approach, we let the default K8s plugins (ResourcesFit, Taints, etc.)
	// perform the "sanity checks". If those pass and this is the ChosenNode, we return nil.
	
	var rp enacteuv1alpha1.RuntimePolicy
	if err := s.client.Get(ctx, client.ObjectKey{Name: policyName, Namespace: pod.Namespace}, &rp); err != nil {
		return framework.NewStatus(framework.Error, fmt.Sprintf("failed to get policy %s: %v", policyName, err))
	}

	if node.Name != rp.Status.ChosenNode {
		return framework.NewStatus(framework.Unschedulable, fmt.Sprintf("node %s is not the chosen node %s from policy status", node.Name, rp.Status.ChosenNode))
	}

	return nil
}

func (s *CustomScheduler) Score(ctx context.Context, state framework.CycleState, pod *corev1.Pod, nodeInfo framework.NodeInfo) (int64, *framework.Status) {
	return 0, nil
}

func (s *CustomScheduler) ScoreExtensions() framework.ScoreExtensions {
	return nil
}
