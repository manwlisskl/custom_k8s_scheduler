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
	"sort"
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
	Scheme              *runtime.Scheme
	Metrics             MetricsProvider
	clusterLatencyCache struct {
		last time.Time
		val  *int64
	}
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

func (r *RuntimePolicyReconciler) getClusterAvgLatencyMs(ctx context.Context) *int64 {
	const ttl = 30 * time.Second
	now := time.Now()
	if r.clusterLatencyCache.val != nil && now.Sub(r.clusterLatencyCache.last) < ttl {
		return r.clusterLatencyCache.val
	}
	if r.Metrics == nil {
		return nil
	}
	v, err := r.Metrics.ClusterAvgLatencyMs(ctx)
	if err != nil {
		// keep last value if present to avoid flapping on transient errors
		return r.clusterLatencyCache.val
	}
	r.clusterLatencyCache.val = v
	r.clusterLatencyCache.last = now
	return v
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

	// 0) cluster average latency (ms), cached for 30s
	clusterAvgMs := r.getClusterAvgLatencyMs(ctx)

	// 1) list nodes
	var nl corev1.NodeList
	if err := r.List(ctx, &nl); err != nil {
		return ctrl.Result{}, err
	}

	// 2) cluster availability (ratio 0..1)
	clusterAvail := computeClusterAvailability(&nl) // fallback from Ready
	if tap, ok := r.Metrics.(TimeAvailabilityProvider); ok {
		if v, err := tap.ClusterAvailability(ctx); err == nil && v != nil {
			clusterAvail = *v
		}
	}

	// 3) candidates (pre-filter by NodeSelector if set)
	cands := make([]enacteuv1alpha1.NodeMetricsSnapshot, 0, len(nl.Items))
	for i := range nl.Items {
		n := &nl.Items[i]
		if !matchesSelector(n, rp.Spec.NodeSelector) {
			continue
		}
		ns := r.nodeSnapshot(ctx, n)
		cands = append(cands, ns)
	}

	// 4) filter by hard constraints (ratio-based)
	filtered, reason := applyHard(rp.Spec, cands, clusterAvail, clusterAvgMs)
	rp.Status.Reason = reason

	// 5) choose sticky or new
	chosen := r.selectNode(rp.Spec, filtered, rp.Status.ChosenNode)

	// 6) cap candidates in status
	const maxCandidates = 50
	if len(filtered) > maxCandidates {
		filtered = filtered[:maxCandidates]
	}

	// 7) update status (cluster availability serialized as string)
	err := retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		latest := &enacteuv1alpha1.RuntimePolicy{}
		if err := r.Get(ctx, req.NamespacedName, latest); err != nil {
			return err
		}

		latest.Status.Candidates = filtered
		latest.Status.Cluster = enacteuv1alpha1.ClusterMetricsSnapshot{
			Availability: formatRatioStr(clusterAvail),
			AvgLatencyMs: clusterAvgMs,
		}
		latest.Status.ChosenNode = chosen
		latest.Status.Reason = reason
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

func (r *RuntimePolicyReconciler) nodeSnapshot(ctx context.Context, n *corev1.Node) enacteuv1alpha1.NodeMetricsSnapshot {
	ns := enacteuv1alpha1.NodeMetricsSnapshot{
		Name:  n.Name,
		Ready: isNodeReady(*n),
	}

	if v := strings.TrimSpace(n.Labels[LabelRegion]); v != "" {
		ns.Region = v
	}
	if v := strings.TrimSpace(n.Labels[LabelZone]); v != "" {
		ns.Zone = v
	}
	if gr := strings.TrimSpace(n.Labels[LabelGreenRatio]); gr != "" {
		if f, err := strconv.ParseFloat(gr, 64); err == nil && f >= 0 && f <= 1 {
			ns.GreenRatio = formatRatioPtr(&f) // store as *string "0.xxx"
		}
	}

	// Availability: provider if available, else Ready fallback
	if r.Metrics != nil {
		if tap, ok := r.Metrics.(TimeAvailabilityProvider); ok {
			if p, _ := tap.NodeAvailability(ctx, n.Name); p != nil {
				ns.Availability = formatRatioPtr(p)
			}
		}
	}
	if ns.Availability == nil {
		v := 1.0
		if !ns.Ready {
			v = 0.0
		}
		ns.Availability = formatRatioPtr(&v)
	}

	return ns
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
	clusterAvail float64, // ratio 0..1
	clusterAvgLatencyMs *int64, // ms (nil if unknown)
) ([]enacteuv1alpha1.NodeMetricsSnapshot, string) {
	out := make([]enacteuv1alpha1.NodeMetricsSnapshot, 0, len(in))

	// Cluster availability gate (ratio 0..1)
	if spec.Availability != nil && spec.Availability.ClusterAvailability != nil {
		if min := parseRatio(spec.Availability.ClusterAvailability); min != nil && clusterAvail < *min {
			return out, fmt.Sprintf("cluster availability %.2f below min %.2f", clusterAvail, *min)
		}
	}

	// Cluster average latency HARD gate (ms)
	if spec.ClusterLatency != nil &&
		spec.ClusterLatency.Mode == enacteuv1alpha1.Hard &&
		spec.ClusterLatency.MaxAvgMs != nil {
		if clusterAvgLatencyMs == nil || *clusterAvgLatencyMs > *spec.ClusterLatency.MaxAvgMs {
			cur := int64(-1)
			if clusterAvgLatencyMs != nil {
				cur = *clusterAvgLatencyMs
			}
			return out, fmt.Sprintf("cluster avg latency %dms exceeds max %dms", cur, *spec.ClusterLatency.MaxAvgMs)
		}
	}

	// Per-node hard gates
	for _, c := range in {
		// Node Ready gate
		if spec.Availability != nil && spec.Availability.RequireReady != nil &&
			*spec.Availability.RequireReady && !c.Ready {
			continue
		}
		// Per-node availability (ratio 0..1) over lookback window
		if spec.Availability != nil && spec.Availability.NodeAvailability != nil {
			if min := parseRatio(spec.Availability.NodeAvailability); min != nil {
				if c.Availability == nil || parseRatio(c.Availability) == nil || *parseRatio(c.Availability) < *min {
					continue
				}
			}
		}
		// Green energy hard gate (ratio 0..1) — label only
		if spec.GreenEnergy != nil && spec.GreenEnergy.Mode == enacteuv1alpha1.Hard && spec.GreenEnergy.MinRatio != nil {
			min := parseRatio(spec.GreenEnergy.MinRatio)
			cur := parseRatio(c.GreenRatio)
			if min != nil {
				if cur == nil || *cur < *min {
					continue
				}
			}
		}
		// Location hard gate — uses Region/Zone from labels only
		if spec.Location != nil && spec.Location.Mode == enacteuv1alpha1.Hard {
			if !locationMatches(c, spec.Location) {
				continue
			}
		}
		out = append(out, c)
	}

	if len(out) == 0 {
		if spec.GreenEnergy != nil &&
			spec.GreenEnergy.Mode == enacteuv1alpha1.Hard &&
			spec.GreenEnergy.MinRatio != nil {
			return out, fmt.Sprintf("no candidates: missing %s >= %s", LabelGreenRatio, *spec.GreenEnergy.MinRatio)
		}
		return out, "no candidates passed hard constraints"
	}
	return out, "filtered and sorted; selected first per tiebreaker"
}

// Ready-ratio fallback (0..1), rounded to 2 decimals for nicer status.
func computeClusterAvailability(nl *corev1.NodeList) float64 {
	total, ready := 0.0, 0.0
	for i := range nl.Items {
		if isNodeReady(nl.Items[i]) {
			ready++
		}
		total++
	}
	if total == 0 {
		return 0
	}
	r := ready / total
	return math.Round(r*100) / 100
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
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].Name < cs[j].Name })
	switch spec.Tiebreaker {
	case "highest-green":
		sort.SliceStable(cs, func(i, j int) bool {
			gi, gj := parseRatio(cs[i].GreenRatio), parseRatio(cs[j].GreenRatio)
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

func (r *RuntimePolicyReconciler) selectNode(
	spec enacteuv1alpha1.RuntimePolicySpec,
	candidates []enacteuv1alpha1.NodeMetricsSnapshot,
	current string,
) string {
	if len(candidates) == 0 {
		return ""
	}

	// 1) Stickiness: if the current chosen node is still valid, don't change it.
	// This ensures the external deployment app doesn't see flip-flopping.
	if current != "" {
		for _, c := range candidates {
			if c.Name == current {
				return current
			}
		}
	}

	// 2) Selection: If we are here, we need a fresh pick (initial or current node died/failed constraints)
	sortCandidates(spec, candidates)

	// 3) Random tie-break: group all nodes that are as good as candidates[0]
	best := []string{candidates[0].Name}
	for i := 1; i < len(candidates); i++ {
		if isAsGoodAs(spec, candidates[0], candidates[i]) {
			best = append(best, candidates[i].Name)
		} else {
			break
		}
	}

	rand.Seed(time.Now().UnixNano())
	return best[rand.Intn(len(best))]
}

func isAsGoodAs(spec enacteuv1alpha1.RuntimePolicySpec, a, b enacteuv1alpha1.NodeMetricsSnapshot) bool {
	switch spec.Tiebreaker {
	case "highest-green":
		ga, gb := parseRatio(a.GreenRatio), parseRatio(b.GreenRatio)
		if ga == nil && gb == nil {
			return true
		}
		if ga != nil && gb != nil && *ga == *gb {
			return true
		}
		return false
	default:
		// Without a tiebreaker, all candidates are considered equal
		return true
	}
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

// helpers: string<->float64 ratio
func parseRatio(s *string) *float64 {
	if s == nil {
		return nil
	}
	f, err := strconv.ParseFloat(*s, 64)
	if err != nil {
		return nil
	}
	return &f
}
func formatRatioPtr(f *float64) *string {
	if f == nil {
		return nil
	}
	v := fmt.Sprintf("%.3f", *f)
	return &v
}
func formatRatioStr(f float64) string {
	return fmt.Sprintf("%.3f", f)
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
