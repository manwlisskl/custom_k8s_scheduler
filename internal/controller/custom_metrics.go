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
	"time"
)

// ApiMetrics implements MetricsProvider and TimeAvailabilityProvider
type ApiMetrics struct {
	Client      *http.Client
	BaseURL     string
	ClusterName string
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

// ClusterAvgLatencyMs fetches from /latency/{cluster_name}
func (a *ApiMetrics) ClusterAvgLatencyMs(ctx context.Context) (*int64, error) {
	url := fmt.Sprintf("%s/latency/%s", a.BaseURL, a.ClusterName)

	var data struct {
		// Matching Python: {"cluster": "...", "avg_latency_seconds": 0.05}
		AvgLatencySeconds *float64 `json:"avg_latency_seconds"`
	}

	if err := a.getJson(ctx, url, &data); err != nil {
		return nil, err
	}
	if data.AvgLatencySeconds == nil {
		return nil, nil
	}

	// Convert seconds to milliseconds for the controller
	ms := int64(*data.AvgLatencySeconds * 1000)
	return &ms, nil
}

// ClusterAvailability fetches from /availability/cluster/{cluster_name}
func (a *ApiMetrics) ClusterAvailability(ctx context.Context) (*float64, error) {
	url := fmt.Sprintf("%s/availability/cluster/%s", a.BaseURL, a.ClusterName)

	var data struct {
		// Expected: {"availability": 0.99}
		Availability *float64 `json:"availability"`
	}

	if err := a.getJson(ctx, url, &data); err != nil {
		return nil, err
	}
	return data.Availability, nil
}

// NodeAvailability fetches from /availability/node/{node_name}
func (a *ApiMetrics) NodeAvailability(ctx context.Context, nodeName string) (*float64, error) {
	url := fmt.Sprintf("%s/availability/node/%s", a.BaseURL, nodeName)

	var data struct {
		// Expected: {"availability": 0.95}
		Availability *float64 `json:"availability"`
	}

	if err := a.getJson(ctx, url, &data); err != nil {
		return nil, err
	}
	return data.Availability, nil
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
