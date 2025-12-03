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

	AvailabilityWindow string

	// NOTE: these must yield ratios 0..1
	NodeAvailQueryTmpl    string // default: avg_over_time(up{job="kubelet", node="%s"}[7d])
	ClusterAvailQueryTmpl string // default: avg(avg_over_time(up{job="kubelet"}[7d]))

	ClusterLatencyQueryTmpl string // e.g. `avg(avg_over_time(cilium_node_connectivity_latency_seconds[%s]))`
	ClusterLatencyWindow    string // default: "30s"
}

func NewPromMetricsFromEnv() *PromMetrics {
	base := os.Getenv("PROM_URL")
	if base == "" {
		return nil
	}
	return &PromMetrics{
		Client:  &http.Client{Timeout: 5 * time.Second},
		BaseURL: base,

		AvailabilityWindow: getenvDefault("PROM_AVAIL_WINDOW", "7d"),

		// IMPORTANT: make availability queries return 0..1 ratios, not percents.
		NodeAvailQueryTmpl:    getenvDefault("PROM_NODE_AVAIL_QUERY", `avg_over_time(up{job="kubelet", node="%s"}[7d])`),
		ClusterAvailQueryTmpl: getenvDefault("PROM_CLUSTER_AVAIL_QUERY", `avg(avg_over_time(up{job="kubelet"}[7d]))`),

		ClusterLatencyQueryTmpl: getenvDefault("PROM_CLUSTER_LATENCY_QUERY",
			`avg(avg_over_time(cilium_node_connectivity_latency_seconds[%s]))`),
		ClusterLatencyWindow: getenvDefault("PROM_CLUSTER_LATENCY_WINDOW", "30s"),
	}
}

// ClusterAvailability returns a ratio (0..1).
func (p *PromMetrics) ClusterAvailability(ctx context.Context) (*float64, error) {
	if p == nil || p.BaseURL == "" {
		return nil, nil
	}

	var q string
	if s := strings.TrimSpace(p.ClusterAvailQueryTmpl); s != "" {
		q = s // expected to yield 0..1
	} else {
		// Fallback to time-windowed Ready-based availability (ratio 0..1)
		win := strings.TrimSpace(p.AvailabilityWindow)
		if win == "" {
			win = "7d"
		}
		q = fmt.Sprintf(
			`avg( avg_over_time( (kube_node_status_condition{condition="Ready",status="true"} == 1)[%s] ) )`,
			win,
		)
	}

	f, err := p.queryScalar(ctx, q)
	if err != nil {
		return nil, err
	}
	// clamp to [0,1]
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return &f, nil
}

func getenvDefault(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// NodeAvailability returns ratio (0..1)
func (p *PromMetrics) NodeAvailability(ctx context.Context, nodeName string) (*float64, error) {
	if p == nil || p.BaseURL == "" || strings.TrimSpace(p.NodeAvailQueryTmpl) == "" {
		return nil, nil
	}
	q := fmt.Sprintf(p.NodeAvailQueryTmpl, nodeName) // expected 0..1
	f, err := p.queryScalar(ctx, q)
	if err != nil {
		return nil, err
	}
	// clamp [0,1]
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return &f, nil
}

func (p *PromMetrics) ClusterAvgLatencyMs(ctx context.Context) (*int64, error) {
	if p == nil || p.BaseURL == "" {
		return nil, nil
	}
	win := strings.TrimSpace(p.ClusterLatencyWindow)
	if win == "" {
		win = "30s"
	}
	tmpl := strings.TrimSpace(p.ClusterLatencyQueryTmpl)
	if tmpl == "" {
		tmpl = `avg(avg_over_time(cilium_node_connectivity_latency_seconds[%s]))`
	}
	// Prom returns seconds → convert to ms in-query
	q := fmt.Sprintf(`1000 * (%s)`, fmt.Sprintf(tmpl, win))
	f, err := p.queryScalar(ctx, q)
	if err != nil {
		return nil, err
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
