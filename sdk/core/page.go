// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"net/url"
	"strconv"
)

// Page is one page of results, as Core serializes Spring's Page.
type Page[D any] struct {
	Content          []D   `json:"content"`
	TotalElements    int64 `json:"totalElements"`
	TotalPages       int   `json:"totalPages"`
	Number           int   `json:"number"`
	Size             int   `json:"size"`
	NumberOfElements int   `json:"numberOfElements"`
	First            bool  `json:"first"`
	Last             bool  `json:"last"`
	Empty            bool  `json:"empty"`
}

// HasNext reports whether a page follows this one.
func (p Page[D]) HasNext() bool {
	return !p.Last && p.Number+1 < p.TotalPages
}

// Pageable selects a page, as Spring's Pageable: zero values are left to Core's defaults.
type Pageable struct {
	// Page is the 0-based page number.
	Page int
	// Size is the page size; Core's default when 0.
	Size int
	// Sort lists sort orders as "field" or "field,asc|desc"; Core's default when empty.
	Sort []string
}

// Apply writes the page parameters into q.
func (p Pageable) Apply(q url.Values) {
	if p.Page > 0 {
		q.Set("page", strconv.Itoa(p.Page))
	}
	if p.Size > 0 {
		q.Set("size", strconv.Itoa(p.Size))
	}
	if len(p.Sort) > 0 {
		q.Del("sort")
		for _, s := range p.Sort {
			q.Add("sort", s)
		}
	}
}

// Next returns the Pageable of the page after this one.
func (p Pageable) Next() Pageable {
	p.Page++
	return p
}
