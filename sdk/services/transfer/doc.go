// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package transfer is the v0.2 upload and download service, which also updates entities.
//
// Deprecated: use services/files for the store transfers; updating the entity (lifecycle action,
// status patch) belongs to the client, with services/lifecycle and services/entity. The package
// will be removed in v0.4.0.
package transfer
