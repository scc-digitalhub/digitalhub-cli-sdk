// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package models holds the building blocks of Core's DTOs, as Core's commons models declare them
// (BaseDTO, MetadataDTO, SpecDTO, StatusDTO, ExtensibleDTO). An entity DTO is not defined here: the
// caller composes it from these parts, as each Core entity module does, e.g.
//
//	type Artifact struct {
//		models.Base
//		models.Metadata   `json:"metadata,omitempty"`
//		models.Spec       `json:"spec,omitempty"`
//		models.Status     `json:"status,omitempty"`
//		models.Extensions `json:"extensions,omitempty"`
//	}
//
// Base is inlined in JSON; the other parts are maps and need the JSON tag on the embedded field.
// Their methods are promoted, so the composed type satisfies the With* interfaces it embeds.
//
// Like Core's DTO classes, a composed type keeps only the fields it declares: unknown top-level
// fields are dropped when decoding. Content inside metadata, spec, status and extensions is kept.
package models

// Base holds the identity fields of every DTO (Core: BaseDTO).
type Base struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Project string `json:"project,omitempty"`
	Key     string `json:"key,omitempty"`
	User    string `json:"user,omitempty"`
}

func (b Base) GetID() string      { return b.ID }
func (b Base) GetName() string    { return b.Name }
func (b Base) GetKind() string    { return b.Kind }
func (b Base) GetProject() string { return b.Project }
func (b Base) GetKey() string     { return b.Key }
func (b Base) GetUser() string    { return b.User }

// Metadata is the metadata map of a DTO (Core: MetadataDTO). Typed views: BaseMetadataFrom,
// AuditMetadataFrom, VersioningMetadataFrom.
type Metadata map[string]any

func (m Metadata) GetMetadata() map[string]any { return m }

// Spec is the spec map of a DTO (Core: SpecDTO).
type Spec map[string]any

func (s Spec) GetSpec() map[string]any { return s }

// Status is the status map of a DTO (Core: StatusDTO).
type Status map[string]any

func (s Status) GetStatus() map[string]any { return s }

// State returns status.state, empty when missing.
func (s Status) State() State {
	v, _ := s["state"].(string)
	return State(v)
}

// Extensions is the extensions list of a DTO (Core: ExtensibleDTO).
type Extensions []map[string]any

func (e Extensions) GetExtensions() []map[string]any { return e }

// WithBase is implemented by every DTO (Core: BaseDTO).
type WithBase interface {
	GetID() string
	GetName() string
	GetKind() string
	GetProject() string
	GetKey() string
	GetUser() string
}

// WithMetadata is implemented by DTOs with metadata (Core: MetadataDTO).
type WithMetadata interface {
	GetMetadata() map[string]any
}

// WithSpec is implemented by DTOs with a spec (Core: SpecDTO).
type WithSpec interface {
	GetSpec() map[string]any
}

// WithStatus is implemented by DTOs with a status (Core: StatusDTO).
type WithStatus interface {
	GetStatus() map[string]any
	State() State
}

// WithExtensions is implemented by DTOs with extensions (Core: ExtensibleDTO).
type WithExtensions interface {
	GetExtensions() []map[string]any
}
