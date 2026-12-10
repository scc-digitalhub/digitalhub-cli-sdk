// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package models

import (
	"encoding/json"
	"fmt"
	"time"
)

// BaseMetadata is a typed view of metadata (Core: metadata.BaseMetadata).
type BaseMetadata struct {
	Project     string     `json:"project,omitempty"`
	Name        string     `json:"name,omitempty"`
	Description string     `json:"description,omitempty"`
	Created     *time.Time `json:"created,omitempty"`
	Updated     *time.Time `json:"updated,omitempty"`
	Labels      []string   `json:"labels,omitempty"`
}

// AuditMetadata is a typed view of metadata (Core: metadata.AuditMetadata).
type AuditMetadata struct {
	CreatedBy string     `json:"created_by,omitempty"`
	UpdatedBy string     `json:"updated_by,omitempty"`
	Created   *time.Time `json:"created,omitempty"`
	Updated   *time.Time `json:"updated,omitempty"`
}

// VersioningMetadata is a typed view of metadata (Core: metadata.VersioningMetadata).
type VersioningMetadata struct {
	Project string `json:"project,omitempty"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
}

// BaseMetadataFrom reads a BaseMetadata from a metadata map (Core: BaseMetadata.from).
func BaseMetadataFrom(m map[string]any) (BaseMetadata, error) {
	var v BaseMetadata
	return v, convert(m, &v)
}

// AuditMetadataFrom reads an AuditMetadata from a metadata map (Core: AuditMetadata.from).
func AuditMetadataFrom(m map[string]any) (AuditMetadata, error) {
	var v AuditMetadata
	return v, convert(m, &v)
}

// VersioningMetadataFrom reads a VersioningMetadata from a metadata map (Core: VersioningMetadata.from).
func VersioningMetadataFrom(m map[string]any) (VersioningMetadata, error) {
	var v VersioningMetadata
	return v, convert(m, &v)
}

// convert decodes the fields of out from m, ignoring the others.
func convert(m map[string]any, out any) error {
	if m == nil {
		return nil
	}
	data, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("models: %w", err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("models: %w", err)
	}
	return nil
}
