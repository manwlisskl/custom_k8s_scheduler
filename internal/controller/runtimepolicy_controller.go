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

package controller

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	enacteuv1alpha1 "gitlab.ithaca.ece.uowm.gr/enact/application-policy-model-validator/api/v1alpha1"
)

// RuntimePolicyReconciler reconciles a RuntimePolicy object
type RuntimePolicyReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=enact.eu.enact.runtime.policies,resources=runtimepolicies,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=enact.eu.enact.runtime.policies,resources=runtimepolicies/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=enact.eu.enact.runtime.policies,resources=runtimepolicies/finalizers,verbs=update

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the RuntimePolicy object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.22.1/pkg/reconcile

const availabilityAnnotation = "node-annotator.io/availability"

func (r *RuntimePolicyReconciler) GetNodeRoles(ctx context.Context) (controlPlaneNodes, workerNodes []corev1.Node, err error) {
	logger := logf.FromContext(ctx)

	var allNodes corev1.NodeList
	if err := r.List(ctx, &allNodes); err != nil {
		logger.Error(err, "failed to list nodes")
		return nil, nil, err
	}

	// The label key for identifying control-plane nodes.
	// We also check for the older "master" role for compatibility.
	controlPlaneLabels := []string{
		"node-role.kubernetes.io/control-plane",
		"node-role.kubernetes.io/master",
	}

	for _, node := range allNodes.Items {
		isControlPlane := false
		labels := node.GetLabels()

		for _, label := range controlPlaneLabels {
			if _, ok := labels[label]; ok {
				isControlPlane = true
				break
			}
		}

		if isControlPlane {
			controlPlaneNodes = append(controlPlaneNodes, node)
		} else {
			workerNodes = append(workerNodes, node)
		}
	}

	return controlPlaneNodes, workerNodes, nil
}

// isNodeReady checks if the node's Ready condition is True.
func isNodeReady(node corev1.Node) bool {
	for _, condition := range node.Status.Conditions {
		if condition.Type == corev1.NodeReady {
			return condition.Status == corev1.ConditionTrue
		}
	}
	return false
}

func (r *RuntimePolicyReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := logf.FromContext(ctx)

	// TODO(user): your logic here
	var nodeList corev1.NodeList
	if err := r.List(ctx, &nodeList); err != nil {
		logger.Error(err, "unable to list nodes")
	}
	annotatedCount := 0
	nodesReady, totalNodes, _ := GetNodeRoles(ctx)

	for _, node := range nodeList.Items {
		// Determine the node's availability
		isReady := isNodeReady(node)
		availabilityValue := fmt.Sprintf("%t", isReady)

		// Update annotation only if it has changed
		currentAnnotation, exists := node.Annotations[availabilityAnnotation]
		if exists && currentAnnotation == availabilityValue {
			logger.Info("Node is already correctly annotated, skipping", "Node", node.Name)
			continue
		}
		patch := client.MergeFrom(node.DeepCopy())

		annotations := node.GetAnnotations()
		if annotations == nil {
			annotations = make(map[string]string)
		}
		annotations[availabilityAnnotation] = availabilityValue
		node.SetAnnotations(annotations)

		if err := r.Patch(ctx, &node, patch); err != nil {
			logger.Error(err, "Failed to apply annotation to node", "Node", node.Name)
			// We can choose to continue or return an error. Let's continue for now.
			continue
		}

		logger.Info("Successfully applied annotation to node", "Node", node.Name, "Availability", availabilityValue)
		annotatedCount++
	}

	// Re-check after 5 minutes.
	logger.Info("Reconciliation complete. Will reconcile again in 5 minutes.")
	return ctrl.Result{RequeueAfter: 5 * time.Minute}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *RuntimePolicyReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&enacteuv1alpha1.RuntimePolicy{}).
		Named("runtimepolicy").
		Complete(r)
}
