package controller

import "context"

// MetricsProvider abstracts how we fetch dynamic metrics.
type MetricsProvider interface {
	ClusterAvgLatencyMs(ctx context.Context) (*int64, error)
}

// NoopMetrics returns no dynamic metrics.
type NoopMetrics struct{}

func (NoopMetrics) ClusterAvgLatencyMs(context.Context) (*int64, error) { return nil, nil }

// TimeAvailabilityProvider adds time-window availability as ratio (0..1).
type TimeAvailabilityProvider interface {
	ClusterAvailability(ctx context.Context) (*float64, error)
	NodeAvailability(ctx context.Context, nodeName string) (*float64, error)
}
