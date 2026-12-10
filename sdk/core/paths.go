// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"net/url"
	"strings"
)

// Path returns the path of a resource outside any project, relative to /api/{version}:
// Path("projects") is /projects, Path("artifacts", "templates") is /artifacts/templates.
// Every segment is escaped.
func Path(resource string, elems ...string) string {
	return JoinPath("", append([]string{resource}, elems...)...)
}

// ContextPath returns the path of a resource inside a project, relative to /api/{version}:
// ContextPath("p1", "artifacts") is /-/p1/artifacts. Every segment is escaped.
func ContextPath(project, resource string, elems ...string) string {
	return JoinPath("", append([]string{"-", project, resource}, elems...)...)
}

// JoinPath appends escaped segments to base, which is used as it is:
// JoinPath(ContextPath("p1", "runs"), id, "stop").
func JoinPath(base string, elems ...string) string {
	var b strings.Builder
	b.WriteString(strings.TrimRight(base, "/"))
	for _, e := range elems {
		b.WriteByte('/')
		b.WriteString(url.PathEscape(e))
	}
	return b.String()
}
