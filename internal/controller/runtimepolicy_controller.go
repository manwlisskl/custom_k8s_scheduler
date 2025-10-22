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
	"sort"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	enacteuv1alpha1 "gitlab.ithaca.ece.uowm.gr/enact/application-policy-model-validator/api/v1alpha1"
)

// RuntimePolicyReconciler reconciles a RuntimePolicy object
type RuntimePolicyReconciler struct {
	client.Client
	Scheme  *runtime.Scheme
	Metrics MetricsProvider
}

// +kubebuilder:rbac:groups=enact.eu.enact.runtime.policies,resources=runtimepolicies,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=enact.eu.enact.runtime.policies,resources=runtimepolicies/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=enact.eu.enact.runtime.policies,resources=runtimepolicies/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=nodes,verbs=get;list;watch

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the RuntimePolicy object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.22.1/pkg/reconcile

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

	var rp enacteuv1alpha1.RuntimePolicy
	if err := r.Get(ctx, req.NamespacedName, &rp); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !rp.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}

	// 1) list nodes
	var nl corev1.NodeList
	if err := r.List(ctx, &nl); err != nil {
		return ctrl.Result{}, err
	}

	// 2) cluster availability (percent)
	clusterAvailPercent := computeClusterAvailabilityPercent(&nl)

	// 3) candidates (pre-filter by NodeSelector if set)
	cands := make([]enacteuv1alpha1.NodeMetricsSnapshot, 0, len(nl.Items))
	for i := range nl.Items {
		n := &nl.Items[i]
		if !matchesSelector(n, rp.Spec.NodeSelector) {
			continue
		}
		ns := r.nodeSnapshot(ctx, n, rp.Spec.LatencyAnchor)
		cands = append(cands, ns)
	}

	// 4) filter by hard constraints
	filtered := applyHard(rp.Spec, cands, clusterAvailPercent)

	// 5) apply soft prefs & tiebreaker
	sortCandidates(rp.Spec, filtered)
	chosen := ""
	if len(filtered) > 0 {
		chosen = filtered[0].Name
	}

	// 6) cap candidates to avoid huge statuses (optional)
	const maxCandidates = 50
	if len(filtered) > maxCandidates {
		filtered = filtered[:maxCandidates]
	}

	// 7) update status
	rp.Status.Candidates = filtered
	rp.Status.Cluster = enacteuv1alpha1.ClusterMetricsSnapshot{Availability: clusterAvailPercent}
	rp.Status.ChosenNode = chosen
	rp.Status.Reason = decisionReason(rp.Spec, clusterAvailPercent, filtered)
	setAvailableCondition(&rp, chosen != "")

	if err := r.Status().Update(ctx, &rp); err != nil {
		logger.Error(err, "status update failed")
		return ctrl.Result{}, err
	}

	// Requeue to refresh metrics periodically
	return ctrl.Result{RequeueAfter: 2 * time.Minute}, nil
}

func (r *RuntimePolicyReconciler) nodeSnapshot(ctx context.Context, n *corev1.Node, latencyAnchor string) enacteuv1alpha1.NodeMetricsSnapshot {
	ns := enacteuv1alpha1.NodeMetricsSnapshot{
		Name:   n.Name,
		Ready:  isNodeReady(*n),
		Region: n.Labels["topology.kubernetes.io/region"],
		Zone:   n.Labels["topology.kubernetes.io/zone"],
	}
	if r.Metrics != nil {
		if v, _ := r.Metrics.NodeLatencyMs(ctx, n.Name, latencyAnchor); v != nil {
			ns.AvgLatencyMs = v
		}
		if g, _ := r.Metrics.NodeGreenPercent(ctx, n.Name); g != nil {
			ns.GreenPercent = g
		}
	}
	return ns
}

