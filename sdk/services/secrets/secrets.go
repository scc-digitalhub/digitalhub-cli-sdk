// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package secrets maps the data part of Core's SecretService, as SecretContextController exposes
// it over HTTP: the values of the secrets of a project, read and stored by name under
// {base}/data. The secret objects are entities: use services/entity on the same base, e.g.
// entity.New[Secret](c, core.ContextPath(project, "secrets")).
//
// Core answers what it can: a read skips names without a secret (and returns nothing when no
// secret provider is configured), a store fails with 400 when a name has no secret.
package secrets

import (
	"context"
	"net/http"
	"net/url"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
)

// Service reads and stores the values of the secrets under a base path.
type Service struct {
	c    *core.Client
	base string
}

// New returns a Service on base, e.g. core.ContextPath(project, "secrets").
func New(c *core.Client, base string) *Service {
	return &Service{c: c, base: base}
}

// Read returns the values of the secrets named names, by name: GET {base}/data?keys=...
// Names without a secret are missing from the result. No names reads nothing.
func (s *Service) Read(ctx context.Context, names ...string) (map[string]string, error) {
	out := map[string]string{}
	if len(names) == 0 {
		return out, nil
	}
	err := s.c.Do(ctx, http.MethodGet, core.JoinPath(s.base, "data"), url.Values{"keys": names}, nil, &out)
	return out, err
}

// Store sets the values of the secrets named by the keys of values: PUT {base}/data. Every
// secret must exist. No values stores nothing.
func (s *Service) Store(ctx context.Context, values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	return s.c.Do(ctx, http.MethodPut, core.JoinPath(s.base, "data"), nil, values, nil)
}
