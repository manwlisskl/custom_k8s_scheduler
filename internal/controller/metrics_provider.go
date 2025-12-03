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
