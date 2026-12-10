// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package logs_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/logs"
)

func TestList(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.EscapedPath()
		// "aGVsbG8K" is "hello\n"
		_, _ = io.WriteString(w, `[{"id":"main","run":"r1","project":"p1","content":"aGVsbG8K"},{"id":"init","content":""}]`)
	}))
	defer srv.Close()
	c, _ := core.New(core.Config{Endpoint: srv.URL})

	got, err := logs.New(c, core.ContextPath("p1", "runs")).List(context.Background(), "r1")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/api/v1/-/p1/runs/r1/logs" || len(got) != 2 || got[0].ID != "main" || string(got[0].Content) != "hello\n" || len(got[1].Content) != 0 {
		t.Errorf("path %s, logs %+v", path, got)
	}
}
