// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package schemas_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/schemas"
)

const runSchema = `{"id":"run:python+job:run","kind":"python+job:run","entity":"RUN",` +
	`"of":[{"entity":"TASK","kind":"python+job"},{"entity":"FUNCTION","kind":"python"}],` +
	`"schema":{"type":"object","properties":{"x":{"type":"string"}}},"uiSchema":{"ui:order":["x"]}}`

func TestListAndGet(t *testing.T) {
	type call struct{ path, query string }
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, call{r.URL.EscapedPath(), r.URL.RawQuery})
		if r.URL.Query().Has("page") || r.URL.Query().Has("of") {
			_, _ = io.WriteString(w, `{"content":[`+runSchema+`],"totalElements":1,"totalPages":1,"number":0,"last":true}`)
			return
		}
		_, _ = io.WriteString(w, runSchema)
	}))
	defer srv.Close()
	c, _ := core.New(core.Config{Endpoint: srv.URL})
	ctx := context.Background()
	svc := schemas.New(c, core.Path("schemas"))

	page, err := svc.List(ctx, "run", "FUNCTION:python", core.Pageable{Page: 1, Size: 50})
	if err != nil || len(page.Content) != 1 || page.HasNext() {
		t.Fatalf("list %+v %v", page, err)
	}
	s, err := svc.Get(ctx, "run", "python+job:run")
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "run:python+job:run" || s.Kind != "python+job:run" || len(s.Of) != 2 ||
		s.Of[1].String() != "FUNCTION:python" || string(s.Schema) != `{"type":"object","properties":{"x":{"type":"string"}}}` ||
		string(s.UISchema) != `{"ui:order":["x"]}` {
		t.Errorf("get %+v", s)
	}
	want := []call{
		{"/api/v1/schemas/run", "of=FUNCTION%3Apython&page=1&size=50"},
		{"/api/v1/schemas/run/python+job:run", ""},
	}
	if len(calls) != 2 || calls[0] != want[0] || calls[1] != want[1] {
		t.Errorf("calls %+v", calls)
	}
}
