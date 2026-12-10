// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package extensions_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/models"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/extensions"
)

func TestExtensions(t *testing.T) {
	type call struct{ method, path, body string }
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls = append(calls, call{r.Method, r.URL.EscapedPath(), string(b)})
		switch r.Method {
		case http.MethodPost:
			_, _ = w.Write(b)
		case http.MethodPut:
			_, _ = w.Write(b)
		default:
			_, _ = io.WriteString(w, `[{"id":"e1","name":"ext","kind":"k","entity":"artifact","parent":"a1","spec":{"x":1}}]`)
		}
	}))
	defer srv.Close()
	c, _ := core.New(core.Config{Endpoint: srv.URL})
	ctx := context.Background()
	svc := extensions.New(c, core.ContextPath("p1", "artifacts"))

	list, err := svc.List(ctx, "a1")
	if err != nil || len(list) != 1 || list[0].ID != "e1" || list[0].Parent != "a1" || list[0].Spec["x"] != float64(1) {
		t.Fatalf("list %+v %v", list, err)
	}
	ext := extensions.Extension{Base: models.Base{Name: "n", Kind: "k"}}
	if _, err := svc.Create(ctx, "a1", ext); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Store(ctx, "a1", nil); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/-/p1/artifacts/a1/extensions"
	if calls[0] != (call{"GET", base, ""}) || calls[1].method != "POST" || calls[1].path != base ||
		calls[1].body != `{"name":"n","kind":"k"}` || calls[2] != (call{"PUT", base, "[]"}) {
		t.Errorf("calls %+v", calls)
	}
}
