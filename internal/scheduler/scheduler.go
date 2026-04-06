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
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/dynamic/dynamicinformer"
	"k8s.io/client-go/tools/cache"
	"k8s.io/klog/v2"
	"k8s.io/kube-scheduler/framework"
	enacteuv1alpha1 "gitlab.ithaca.ece.uowm.gr/enact/application-policy-model-validator/api/v1alpha1"
)

const (
	Name             = "CustomScheduler"
	PolicyAnnotation = "runtimepolicy.eu/policy"
)

type CustomScheduler struct {
	handle framework.Handle
	lister cache.GenericLister
}

var (
	// Singleton factory to avoid redundant cache initialization
	customInformerFactory dynamicinformer.DynamicSharedInformerFactory
	once                  sync.Once
	stopCh                = make(chan struct{})
)

var _ framework.PreFilterPlugin = &CustomScheduler{}

func New(ctx context.Context, obj runtime.Object, h framework.Handle) (framework.Plugin, error) {
	gvr := enacteuv1alpha1.GroupVersion.WithResource("runtimepolicies")
	klog.V(2).InfoS("Initializing CustomScheduler plugin", "gvr", gvr)

	var informer cache.SharedIndexInformer
	once.Do(func() {
		klog.V(2).InfoS("Creating custom dynamic informer factory for RuntimePolicy")
		dynamicClient, err := dynamic.NewForConfig(h.KubeConfig())
		if err != nil {
			klog.ErrorS(err, "Failed to create dynamic client for scheduler cache")
			return
		}
		// Using a long-lived stop channel for the lifecycle of the scheduler binary
		customInformerFactory = dynamicinformer.NewDynamicSharedInformerFactory(dynamicClient, 0)
		customInformerFactory.Start(stopCh)
	})

	if customInformerFactory == nil {
		return nil, fmt.Errorf("failed to create custom informer factory")
	}

	genericInformer := customInformerFactory.ForResource(gvr)
	informer = genericInformer.Informer()

	// Wait for the cache with a 10-second timeout to avoid hanging the scheduler startup indefinitely
	klog.V(2).InfoS("Waiting for custom informer cache sync")
	syncCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if !cache.WaitForCacheSync(syncCtx.Done(), informer.HasSynced) {
		klog.Warning("Custom informer cache failed to sync within timeout; first scheduling attempts might fail")
	} else {
		count := 0
		if items, err := genericInformer.Lister().List(labels.Everything()); err == nil {
			count = len(items)
		}
		klog.V(2).InfoS("Custom informer cache synced effectively", "policy_count", count)
	}

	return &CustomScheduler{
		handle: h,
		lister: genericInformer.Lister(),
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

	// Fetching the object from the scheduler's shared informer cache.
	// This avoids the expensive DeepCopy overhead that was occurring with the redundant controller-runtime cache,
	// which is the primary bottleneck when dealing with objects containing large status fields.
	obj, err := s.lister.ByNamespace(pod.Namespace).Get(policyName)
	if err != nil {
		return nil, framework.NewStatus(framework.Error, fmt.Sprintf("failed to get policy %s: %v", policyName, err))
	}

	var chosenNode string
	if rp, ok := obj.(*enacteuv1alpha1.RuntimePolicy); ok {
		chosenNode = rp.Status.ChosenNode
	} else if unstr, ok := obj.(*unstructured.Unstructured); ok {
		// Optimized field extraction for unstructured objects
		chosenNode, _, _ = unstructured.NestedString(unstr.Object, "status", "chosenNode")
	}

	if chosenNode == "" {
		return nil, framework.NewStatus(framework.Unschedulable, "controller has not yet chosen a node for this policy")
	}

	// Surgically target ONLY the chosen node.
	return &framework.PreFilterResult{
		NodeNames: sets.New(chosenNode),
	}, nil
}

func (s *CustomScheduler) PreFilterExtensions() framework.PreFilterExtensions {
	return nil
}


