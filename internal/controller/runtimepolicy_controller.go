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

package controller

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	enacteuv1alpha1 "gitlab.ithaca.ece.uowm.gr/enact/application-policy-model-validator/api/v1alpha1"
)

const (
	LabelGreenRatio = "enact.eu/green-ratio"
	LabelRegion     = "enact.eu/region"
	LabelZone       = "enact.eu/zone"
)

type RuntimePolicyReconciler struct {
	client.Client
	Scheme  *runtime.Scheme
	Metrics MetricsProvider
}

// +kubebuilder:rbac:groups=enact.eu,resources=runtimepolicies,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=enact.eu,resources=runtimepolicies/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=enact.eu,resources=runtimepolicies/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=nodes,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=nodes,verbs=get;list;watch;update;patch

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

	var rp enacteuv1alpha1.RuntimePolicy
	if err := r.Get(ctx, req.NamespacedName, &rp); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !rp.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}

	// Dynamic metrics from provider
	clusterAvgMs, errL := r.Metrics.GetClusterLatency(ctx)
	clusterAvailPtr, errA := r.Metrics.GetClusterAvailability(ctx)

	if errL != nil || errA != nil {
		logger.Error(fmt.Errorf("metrics fetch error: latencyErr=%v, availErr=%v", errL, errA), "Failed to fetch cluster metrics")
		_ = retry.RetryOnConflict(retry.DefaultBackoff, func() error {
			latest := &enacteuv1alpha1.RuntimePolicy{}
			if err := r.Get(ctx, req.NamespacedName, latest); err != nil {
				return err
			}
			latest.Status.ChosenNode = ""
			latest.Status.Reason = "no available metrics"
			latest.Status.ObservedGeneration = latest.Generation
			setAvailableCondition(latest, false)
			return r.Status().Update(ctx, latest)
		})
		return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
	}

	clusterAvail := 1.0
	if clusterAvailPtr != nil {
		clusterAvail = *clusterAvailPtr
	}

	// 1) One-time selection check (Efficiency/Design)
	// If a node is already chosen, we stick with it as long as it satisfies the policy.
	if rp.Status.ChosenNode != "" && rp.Generation == rp.Status.ObservedGeneration {
		m, err := r.Metrics.GetNodeMetrics(ctx, rp.Status.ChosenNode)
		if err != nil {
			// If we can't get metrics for the chosen node, stop immediately
			_ = retry.RetryOnConflict(retry.DefaultBackoff, func() error {
				latest := &enacteuv1alpha1.RuntimePolicy{}
				if err := r.Get(ctx, req.NamespacedName, latest); err != nil {
					return err
				}
				latest.Status.ChosenNode = ""
				latest.Status.Reason = "no available metrics"
				latest.Status.ObservedGeneration = latest.Generation
				setAvailableCondition(latest, false)
				return r.Status().Update(ctx, latest)
			})
			return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
		}
		var node corev1.Node
		if err := r.Get(ctx, types.NamespacedName{Name: rp.Status.ChosenNode}, &node); err == nil {
			m.Ready = isNodeReady(node)
			if ok, _ := rp.PassesHard(m, clusterAvail, clusterAvgMs); ok {
				return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
			}
		}
	}

	// 2) list nodes for candidates
	var nl corev1.NodeList
	if err := r.List(ctx, &nl); err != nil {
		return ctrl.Result{}, err
	}

	// 3) filter and score candidates
	var filtered []enacteuv1alpha1.NodeMetricsSnapshot
	var winners []enacteuv1alpha1.NodeMetricsSnapshot
	var bestScore float64 = math.MaxFloat64
	var reason string
	
	for i := range nl.Items {
		n := &nl.Items[i]
		if !matchesSelector(n, rp.Spec.NodeSelector) {
			continue
		}
		
		m, err := r.Metrics.GetNodeMetrics(ctx, n.Name)
		if err != nil {
			reason = "no available metrics"
			filtered = nil
			break
		}
		m.Ready = isNodeReady(*n)
		m.Region = regionOfLabels(n.Labels)
		m.Zone = zoneOfLabels(n.Labels)
		m.GreenRatio = greenRatioOfLabels(n.Labels) // Important: Set this before PassesHard
		
		if ok, res := rp.PassesHard(m, clusterAvail, clusterAvgMs); ok {
			score := rp.CalculateScore(m, clusterAvgMs)
			snapshot := enacteuv1alpha1.NodeMetricsSnapshot{
				Name:         n.Name,
				Ready:        m.Ready,
				Region:       m.Region,
				Zone:         m.Zone,
				Availability: &m.Availability,
				GreenRatio:   &m.GreenRatio,
				Score:        &score,
			}
			filtered = append(filtered, snapshot)

			// Update winners based on score and Green Ratio tie-breaker
			if len(winners) == 0 || score < bestScore {
				bestScore = score
				winners = []enacteuv1alpha1.NodeMetricsSnapshot{snapshot}
			} else if score == bestScore {
				// Tie-breaker: Better Green Ratio (higher is better)
				currentBestRatio := 0.0
				if winners[0].GreenRatio != nil {
					currentBestRatio = *winners[0].GreenRatio
				}
				
				if *snapshot.GreenRatio > currentBestRatio {
					winners = []enacteuv1alpha1.NodeMetricsSnapshot{snapshot}
				} else if *snapshot.GreenRatio == currentBestRatio {
					winners = append(winners, snapshot)
				}
			}
		} else if reason == "" {
			reason = res
		}
	}

	if len(filtered) == 0 && reason == "" {
		reason = "no nodes found matching selector"
	}

	// 4) selection (Vector distance ranking with random tie-breaker)
	chosen := ""
	if len(winners) > 0 {
		// Stable random selection from ties
		// (Seeding not added to stay compliant with 'removed deprecated seed' preference, 
		// but will pick one from winners list)
		winnerIdx := 0
		if len(winners) > 1 {
			winnerIdx = rand.Intn(len(winners))
		}
		chosen = winners[winnerIdx].Name
		reason = fmt.Sprintf("selected based on vector distance score (%.4f)", *winners[winnerIdx].Score)
	}

	// Populate RejectedNodes
	var rejected []enacteuv1alpha1.RejectedNode
	for _, cand := range filtered {
		if cand.Name != chosen {
			rejected = append(rejected, enacteuv1alpha1.RejectedNode{
				Name:   cand.Name,
				Reason: fmt.Sprintf("lost in ranking (score %.4f)", *cand.Score),
			})
		}
	}

	// 5) update status
	err := retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		latest := &enacteuv1alpha1.RuntimePolicy{}
		if err := r.Get(ctx, req.NamespacedName, latest); err != nil {
			return err
		}

		latest.Status.Candidates = filtered
		latest.Status.Cluster = enacteuv1alpha1.ClusterMetricsSnapshot{
			Availability: clusterAvail,
			AvgLatencyMs: clusterAvgMs,
		}
		latest.Status.ChosenNode = chosen
		latest.Status.RejectedNodes = rejected
		latest.Status.Reason = reason
		latest.Status.ObservedGeneration = latest.Generation
		setAvailableCondition(latest, chosen != "")

		return r.Status().Update(ctx, latest)
	})

	if err != nil {
		if errors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		logger.Error(err, "status update failed after retries")
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
}

