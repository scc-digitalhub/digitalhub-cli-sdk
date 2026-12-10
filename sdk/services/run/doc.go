// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package run is the v0.2 run service: function runs, stop, resume, logs and metrics.
//
// Deprecated: stop and resume are lifecycle actions (services/lifecycle Perform); running a
// function is composed by the client from services/entity. For logs and metrics use services/logs
// and services/resourcemetrics. The package will be removed.
package run
