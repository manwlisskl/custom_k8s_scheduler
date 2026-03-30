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
	enacteuv1alpha1 "gitlab.ithaca.ece.uowm.gr/enact/application-policy-model-validator/api/v1alpha1"
)

// MetricsProvider abstracts how we fetch dynamic metrics.
type MetricsProvider interface {
	GetNodeMetrics(ctx context.Context, nodeName string) (*enacteuv1alpha1.NodeMetrics, error)
	GetClusterLatency(ctx context.Context) (*int64, error)
	GetClusterAvailability(ctx context.Context) (*float64, error)
}

// NoopMetrics is used when dynamic metrics are disabled.
type NoopMetrics struct{}

func (NoopMetrics) GetNodeMetrics(ctx context.Context, nodeName string) (*enacteuv1alpha1.NodeMetrics, error) {
	return nil, fmt.Errorf("no available metrics (NoopMetrics)")
}
func (NoopMetrics) GetClusterLatency(context.Context) (*int64, error) {
	return nil, fmt.Errorf("no available metrics (NoopMetrics)")
}
func (NoopMetrics) GetClusterAvailability(context.Context) (*float64, error) {
	return nil, fmt.Errorf("no available metrics (NoopMetrics)")
}
