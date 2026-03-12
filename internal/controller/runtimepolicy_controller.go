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

	// 5) choose best node via vector-distance soft ranking
	chosen, rejected, selectionDetail := r.selectNode(rp.Spec, filtered, rp.Status.ChosenNode, clusterAvgMs)
	if chosen != "" {
		reason = fmt.Sprintf("Hard constraints passed; %s", selectionDetail)
	}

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
		latest.Status.RejectedNodes = rejected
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
	return out, "filtered; selected per tiebreaker"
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

// ---------------------------------------------------------------------------
// Soft-constraint vector-distance selection
// ---------------------------------------------------------------------------

// softVec is an ordered triple [latency (s), availability (0..1), green-energy (0..1)].
// Latency is converted from milliseconds to seconds so all three dimensions
// share the same order of magnitude and contribute equally to the distance.
type softVec [3]float64

// buildPolicyVector extracts the soft-constraint target values from the policy spec.
//
// Mapping rules:
//   - latency      : ClusterLatency.MaxAvgMs (Soft mode) → converted to seconds; 0 if absent
//   - availability : see inline comment; 0 if neither availability field is set
//   - green-energy : GreenEnergy.MinRatio (Soft mode) parsed as ratio; 0 if absent
//
// If a dimension has no soft constraint, both the policy and every node receive 0
// for that dimension, so the distance contribution is always 0 and the dimension
// has no effect on ranking.
func buildPolicyVector(spec enacteuv1alpha1.RuntimePolicySpec) softVec {
	var v softVec

	// [0] Latency (ms → s)
	if spec.ClusterLatency != nil &&
		spec.ClusterLatency.Mode == enacteuv1alpha1.Soft &&
		spec.ClusterLatency.MaxAvgMs != nil {
		v[0] = float64(*spec.ClusterLatency.MaxAvgMs) / 1000.0
	}

	// [1] Availability — combine NodeAvailability and ClusterAvailability.
	//
	// Both fields express an availability desire at different granularities:
	//   NodeAvailability    → per-node uptime ratio (0..1)
	//   ClusterAvailability → cluster-wide ready-node ratio (0..1)
	//
	// Combination rules:
	//   both set  → average of the two (equal weight to each level)
	//   one set   → use the available value directly
	//   neither   → 0.0 (dimension has no effect on ranking)
	if spec.Availability != nil {
		na := parseRatio(spec.Availability.NodeAvailability)
		ca := parseRatio(spec.Availability.ClusterAvailability)
		switch {
		case na != nil && ca != nil:
			v[1] = (*na + *ca) / 2.0
		case na != nil:
			v[1] = *na
		case ca != nil:
			v[1] = *ca
		}
	}

	// [2] Green energy
	if spec.GreenEnergy != nil &&
		spec.GreenEnergy.Mode == enacteuv1alpha1.Soft &&
		spec.GreenEnergy.MinRatio != nil {
		if f := parseRatio(spec.GreenEnergy.MinRatio); f != nil {
			v[2] = *f
		}
	}

	return v
}

// buildNodeVector extracts the corresponding metric values from a candidate node.
//
//   - [0] latency      : cluster-wide average (ms → s); 0 if unknown.
//     Same value for all nodes — does not affect relative ranking
//     but is included for a correct absolute distance figure.
//   - [1] availability : per-node uptime ratio (0..1); 0 if unknown.
//     This is what varies across nodes and drives the ranking for
//     the availability dimension.  The cluster-level availability
//     (ratio of ready nodes) is already enforced as a hard gate
//     in applyHard() before we ever reach this function, so only
//     the per-node metric is meaningful here.
//   - [2] green-energy : label-based ratio (0..1); 0 if unknown.
func buildNodeVector(ns enacteuv1alpha1.NodeMetricsSnapshot, clusterAvgMs *int64) softVec {
	var v softVec

	// [0] Latency (ms → s)
	if clusterAvgMs != nil {
		v[0] = float64(*clusterAvgMs) / 1000.0
	}

	// [1] Per-node availability ratio
	if f := parseRatio(ns.Availability); f != nil {
		v[1] = *f
	}

	// [2] Green energy ratio
	if f := parseRatio(ns.GreenRatio); f != nil {
		v[2] = *f
	}

	return v
}

// vecDist computes the 3D Euclidean distance: sqrt((x2-x1)^2 + (y2-y1)^2 + (z2-z1)^2).
func vecDist(a, b softVec) float64 {
	return math.Sqrt(
		math.Pow(b[0]-a[0], 2) +
			math.Pow(b[1]-a[1], 2) +
			math.Pow(b[2]-a[2], 2),
	)
}

// nodeScore pairs a candidate snapshot with its computed distance to the policy vector.
type nodeScore struct {
	snapshot enacteuv1alpha1.NodeMetricsSnapshot
	distance float64
}

