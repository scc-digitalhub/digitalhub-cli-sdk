// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package secrets_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/secrets"
)

func TestReadAndStore(t *testing.T) {
	var method, path, query, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		method, path, query, body = r.Method, r.URL.EscapedPath(), r.URL.RawQuery, string(b)
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `{"a":"1"}`)
		}
	}))
	defer srv.Close()
	c, _ := core.New(core.Config{Endpoint: srv.URL})
	s := secrets.New(c, core.ContextPath("p1", "secrets"))
	ctx := context.Background()

	got, err := s.Read(ctx, "a", "b")
	if err != nil {
		t.Fatal(err)
	}
	if method != "GET" || path != "/api/v1/-/p1/secrets/data" || query != "keys=a&keys=b" || len(got) != 1 || got["a"] != "1" {
		t.Errorf("%s %s?%s: %v", method, path, query, got)
	}

	if err := s.Store(ctx, map[string]string{"a": "2"}); err != nil {
		t.Fatal(err)
	}
	if method != "PUT" || path != "/api/v1/-/p1/secrets/data" || body != `{"a":"2"}` {
		t.Errorf("%s %s: %s", method, path, body)
	}
}

func TestNothingToDo(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	defer srv.Close()
	c, _ := core.New(core.Config{Endpoint: srv.URL})
	s := secrets.New(c, core.ContextPath("p1", "secrets"))

	got, err := s.Read(context.Background())
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("read: %v %v", got, err)
	}
	if err := s.Store(context.Background(), nil); err != nil {
		t.Error(err)
	}
	if calls != 0 {
		t.Errorf("%d calls", calls)
	}
}

func TestStoreMissingSecret(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"status":400,"message":"missing secrets for x"}`)
	}))
	defer srv.Close()
	c, _ := core.New(core.Config{Endpoint: srv.URL})

	err := secrets.New(c, core.ContextPath("p1", "secrets")).Store(context.Background(), map[string]string{"x": "1"})
	if core.StatusCode(err) != http.StatusBadRequest {
		t.Errorf("error %v", err)
	}
}
