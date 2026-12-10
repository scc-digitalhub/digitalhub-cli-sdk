// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package lifecycle_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/models"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/lifecycle"
)

type run struct {
	models.Base
	models.Status `json:"status,omitempty"`
}

func TestPerform(t *testing.T) {
	var method, path string
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.EscapedPath()
		body, _ = io.ReadAll(r.Body)
		_, _ = io.WriteString(w, `{"id":"r1","name":"r1","kind":"python+run","project":"p1","status":{"state":"STOPPING"}}`)
	}))
	defer srv.Close()
	c, _ := core.New(core.Config{Endpoint: srv.URL})

	m := lifecycle.New[run](c, core.ContextPath("p1", "runs"))
	r, err := m.Perform(context.Background(), "r1", "stop")
	if err != nil {
		t.Fatal(err)
	}
	if method != "POST" || path != "/api/v1/-/p1/runs/r1/stop" || len(body) != 0 {
		t.Errorf("sent %s %s %q", method, path, body)
	}
	if r.ID != "r1" || r.State() != "STOPPING" {
		t.Errorf("decoded %+v", r)
	}
}
