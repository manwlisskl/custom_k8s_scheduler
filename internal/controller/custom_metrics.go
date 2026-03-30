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
	"os"
	"sync"
	"time"

	enacteuv1alpha1 "gitlab.ithaca.ece.uowm.gr/enact/application-policy-model-validator/api/v1alpha1"
)

// ApiMetrics implements MetricsProvider
type ApiMetrics struct {
	Client      *http.Client
	BaseURL     string
	ClusterName string

	// Intelligence: Internal cache used to improve efficiency
	mu           sync.RWMutex
	latencyCache struct {
		val  *float64
		last time.Time
	}
}

func NewApiMetricsFromEnv() *ApiMetrics {
	url := os.Getenv("METRICS_API_URL")
	cName := os.Getenv("CLUSTER_NAME")
	if url == "" || cName == "" {
		return nil
	}
	return &ApiMetrics{
		Client:      &http.Client{Timeout: 10 * time.Second},
		BaseURL:     url,
		ClusterName: cName,
	}
}

// GetClusterLatency fetches from /latency/{cluster_name} with internal caching.
func (a *ApiMetrics) GetClusterLatency(ctx context.Context) (*int64, error) {
	const ttl = 30 * time.Second
	now := time.Now()

	a.mu.RLock()
	if a.latencyCache.val != nil && now.Sub(a.latencyCache.last) < ttl {
		val := int64(*a.latencyCache.val)
		a.mu.RUnlock()
		return &val, nil
	}
	a.mu.RUnlock()

	url := fmt.Sprintf("%s/latency/%s", a.BaseURL, a.ClusterName)

	var data struct {
		AvgLatencySeconds *float64 `json:"avg_latency_seconds"`
	}

	if err := a.getJson(ctx, url, &data); err != nil {
		return nil, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if data.AvgLatencySeconds != nil {
		ms := *data.AvgLatencySeconds * 1000.0
		a.latencyCache.val = &ms
		a.latencyCache.last = now
	}
	
	if a.latencyCache.val == nil {
		return nil, nil
	}
	val := int64(*a.latencyCache.val)
	return &val, nil
}

// GetClusterAvailability fetches from /availability/cluster/{cluster_name}
func (a *ApiMetrics) GetClusterAvailability(ctx context.Context) (*float64, error) {
	url := fmt.Sprintf("%s/availability/cluster/%s", a.BaseURL, a.ClusterName)

	var data struct {
		Availability *float64 `json:"availability"`
	}

	if err := a.getJson(ctx, url, &data); err != nil {
		return nil, err
	}
	return data.Availability, nil
}

// GetNodeMetrics fetches from /availability/node/{node_name} and returns high-level types.
func (a *ApiMetrics) GetNodeMetrics(ctx context.Context, nodeName string) (*enacteuv1alpha1.NodeMetrics, error) {
	url := fmt.Sprintf("%s/availability/node/%s", a.BaseURL, nodeName)

	var data struct {
		Availability *float64 `json:"availability"`
	}

	if err := a.getJson(ctx, url, &data); err != nil {
		return nil, err
	}
	if data.Availability == nil {
		return nil, fmt.Errorf("availability metric missing for node %s", nodeName)
	}

	return &enacteuv1alpha1.NodeMetrics{
		Name:         nodeName,
		Availability: *data.Availability,
		// Ready and GreenRatio to be populated by the controller via labels/K8s status
	}, nil
}

func (a *ApiMetrics) getJson(ctx context.Context, url string, target interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}

	resp, err := a.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("api returned status %d", resp.StatusCode)
	}

	return json.NewDecoder(resp.Body).Decode(target)
}
