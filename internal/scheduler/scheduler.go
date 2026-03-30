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
	"sigs.k8s.io/controller-runtime/pkg/cache"
)

const (
	Name             = "CustomScheduler"
	PolicyAnnotation = "runtimepolicy.eu/policy"
)

type CustomScheduler struct {
	handle framework.Handle
	reader cache.Cache
}

var _ framework.PreFilterPlugin = &CustomScheduler{}

func New(ctx context.Context, obj runtime.Object, h framework.Handle) (framework.Plugin, error) {
	scheme := runtime.NewScheme()
	// We only include our custom types to keeps the cache lean and fast at startup
	utilruntime.Must(enacteuv1alpha1.AddToScheme(scheme))
	// Necessary for metadata lookups
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))

	// Specialized cache that only watches your RuntimePolicy resource
	c, err := cache.New(h.KubeConfig(), cache.Options{
		Scheme: scheme,
		ByObject: map[client.Object]cache.ByObject{
			&enacteuv1alpha1.RuntimePolicy{}: {},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create cache: %v", err)
	}

	// Starting the cache in a separate goroutine
	go func() {
		if err := c.Start(context.Background()); err != nil {
			utilruntime.HandleError(fmt.Errorf("failed to start scheduler cache: %v", err))
		}
	}()

	// Wait for the cache to sync before continuing to ensure valid scheduling
	if !c.WaitForCacheSync(context.Background()) {
		return nil, fmt.Errorf("failed to sync scheduler cache")
	}

	return &CustomScheduler{
		handle: h,
		reader: c,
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
	if err := s.reader.Get(ctx, client.ObjectKey{Name: policyName, Namespace: pod.Namespace}, &rp); err != nil {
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


