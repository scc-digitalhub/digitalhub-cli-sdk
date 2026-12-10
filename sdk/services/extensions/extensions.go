// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package extensions maps Core's extension API on extensible entities (BaseExtensibleEntityController):
// the extensions of an entity are read, stored and added under its base path, at {base}/{id}/extensions.
// A single extension is read, updated and deleted by id through the project's extensions path,
// core.ContextPath(project, "extensions"), with services/entity.
package extensions

import (
	"context"
	"net/http"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/models"
)

// Extension is an extension of an entity (Core: extensions.model.Extension: BaseDTO, SpecDTO,
// StatusDTO). Entity and Parent name the entity it extends.
type Extension struct {
	models.Base
	Entity        string `json:"entity,omitempty"`
	Parent        string `json:"parent,omitempty"`
	models.Spec   `json:"spec,omitempty"`
	models.Status `json:"status,omitempty"`
}

// Service manages the extensions of the entities under a base path.
type Service struct {
	c    *core.Client
	base string
}

// New returns a Service on base, e.g. core.ContextPath(project, "artifacts") or core.Path("projects").
func New(c *core.Client, base string) *Service {
	return &Service{c: c, base: base}
}

// List returns the extensions of the entity with id: GET {base}/{id}/extensions.
func (s *Service) List(ctx context.Context, id string) ([]Extension, error) {
	var out []Extension
	err := s.c.Do(ctx, http.MethodGet, core.JoinPath(s.base, id, "extensions"), nil, nil, &out)
	return out, err
}

// Store replaces the extensions of the entity with id: PUT {base}/{id}/extensions.
func (s *Service) Store(ctx context.Context, id string, exts []Extension) ([]Extension, error) {
	if exts == nil {
		exts = []Extension{}
	}
	var out []Extension
	err := s.c.Do(ctx, http.MethodPut, core.JoinPath(s.base, id, "extensions"), nil, exts, &out)
	return out, err
}

// Create adds ext to the entity with id: POST {base}/{id}/extensions.
func (s *Service) Create(ctx context.Context, id string, ext Extension) (Extension, error) {
	var out Extension
	err := s.c.Do(ctx, http.MethodPost, core.JoinPath(s.base, id, "extensions"), nil, ext, &out)
	return out, err
}
