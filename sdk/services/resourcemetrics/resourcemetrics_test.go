// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package resourcemetrics_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/resourcemetrics"
)

func TestGet(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.EscapedPath())
		_, _ = io.WriteString(w, `{"run":"r1","metrics":[{"name":"cpu","unit":"cores","metrics":[{"timestamp":1,"value":0.5}],"summary":[{"name":"avg","value":0.4}],"quota":2}]}`)
	}))
	defer srv.Close()
	c, _ := core.New(core.Config{Endpoint: srv.URL})
	ctx := context.Background()

	m, err := resourcemetrics.New(c, core.ContextPath("p1", "runs")).Get(ctx, "r1")
	if err != nil {
		t.Fatal(err)
	}
	if m.Run != "r1" || len(m.Metrics) != 1 || m.Metrics[0].Summary[0].Value != 0.4 || *m.Metrics[0].Quota != 2 {
		t.Errorf("metrics %+v", m)
	}
	if _, err := resourcemetrics.New(c, core.Path("projects")).Get(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := resourcemetrics.New(c, "").Get(ctx, ""); err != nil {
		t.Fatal(err)
	}
	want := []string{"/api/v1/-/p1/runs/r1/resource_metrics", "/api/v1/projects/p1/resource_metrics", "/api/v1/resource_metrics"}
	for i := range want {
		if paths[i] != want[i] {
			t.Errorf("request %d: %s, want %s", i, paths[i], want[i])
		}
	}
}
