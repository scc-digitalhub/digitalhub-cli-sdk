// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package logs maps Core's LogService, as the runs controller exposes it over HTTP: the logs of
// an entity are read under its base path, at {base}/{id}/logs.
package logs

import (
	"context"
	"net/http"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
)

// Log is a log of an entity (Core: logs.Log). Content is decoded from Core's base64.
type Log struct {
	ID         string         `json:"id,omitempty"`
	Run        string         `json:"run,omitempty"`
	Project    string         `json:"project,omitempty"`
	User       string         `json:"user,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	Extensions map[string]any `json:"extensions,omitempty"`
	Content    []byte         `json:"content,omitempty"`
}

// Service reads the logs of the entities under a base path.
type Service struct {
	c    *core.Client
	base string
}

// New returns a Service on base, e.g. core.ContextPath(project, "runs").
func New(c *core.Client, base string) *Service {
	return &Service{c: c, base: base}
}

// List returns the logs of the entity with id: GET {base}/{id}/logs.
func (s *Service) List(ctx context.Context, id string) ([]Log, error) {
	var out []Log
	err := s.c.Do(ctx, http.MethodGet, core.JoinPath(s.base, id, "logs"), nil, nil, &out)
	return out, err
}