func matchesSelector(n *corev1.Node, sel map[string]string) bool {
	if len(sel) == 0 {
		return true
	}
	for k, v := range sel {
		if n.Labels[k] != v {
			return false
		}
	}
	return true
}

func regionOfLabels(labels map[string]string) string {
	if v := strings.TrimSpace(labels[LabelRegion]); v != "" {
		return v
	}
	if v := strings.TrimSpace(labels["topology.kubernetes.io/region"]); v != "" {
		return v
	}
	for k, v := range labels {
		if strings.HasSuffix(k, "/region") {
			if tv := strings.TrimSpace(v); tv != "" {
				return tv
			}
		}
	}
	if v := strings.TrimSpace(labels["region"]); v != "" {
		return v
	}
	return ""
}

func zoneOfLabels(labels map[string]string) string {
	if v := strings.TrimSpace(labels[LabelZone]); v != "" {
		return v
	}
	if v := strings.TrimSpace(labels["topology.kubernetes.io/zone"]); v != "" {
		return v
	}
	for k, v := range labels {
		if strings.HasSuffix(k, "/zone") {
			if tv := strings.TrimSpace(v); tv != "" {
				return tv
			}
		}
	}
	if v := strings.TrimSpace(labels["zone"]); v != "" {
		return v
	}
	return ""
}

func greenRatioOfLabels(labels map[string]string) float64 {
	if v := strings.TrimSpace(labels[LabelGreenRatio]); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	for k, v := range labels {
		if strings.HasSuffix(k, "/green-ratio") {
			if tv := strings.TrimSpace(v); tv != "" {
				if f, err := strconv.ParseFloat(tv, 64); err == nil {
					return f
				}
			}
		}
	}
	if v := strings.TrimSpace(labels["green-ratio"]); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return 0
}

func setAvailableCondition(rp *enacteuv1alpha1.RuntimePolicy, ok bool) {
	cond := metav1.Condition{
		Type:               "Available",
		Status:             metav1.ConditionFalse,
		Reason:             "Pending",
		LastTransitionTime: metav1.Now(),
	}
	if ok {
		cond.Status = metav1.ConditionTrue
		cond.Reason = "DecisionReady"
	}
	meta.SetStatusCondition(&rp.Status.Conditions, cond)
}

func (r *RuntimePolicyReconciler) SetupWithManager(mgr ctrl.Manager) error {
	apiMp := NewApiMetricsFromEnv()

	if apiMp != nil {
		r.Metrics = apiMp
	} else {
		log := ctrl.Log.WithName("setup")
		log.Info("METRICS_API_URL not set, dynamic metrics will be disabled (NoopMetrics)")
		r.Metrics = NoopMetrics{}
	}

	return ctrl.NewControllerManagedBy(mgr).
		For(&enacteuv1alpha1.RuntimePolicy{}).
		Watches(&corev1.Node{}, handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
			var list enacteuv1alpha1.RuntimePolicyList
			if err := mgr.GetClient().List(ctx, &list); err != nil {
				return nil
			}
			var reqs []reconcile.Request
			for _, rp := range list.Items {
				reqs = append(reqs, reconcile.Request{NamespacedName: types.NamespacedName{
					Name:      rp.Name,
					Namespace: rp.Namespace,
				}})
			}
			return reqs
		})).
		Complete(r)
}
