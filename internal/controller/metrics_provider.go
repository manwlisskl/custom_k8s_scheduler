// controllers/metrics_provider.go
package controller

import (
	"context"
)

// MetricsProvider abstracts how we fetch dynamic metrics.
type MetricsProvider interface {
	// Average latency in ms from an anchor to the node (may be nil if unknown).
	NodeLatencyMs(ctx context.Context, nodeName, anchor string) (*int64, error)
	// Green energy percentage [0..100] (may be nil if unknown).
	NodeGreenPercent(ctx context.Context, nodeName string) (*int64, error)
}

// NoopMetrics is a safe default that returns no dynamic metrics.
type NoopMetrics struct{}

func (NoopMetrics) NodeLatencyMs(context.Context, string, string) (*int64, error) { return nil, nil }
func (NoopMetrics) NodeGreenPercent(context.Context, string) (*int64, error)      { return nil, nil }
