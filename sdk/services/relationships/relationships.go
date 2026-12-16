// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package relationships maps Core's relationships API (BaseRelationshipsAwareEntityController): the
// relationships of an entity are read under its base path, at {base}/{id}/relationships.
package relationships

import (
	"context"
	"net/http"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
)

// Relationship types (Core: RelationshipName).
const (
	ProducedBy = "produced_by"
	Consumes   = "consumes"
	RunOf      = "run_of"
	StepOf     = "step_of"
)

// Relationship links two entities by key (Core: RelationshipDetail).
type Relationship struct {
	Type   string `json:"type"`
	Source string `json:"source,omitempty"`
	Dest   string `json:"dest,omitempty"`
}

// Service reads the relationships of the entities under a base path.
type Service struct {
	c    *core.Client
	base string
}

// New returns a Service on base, e.g. core.ContextPath(project, "runs").
func New(c *core.Client, base string) *Service {
	return &Service{c: c, base: base}
}

// List returns the relationships of the entity with id: GET {base}/{id}/relationships.
func (s *Service) List(ctx context.Context, id string) ([]Relationship, error) {
	var out []Relationship
	err := s.c.Do(ctx, http.MethodGet, core.JoinPath(s.base, id, "relationships"), nil, nil, &out)
	return out, err
}