// selectNode picks the best node using vector-distance soft-constraint ranking:
//
//  1. Stickiness: if the current chosen node still passes hard constraints it is
//     returned unchanged (no re-ranking needed).
//
//  2. For every candidate compute the Euclidean distance between its metric
//     vector and the policy's soft-constraint vector.
//
//  3. The winner is the node with the lowest distance.
//
//  4. Ties on distance → prefer highest green ratio.
//
//  5. Ties on distance AND green ratio → random.
//
// All non-chosen candidates are returned as RejectedNodes with a brief reason.
func (r *RuntimePolicyReconciler) selectNode(
	spec enacteuv1alpha1.RuntimePolicySpec,
	candidates []enacteuv1alpha1.NodeMetricsSnapshot,
	current string,
	clusterAvgMs *int64,
) (chosen string, rejected []enacteuv1alpha1.RejectedNode, detail string) {
	if len(candidates) == 0 {
		return "", nil, "no valid candidates"
	}

	// 1) Compute adjusted distances for ALL candidates.
	pv := buildPolicyVector(spec)
	scores := make([]nodeScore, len(candidates))
	for i := range candidates {
		nv := buildNodeVector(candidates[i], clusterAvgMs)

		var adjustedNodeVec softVec
		for dim := 0; dim < len(pv); dim++ {
			if dim == 1 || dim == 2 { // Availability and Green Energy
				if nv[dim] >= pv[dim] && pv[dim] > 0 {
					adjustedNodeVec[dim] = pv[dim]
				} else {
					adjustedNodeVec[dim] = nv[dim]
				}
			} else if dim == 0 { // Latency
				if nv[dim] <= pv[dim] && pv[dim] > 0 {
					adjustedNodeVec[dim] = pv[dim]
				} else {
					adjustedNodeVec[dim] = nv[dim]
				}
			}
		}

		dist := vecDist(pv, adjustedNodeVec)
		scoreStr := fmt.Sprintf("%.6f", dist)
		candidates[i].Score = &scoreStr
		scores[i] = nodeScore{snapshot: candidates[i], distance: dist}
	}

	const eps = 1e-9
	minDist := scores[0].distance
	for _, s := range scores[1:] {
		if s.distance < minDist {
			minDist = s.distance
		}
	}

	// 2) Find all winners (those with the minimum distance).
	var winners []nodeScore
	var currentScore *nodeScore
	for i := range scores {
		if math.Abs(scores[i].distance-minDist) <= eps {
			winners = append(winners, scores[i])
		}
		if scores[i].snapshot.Name == current {
			currentScore = &scores[i]
		}
	}

	// 3) Decision logic
	var selectionReason string
	if currentScore != nil && math.Abs(currentScore.distance-minDist) <= eps {
		// Rule: current node wins if it's among the best performers
		chosen = current
		selectionReason = "retained existing node (stickiness)"
	} else {
		// Rule: Tie-break among absolute winners
		bestGreen := greenRatioOf(winners[0].snapshot)
		for _, w := range winners[1:] {
			if g := greenRatioOf(w.snapshot); g > bestGreen {
				bestGreen = g
			}
		}

		var finalists []nodeScore
		for _, w := range winners {
			if math.Abs(greenRatioOf(w.snapshot)-bestGreen) <= eps {
				finalists = append(finalists, w)
			}
		}

		if currentScore != nil {
			selectionReason = "switched node: current node lost on distance"
		} else {
			selectionReason = "initial selection"
		}

		if len(finalists) > 1 {
			rand.Seed(time.Now().UnixNano()) //nolint:staticcheck
			winner := finalists[rand.Intn(len(finalists))]
			chosen = winner.snapshot.Name
			selectionReason += " (random draw tie-breaker)"
		} else {
			chosen = finalists[0].snapshot.Name
			if len(winners) > 1 {
				selectionReason += " (green ratio tie-breaker)"
			}
		}
	}

	// 4) Build RejectedNodes reasons with full transparency
	for _, s := range scores {
		if s.snapshot.Name == chosen {
			continue
		}

		var reason string
		switch {
		case math.Abs(s.distance-minDist) > eps:
			reason = fmt.Sprintf("distance %.6f > winner %.6f", s.distance, minDist)
		case chosen == current && s.snapshot.Name != current:
			reason = fmt.Sprintf("distance tied (%.6f) but winner %q was retained due to stickiness", s.distance, current)
		case math.Abs(greenRatioOf(s.snapshot)-greenRatioOf(nodeByName(candidates, chosen))) > eps:
			reason = fmt.Sprintf("distance tied (%.6f) but green ratio %.3f < winner %.3f", s.distance, greenRatioOf(s.snapshot), greenRatioOf(nodeByName(candidates, chosen)))
		default:
			reason = "distance and green ratio tied; lost random draw"
		}

		rejected = append(rejected, enacteuv1alpha1.RejectedNode{
			Name:   s.snapshot.Name,
			Reason: reason,
		})
	}

	return chosen, rejected, selectionReason
}

// helper to find a snapshot in a slice
func nodeByName(nodes []enacteuv1alpha1.NodeMetricsSnapshot, name string) enacteuv1alpha1.NodeMetricsSnapshot {
	for _, n := range nodes {
		if n.Name == name {
			return n
		}
	}
	return enacteuv1alpha1.NodeMetricsSnapshot{}
}

// greenRatioOf safely parses the GreenRatio label value; returns 0 if absent or invalid.
func greenRatioOf(ns enacteuv1alpha1.NodeMetricsSnapshot) float64 {
	if f := parseRatio(ns.GreenRatio); f != nil {
		return *f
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
