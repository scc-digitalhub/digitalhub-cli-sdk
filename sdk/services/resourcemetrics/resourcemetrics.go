// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package resourcemetrics maps Core's ResourceMetricsService: the resources (cpu, memory, …)
// used by an entity, read under its base path at {base}/{id}/resource_metrics, or by the whole
// instance at /resource_metrics.
package resourcemetrics

import (
	"context"
	"net/http"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
)

// ResourceMetrics are the resource metrics of an entity (Core: metrics.ResourceMetrics).
type ResourceMetrics struct {
	ID       string         `json:"id,omitempty"`
	Run      string         `json:"run,omitempty"`
	Project  string         `json:"project,omitempty"`
	User     string         `json:"user,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
	Metrics  []Metrics      `json:"metrics,omitempty"`
}

// Metrics is one measured resource, with its samples and summary.
type Metrics struct {
	Name    string    `json:"name"`
	Unit    string    `json:"unit,omitempty"`
	Metrics []Metric  `json:"metrics,omitempty"`
	Summary []Summary `json:"summary,omitempty"`
	Quota   *float64  `json:"quota,omitempty"`
}

// Metric is one sample: a timestamp in milliseconds and its value.
type Metric struct {
	Timestamp int64   `json:"timestamp"`
	Value     float64 `json:"value"`
}

// Summary is an aggregate of the samples, e.g. avg or max.
type Summary struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

// Service reads resource metrics under a base path.
type Service struct {
	c    *core.Client
	base string
}

// New returns a Service on base: e.g. core.ContextPath(project, "runs") for runs,
// core.Path("projects") for projects, "" for the whole instance.
func New(c *core.Client, base string) *Service {
	return &Service{c: c, base: base}
}

// Get returns the metrics of the entity with id: GET {base}/{id}/resource_metrics. With an empty
// id it returns the metrics of the base itself: GET {base}/resource_metrics.
func (s *Service) Get(ctx context.Context, id string) (ResourceMetrics, error) {
	path := core.JoinPath(s.base, "resource_metrics")
	if id != "" {
		path = core.JoinPath(s.base, id, "resource_metrics")
	}
	var out ResourceMetrics
	err := s.c.Do(ctx, http.MethodGet, path, nil, nil, &out)
	return out, err
}
