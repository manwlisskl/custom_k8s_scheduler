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
