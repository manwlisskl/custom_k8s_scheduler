// controllers/metrics_prometheus.go
package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// PromMetrics implements MetricsProvider using Prometheus HTTP API.
type PromMetrics struct {
	Client  *http.Client
	BaseURL string // e.g. http://prometheus.monitoring.svc:9090

	// Kept for backward-compat: if you really want to override the latency query manually.
	// When empty, we use the Cilium-based selector cascade below.
	LatencyQueryTmpl string // e.g. avg_over_time(hubble_flow_rtt_ms{dst_node="%s"}[2m])

	// Green energy query template (still string-templated by nodeName)
	GreenEnergyQueryTmpl string // e.g. avg_over_time(kepler:node_renewable_energy_ratio_percent{node="%s"}[5m])

	// Optional filters for cilium latency metric:
	// PROM_LATENCY_PROTOCOL = "icmp" or "http" (optional)
	// PROM_LATENCY_TYPE     = "node" or "endpoint" (optional)
	// PROM_LATENCY_WINDOW   = PromQL range like "2m" (optional; default 2m)
	LatencyProtocol string
	LatencyType     string
	LatencyWindow   string
}

func NewPromMetricsFromEnv() *PromMetrics {
	base := os.Getenv("PROM_URL")
	if base == "" {
		return nil
	}
	return &PromMetrics{
		Client:               &http.Client{Timeout: 5 * time.Second},
		BaseURL:              base,
		LatencyQueryTmpl:     getenvDefault("PROM_LATENCY_QUERY", ``), // leave empty to use cilium auto-builder
		GreenEnergyQueryTmpl: getenvDefault("PROM_GREEN_QUERY", `avg_over_time(kepler:node_renewable_energy_ratio_percent{node="%s"}[5m])`),

		LatencyProtocol: getenvDefault("PROM_LATENCY_PROTOCOL", ""),
		LatencyType:     getenvDefault("PROM_LATENCY_TYPE", ""),
		LatencyWindow:   getenvDefault("PROM_LATENCY_WINDOW", "2m"),
	}
}

func getenvDefault(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// NodeLatencyMs returns avg latency (ms) towards the given Kubernetes node.
// Priority:
//  1. If LatencyQueryTmpl is non-empty, use it as a legacy/manual template (fmt.Sprintf with nodeName).
//  2. Otherwise, build PromQL over cilium_node_connectivity_latency_seconds with a selector cascade:
//     {target_node_name="<node>", [source_node_name="<anchor>"], [protocol], [type]} and progressively relax.
func (p *PromMetrics) NodeLatencyMs(ctx context.Context, nodeName, anchor string) (*int64, error) {
	if p == nil || p.BaseURL == "" {
		return nil, nil
	}

	// Legacy/manual path if user supplied a full template.
	if strings.TrimSpace(p.LatencyQueryTmpl) != "" {
		q := fmt.Sprintf(p.LatencyQueryTmpl, nodeName)
		f, err := p.queryScalar(ctx, q)
		if err != nil {
			return nil, err
		}
		v := int64(f + 0.5)
		return &v, nil
	}

	window := p.LatencyWindow
	if window == "" {
		window = "2m"
	}

	// Build selectors (most specific → least)
	selMostSpecific := p.buildLabelSelector(nodeName, anchor, true, true, true)
	selNoType := p.buildLabelSelector(nodeName, anchor, true, false, true)
	selNoProtocol := p.buildLabelSelector(nodeName, anchor, false, true, true)
	selAnchorOnly := p.buildLabelSelector(nodeName, anchor, false, false, true)
	selNoAnchor := p.buildLabelSelector(nodeName, "", true, true, false)
	selNodeOnly := p.buildLabelSelector(nodeName, "", false, false, false)

	selectors := []string{
		selMostSpecific, selNoType, selNoProtocol, selAnchorOnly, selNoAnchor, selNodeOnly,
	}

	for _, sel := range selectors {
		// Average over window, convert seconds → ms
		q := fmt.Sprintf(`1000 * avg_over_time(cilium_node_connectivity_latency_seconds{%s}[%s])`, sel, window)
		f, err := p.queryScalar(ctx, q)
		if err == nil {
			v := int64(f + 0.5)
			return &v, nil
		}
	}

	// Nothing matched
	return nil, nil
}

// helper to build label selector for PromQL
func (p *PromMetrics) buildLabelSelector(nodeName, anchor string, useProtocol, useType, useAnchor bool) string {
	// Required selector: target_node_name="<k8s-node-name>"
	parts := []string{fmt.Sprintf(`target_node_name="%s"`, nodeName)}
	if useAnchor && strings.TrimSpace(anchor) != "" {
		// anchor = source node name you want to measure FROM (optional)
		parts = append(parts, fmt.Sprintf(`source_node_name="%s"`, anchor))
	}
	if useProtocol && strings.TrimSpace(p.LatencyProtocol) != "" {
		parts = append(parts, fmt.Sprintf(`protocol="%s"`, p.LatencyProtocol))
	}
	if useType && strings.TrimSpace(p.LatencyType) != "" {
		parts = append(parts, fmt.Sprintf(`type="%s"`, p.LatencyType))
	}
	return strings.Join(parts, ",")
}

func (p *PromMetrics) NodeGreenPercent(ctx context.Context, nodeName string) (*int64, error) {
	if p == nil || p.BaseURL == "" {
		return nil, nil
	}
	// If no template configured, treat as unsupported and return unknown.
	if strings.TrimSpace(p.GreenEnergyQueryTmpl) == "" {
		return nil, nil
	}

	q := fmt.Sprintf(p.GreenEnergyQueryTmpl, nodeName)
	f, err := p.queryScalar(ctx, q)
	if err != nil {
		// No data? Return unknown, no error.
		return nil, nil
	}
	v := int64(f + 0.5)
	return &v, nil
}

func (p *PromMetrics) queryScalar(ctx context.Context, query string) (float64, error) {
	u := fmt.Sprintf("%s/api/v1/query?query=%s", p.BaseURL, url.QueryEscape(query))
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	resp, err := p.Client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var out struct {
		Status string `json:"status"`
		Data   struct {
			ResultType string `json:"resultType"`
			Result     []struct {
				Value [2]interface{} `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return 0, err
	}
	if out.Status != "success" || len(out.Data.Result) == 0 {
		return 0, fmt.Errorf("no data")
	}
	s, _ := out.Data.Result[0].Value[1].(string)
	var f float64
	_, err = fmt.Sscan(s, &f)
	return f, err
}