func computeClusterAvailabilityPercent(nl *corev1.NodeList) int32 {
	total, ready := 0, 0
	for i := range nl.Items {
		if isNodeReady(nl.Items[i]) {
			ready++
		}
		total++
	}
	if total == 0 {
		return 0
	}
	// round to nearest percent
	pct := int32((ready*100 + total/2) / total)
	return pct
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

func applyHard(
	spec enacteuv1alpha1.RuntimePolicySpec,
	in []enacteuv1alpha1.NodeMetricsSnapshot,
	clusterAvailPercent int32,
) []enacteuv1alpha1.NodeMetricsSnapshot {
	out := make([]enacteuv1alpha1.NodeMetricsSnapshot, 0, len(in))

	// cluster availability hard gate
	if spec.Availability != nil &&
		spec.Availability.MinClusterAvailability != nil &&
		clusterAvailPercent < *spec.Availability.MinClusterAvailability {
		return out
	}

	for _, c := range in {
		// Node ready
		if spec.Availability != nil && spec.Availability.RequireReady != nil && *spec.Availability.RequireReady && !c.Ready {
			continue
		}
		// Latency hard
		if spec.Latency != nil && spec.Latency.Mode == enacteuv1alpha1.Hard && spec.Latency.MaxAvgMs != nil {
			if c.AvgLatencyMs == nil || *c.AvgLatencyMs > *spec.Latency.MaxAvgMs {
				continue
			}
		}
		// Green hard
		if spec.GreenEnergy != nil && spec.GreenEnergy.Mode == enacteuv1alpha1.Hard && spec.GreenEnergy.MinPercent != nil {
			if c.GreenPercent == nil || *c.GreenPercent < *spec.GreenEnergy.MinPercent {
				continue
			}
		}
		// Location hard
		if spec.Location != nil && spec.Location.Mode == enacteuv1alpha1.Hard {
			if !locationMatches(c, spec.Location) {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

func locationMatches(c enacteuv1alpha1.NodeMetricsSnapshot, lc *enacteuv1alpha1.LocationConstraint) bool {
	okRegion := len(lc.Regions) == 0
	for _, r := range lc.Regions {
		if c.Region == r {
			okRegion = true
			break
		}
	}
	okZone := len(lc.Zones) == 0
	for _, z := range lc.Zones {
		if c.Zone == z {
			okZone = true
			break
		}
	}
	return okRegion && okZone
}

func sortCandidates(spec enacteuv1alpha1.RuntimePolicySpec, cs []enacteuv1alpha1.NodeMetricsSnapshot) {
	// Stable default to keep determinism
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].Name < cs[j].Name })
	switch spec.Tiebreaker {
	case "lowest-latency":
		sort.SliceStable(cs, func(i, j int) bool {
			li, lj := cs[i].AvgLatencyMs, cs[j].AvgLatencyMs
			if li == nil && lj == nil {
				return cs[i].Name < cs[j].Name
			}
			if li == nil {
				return false
			}
			if lj == nil {
				return true
			}
			return *li < *lj
		})
	case "highest-green":
		sort.SliceStable(cs, func(i, j int) bool {
			gi, gj := cs[i].GreenPercent, cs[j].GreenPercent
			if gi == nil && gj == nil {
				return cs[i].Name < cs[j].Name
			}
			if gi == nil {
				return false
			}
			if gj == nil {
				return true
			}
			return *gi > *gj
		})
	}
}

func decisionReason(
	spec enacteuv1alpha1.RuntimePolicySpec,
	clusterAvailPercent int32,
	cs []enacteuv1alpha1.NodeMetricsSnapshot,
) string {
	if spec.Availability != nil && spec.Availability.MinClusterAvailability != nil &&
		clusterAvailPercent < *spec.Availability.MinClusterAvailability {
		return fmt.Sprintf("cluster availability %d%% below min %d%%",
			clusterAvailPercent, *spec.Availability.MinClusterAvailability)
	}
	if len(cs) == 0 {
		return "no candidates passed hard constraints"
	}
	return "filtered and sorted; selected first per tiebreaker"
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

// SetupWithManager sets up the controller with the Manager.
func (r *RuntimePolicyReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// Choose metrics provider: Prom if PROM_URL present, else Noop.
	mp := NewPromMetricsFromEnv()
	if mp != nil {
		r.Metrics = mp
	} else if r.Metrics == nil {
		r.Metrics = NoopMetrics{}
	}

	return ctrl.NewControllerManagedBy(mgr).
		For(&enacteuv1alpha1.RuntimePolicy{}).
		// also wake on Node changes (re-evaluate decisions)
		Watches(&corev1.Node{}, handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
			var list enacteuv1alpha1.RuntimePolicyList
			if err := r.List(ctx, &list); err != nil {
				return nil
			}
			reqs := make([]reconcile.Request, 0, len(list.Items))
			for i := range list.Items {
				reqs = append(reqs, reconcile.Request{
					NamespacedName: types.NamespacedName{
						Namespace: list.Items[i].Namespace,
						Name:      list.Items[i].Name,
					},
				})
			}
			return reqs
		})).
		Named("runtimepolicy").
		Complete(r)
}
