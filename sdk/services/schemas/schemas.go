// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package schemas maps Core's schema API (SchemaController, SchemaContextController): the JSON
// Schemas of the kinds Core knows, per entity. A service is built on core.Path("schemas") or
// core.ContextPath(project, "schemas"), which serve the same schemas.
package schemas

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
)

// Schema is the schema of a kind (Core: commons.models.schemas.Schema). ID is "<entity>:<kind>".
// Schema is the JSON Schema of the kind and UISchema the console's form layout, both as Core sends
// them.
type Schema struct {
	ID       string          `json:"id,omitempty"`
	Kind     string          `json:"kind"`
	Entity   string          `json:"entity"`
	Of       []Of            `json:"of,omitempty"`
	Schema   json.RawMessage `json:"schema,omitempty"`
	UISchema json.RawMessage `json:"uiSchema,omitempty"`
}

// Of is a parent of a kind, as declared by @SpecOf (Core: Schema.Of). Core sends Entity in upper
// case.
type Of struct {
	Entity string `json:"entity"`
	Kind   string `json:"kind"`
}

// String returns "<entity>:<kind>", the format of the of parameter of Service.List.
func (o Of) String() string { return o.Entity + ":" + o.Kind }

// Service reads the schemas under a base path.
type Service struct {
	c    *core.Client
	base string
}

// New returns a Service on base: core.Path("schemas") or core.ContextPath(project, "schemas").
func New(c *core.Client, base string) *Service {
	return &Service{c: c, base: base}
}

// List returns one page of the schemas of entity: GET {base}/{entity}?of={of}&{page}. of, as
// "<entity>:<kind>" (e.g. "FUNCTION:python"), keeps only the kinds declaring that parent; empty
// lists every kind.
func (s *Service) List(ctx context.Context, entity, of string, page core.Pageable) (core.Page[Schema], error) {
	q := url.Values{}
	if of != "" {
		q.Set("of", of)
	}
	page.Apply(q)
	var out core.Page[Schema]
	err := s.c.Do(ctx, http.MethodGet, core.JoinPath(s.base, entity), q, nil, &out)
	return out, err
}

// Get returns the schema of kind for entity: GET {base}/{entity}/{kind}.
func (s *Service) Get(ctx context.Context, entity, kind string) (Schema, error) {
	var out Schema
	err := s.c.Do(ctx, http.MethodGet, core.JoinPath(s.base, entity, kind), nil, nil, &out)
	return out, err
}
