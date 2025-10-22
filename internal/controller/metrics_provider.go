package controller

import "context"

// MetricsProvider abstracts how we fetch dynamic metrics.
type MetricsProvider interface {
	NodeLatencyMs(ctx context.Context, nodeName, anchor string) (*int64, error) // ms
	NodeGreenPercent(ctx context.Context, nodeName string) (*int64, error)      // 0..100
}

// NoopMetrics returns no dynamic metrics.
type NoopMetrics struct{}

func (NoopMetrics) NodeLatencyMs(context.Context, string, string) (*int64, error) { return nil, nil }
func (NoopMetrics) NodeGreenPercent(context.Context, string) (*int64, error)      { return nil, nil }

// TimeAvailabilityProvider adds time-window availability as ratio (0..1).
type TimeAvailabilityProvider interface {
	ClusterAvailability(ctx context.Context) (*float64, error)
	NodeAvailability(ctx context.Context, nodeName string) (*float64, error)
}
