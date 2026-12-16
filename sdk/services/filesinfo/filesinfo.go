// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package filesinfo maps the files info read of Core's entity files API (BaseEntityFilesController):
// the info of an entity's files is read under its base path, at {base}/{id}/files/info. Core
// answers from the entity's status, or else by listing the entity's path in its store.
package filesinfo

import (
	"context"
	"net/http"
	"net/url"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/files"
)

// Slice is one slice of files info, as Core serializes a Page (files from the status) or a
// TokenSlice (files listed in the store, continued by NextToken).
type Slice struct {
	Content   []files.FileInfo `json:"content"`
	Number    int              `json:"number"`
	Size      int              `json:"size"`
	Last      bool             `json:"last"`
	NextToken string           `json:"nextToken,omitempty"`
}

// Service reads the files info of the entities under a base path.
type Service struct {
	c    *core.Client
	base string
}

// New returns a Service on base, e.g. core.ContextPath(project, "artifacts").
func New(c *core.Client, base string) *Service {
	return &Service{c: c, base: base}
}

// List returns one slice of the files info of the entity with id: GET {base}/{id}/files/info.
// token continues a slice listed from the store (its NextToken); empty starts from page.
func (s *Service) List(ctx context.Context, id string, page core.Pageable, token string) (Slice, error) {
	q := url.Values{}
	page.Apply(q)
	if token != "" {
		q.Set("token", token)
	}
	var out Slice
	err := s.c.Do(ctx, http.MethodGet, core.JoinPath(s.base, id, "files", "info"), q, nil, &out)
	return out, err
}

// ListAll returns the files info of the entity with id, reading every slice.
func (s *Service) ListAll(ctx context.Context, id string) ([]files.FileInfo, error) {
	var (
		all   []files.FileInfo
		page  core.Pageable
		token string
	)
	for {
		sl, err := s.List(ctx, id, page, token)
		if err != nil {
			return nil, err
		}
		all = append(all, sl.Content...)
		switch {
		case sl.NextToken != "":
			token = sl.NextToken
		case sl.Last || len(sl.Content) == 0:
			return all, nil
		default:
			page = page.Next()
		}
	}
}
