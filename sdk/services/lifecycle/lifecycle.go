// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package lifecycle maps Core's LifecycleManager.perform, as BaseLifecycleEntityController exposes
// it over HTTP. Which actions an entity accepts is defined by its lifecycle in Core (e.g. runs:
// build, run, stop, resume, delete; artifacts: upload, ready, error); the package knows none.
package lifecycle

import (
	"context"
	"net/http"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/models"
)

// Manager performs lifecycle actions on the DTOs under a base path.
type Manager[D models.WithBase] struct {
	c    *core.Client
	base string
}

// New returns a Manager for the DTO D on base, e.g. core.ContextPath(project, "runs").
func New[D models.WithBase](c *core.Client, base string) *Manager[D] {
	return &Manager[D]{c: c, base: base}
}

// BasePath returns the base path the manager was built on.
func (m *Manager[D]) BasePath() string { return m.base }

// Perform sends action to the DTO with id and returns it updated: POST {base}/{id}/{action}.
// Core matches the action case-insensitively.
func (m *Manager[D]) Perform(ctx context.Context, id, action string) (D, error) {
	var out D
	err := m.c.Do(ctx, http.MethodPost, core.JoinPath(m.base, id, action), nil, nil, &out)
	return out, err
}
