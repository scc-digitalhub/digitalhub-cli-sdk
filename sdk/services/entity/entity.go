// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package entity maps Core's EntityService and VersionableEntityService, as BaseEntityController
// exposes them over HTTP. A service is built on a base path, e.g. core.ContextPath(project,
// "artifacts"), and is generic over the DTO the caller composes: the package knows no entity.
package entity

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/models"
)

// Service is Core's EntityService on a base path.
type Service[D models.WithBase] struct {
	c    *core.Client
	base string
}

// New returns a Service for the DTO D on base.
func New[D models.WithBase](c *core.Client, base string) *Service[D] {
	return &Service[D]{c: c, base: base}
}

// BasePath returns the base path the service was built on.
func (s *Service[D]) BasePath() string { return s.base }

// Create creates dto: POST {base}.
func (s *Service[D]) Create(ctx context.Context, dto D) (D, error) {
	var out D
	err := s.c.Do(ctx, http.MethodPost, s.base, nil, dto, &out)
	return out, err
}

// Get returns the DTO with id: GET {base}/{id}.
func (s *Service[D]) Get(ctx context.Context, id string) (D, error) {
	var out D
	err := s.c.Do(ctx, http.MethodGet, core.JoinPath(s.base, id), nil, nil, &out)
	return out, err
}

// Update replaces the DTO with id by dto: PUT {base}/{id}. dto is the whole object.
// force asks Core to also replace the spec of an entity whose spec is otherwise immutable; it
// requires the owner or an admin.
func (s *Service[D]) Update(ctx context.Context, id string, dto D, force bool) (D, error) {
	var out D
	err := s.c.Do(ctx, http.MethodPut, core.JoinPath(s.base, id), forceQuery(force), dto, &out)
	return out, err
}

// Patch merges dto into the DTO with id: PATCH {base}/{id}.
//
// Core validates dto as a whole DTO, so name, kind and project must be set: copy Base from the
// current object. Core applies metadata and status as a JSON merge patch (RFC 7396): nil maps are
// omitted and left unchanged, keys set to nil are removed, arrays are replaced as a whole. spec is
// merged only with force, otherwise Core keeps the current one.
func (s *Service[D]) Patch(ctx context.Context, id string, dto D, force bool) (D, error) {
	var out D
	err := s.c.Do(ctx, http.MethodPatch, core.JoinPath(s.base, id), forceQuery(force), dto, &out)
	return out, err
}

// Delete deletes the DTO with id: DELETE {base}/{id}. Core may complete the deletion in the
// background, after the call returns.
func (s *Service[D]) Delete(ctx context.Context, id string) error {
	return s.c.Do(ctx, http.MethodDelete, core.JoinPath(s.base, id), nil, nil, nil)
}

// Search returns one page of the DTOs matching filter: GET {base}?{filter}&{page}. The filter
// fields are those of the entity's filter in Core (e.g. q, name, kind, state, created, updated).
func (s *Service[D]) Search(ctx context.Context, filter url.Values, page core.Pageable) (core.Page[D], error) {
	return s.search(ctx, filter, "", page)
}

// SearchAll returns the DTOs matching filter from every page.
func (s *Service[D]) SearchAll(ctx context.Context, filter url.Values) ([]D, error) {
	return s.searchAll(ctx, filter, "")
}

func (s *Service[D]) search(ctx context.Context, filter url.Values, versions string, page core.Pageable) (core.Page[D], error) {
	q := url.Values{}
	for k, v := range filter {
		q[k] = append([]string(nil), v...)
	}
	if versions != "" {
		q.Set("versions", versions)
	}
	page.Apply(q)
	var out core.Page[D]
	err := s.c.Do(ctx, http.MethodGet, s.base, q, nil, &out)
	return out, err
}

func (s *Service[D]) searchAll(ctx context.Context, filter url.Values, versions string) ([]D, error) {
	var all []D
	page := core.Pageable{}
	for {
		p, err := s.search(ctx, filter, versions, page)
		if err != nil {
			return nil, err
		}
		all = append(all, p.Content...)
		if !p.HasNext() || len(p.Content) == 0 {
			return all, nil
		}
		page = page.Next()
	}
}

func forceQuery(force bool) url.Values {
	if !force {
		return nil
	}
	return url.Values{"force": {"true"}}
}

// Versionable is Core's VersionableEntityService on a base path: a Service for entities that
// have versions, all sharing a name.
type Versionable[D models.WithBase] struct {
	*Service[D]
}

// NewVersionable returns a Versionable for the DTO D on base.
func NewVersionable[D models.WithBase](c *core.Client, base string) *Versionable[D] {
	return &Versionable[D]{Service: New[D](c, base)}
}

// Search returns one page of every version matching filter: versions=all.
func (s *Versionable[D]) Search(ctx context.Context, filter url.Values, page core.Pageable) (core.Page[D], error) {
	return s.search(ctx, filter, "all", page)
}

// SearchAll returns every version matching filter, from every page: versions=all.
func (s *Versionable[D]) SearchAll(ctx context.Context, filter url.Values) ([]D, error) {
	return s.searchAll(ctx, filter, "all")
}

// SearchLatest returns one page of the latest versions matching filter: versions=latest.
func (s *Versionable[D]) SearchLatest(ctx context.Context, filter url.Values, page core.Pageable) (core.Page[D], error) {
	return s.search(ctx, filter, "latest", page)
}

// SearchLatestAll returns the latest versions matching filter, from every page: versions=latest.
func (s *Versionable[D]) SearchLatestAll(ctx context.Context, filter url.Values) ([]D, error) {
	return s.searchAll(ctx, filter, "latest")
}

// FindAll returns every version named name.
func (s *Versionable[D]) FindAll(ctx context.Context, name string) ([]D, error) {
	return s.searchAll(ctx, url.Values{"name": {name}}, "all")
}

// GetLatestByName returns the latest version named name; the error is a 404 *core.Error when
// there is none.
func (s *Versionable[D]) GetLatestByName(ctx context.Context, name string) (D, error) {
	var zero D
	p, err := s.search(ctx, url.Values{"name": {name}}, "latest", core.Pageable{Size: 1})
	if err != nil {
		return zero, err
	}
	if len(p.Content) == 0 {
		return zero, &core.Error{
			Status:  http.StatusNotFound,
			Message: fmt.Sprintf("no entity named %q", name),
			Method:  http.MethodGet,
			URL:     s.c.URL(s.base, url.Values{"name": {name}, "versions": {"latest"}}),
		}
	}
	return p.Content[0], nil
}

// DeleteAll deletes every version named name: DELETE {base}?name={name}.
func (s *Versionable[D]) DeleteAll(ctx context.Context, name string) error {
	return s.c.Do(ctx, http.MethodDelete, s.base, url.Values{"name": {name}}, nil, nil)
}
