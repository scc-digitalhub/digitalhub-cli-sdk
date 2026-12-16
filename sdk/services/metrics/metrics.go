// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package metrics maps Core's entity metrics API (BaseEntityMetricsController), for reading: the
// metrics logged for an entity (e.g. a run's accuracy or loss) are read under its base path, at
// {base}/{id}/metrics. Resource usage (CPU, memory) is in services/resourcemetrics.
package metrics

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
)

// Point is one value of a metric with its time and step, when known (Core: MetricPoint).
type Point struct {
	// Time is in epoch milliseconds.
	Time  *int64  `json:"_time,omitempty"`
	Step  *int64  `json:"step,omitempty"`
	Value float64 `json:"value"`
}

// Value is the value of a metric (Core: NumberOrNumberArray): a number, a list of numbers, a point
// or a list of points. Exactly one field is set, and it is encoded back as Core sent it.
type Value struct {
	Number  *float64
	Numbers []float64
	Point   *Point
	Points  []Point
}

// MarshalJSON encodes the field that is set.
func (v Value) MarshalJSON() ([]byte, error) {
	switch {
	case v.Number != nil:
		return json.Marshal(*v.Number)
	case v.Point != nil:
		return json.Marshal(v.Point)
	case v.Points != nil:
		return json.Marshal(v.Points)
	case v.Numbers != nil:
		return json.Marshal(v.Numbers)
	}
	return []byte("null"), nil
}

// UnmarshalJSON decodes a number, an object or an array of either. An empty array gives Numbers.
func (v *Value) UnmarshalJSON(data []byte) error {
	*v = Value{}
	data = bytes.TrimSpace(data)
	switch {
	case len(data) == 0 || bytes.Equal(data, []byte("null")):
		return nil
	case data[0] == '{':
		v.Point = new(Point)
		return json.Unmarshal(data, v.Point)
	case data[0] == '[':
		var raw []json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			return err
		}
		if len(raw) > 0 && bytes.HasPrefix(bytes.TrimSpace(raw[0]), []byte("{")) {
			return json.Unmarshal(data, &v.Points)
		}
		v.Numbers = []float64{}
		return json.Unmarshal(data, &v.Numbers)
	}
	v.Number = new(float64)
	return json.Unmarshal(data, v.Number)
}

// Query filters the metrics read; zero fields are not sent.
type Query struct {
	// Names keeps only these metrics; a trailing * matches by prefix.
	Names []string
	// From and To bound the points' time, inclusive.
	From, To time.Time
	// StepFrom and StepTo bound the points' step, inclusive.
	StepFrom, StepTo *int64
	// Limit is the maximum number of points per metric.
	Limit int
}

func (q *Query) values() url.Values {
	v := url.Values{}
	if q == nil {
		return v
	}
	for _, n := range q.Names {
		v.Add("name", n)
	}
	if !q.From.IsZero() {
		v.Set("from", strconv.FormatInt(q.From.UnixMilli(), 10))
	}
	if !q.To.IsZero() {
		v.Set("to", strconv.FormatInt(q.To.UnixMilli(), 10))
	}
	if q.StepFrom != nil {
		v.Set("stepFrom", strconv.FormatInt(*q.StepFrom, 10))
	}
	if q.StepTo != nil {
		v.Set("stepTo", strconv.FormatInt(*q.StepTo, 10))
	}
	if q.Limit > 0 {
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	return v
}

// Service reads the metrics of the entities under a base path.
type Service struct {
	c    *core.Client
	base string
}

// New returns a Service on base, e.g. core.ContextPath(project, "runs").
func New(c *core.Client, base string) *Service {
	return &Service{c: c, base: base}
}

// Get returns the metrics of the entity with id by name, filtered by q (nil for all):
// GET {base}/{id}/metrics.
func (s *Service) Get(ctx context.Context, id string, q *Query) (map[string]Value, error) {
	var out map[string]Value
	err := s.c.Do(ctx, http.MethodGet, core.JoinPath(s.base, id, "metrics"), q.values(), nil, &out)
	return out, err
}
