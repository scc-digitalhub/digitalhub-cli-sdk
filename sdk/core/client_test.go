// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package core_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
)

type recorded struct {
	method, path, rawQuery, auth, contentType, body string
}

func server(t *testing.T, status int, resp string) (*core.Client, *recorded) {
	t.Helper()
	rec := &recorded{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*rec = recorded{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Get("Authorization"), r.Header.Get("Content-Type"), string(b)}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, resp)
	}))
	t.Cleanup(srv.Close)
	c, err := core.New(core.Config{Endpoint: srv.URL + "/", AccessToken: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	return c, rec
}

func TestNewValidates(t *testing.T) {
	for _, ep := range []string{"", "core.example.org", "ftp://core"} {
		if _, err := core.New(core.Config{Endpoint: ep}); err == nil {
			t.Errorf("New(%q): expected an error", ep)
		}
	}
}

func TestDoEncodesRequest(t *testing.T) {
	c, rec := server(t, 200, `{"name":"x"}`)
	q := url.Values{"function": {"python://p1/fn:abc"}, "kind": {"python+job"}}
	var out map[string]any
	if err := c.Do(context.Background(), http.MethodPost, core.ContextPath("p 1", "tasks"), q, map[string]string{"a": "b"}, &out); err != nil {
		t.Fatal(err)
	}
	if rec.method != "POST" || rec.path != "/api/v1/-/p%201/tasks" {
		t.Errorf("request %s %s", rec.method, rec.path)
	}
	got, _ := url.ParseQuery(rec.rawQuery)
	if got.Get("function") != "python://p1/fn:abc" || got.Get("kind") != "python+job" {
		t.Errorf("query %q decodes to %v", rec.rawQuery, got)
	}
	if rec.auth != "Bearer tok" || rec.contentType != "application/json" || rec.body != `{"a":"b"}` {
		t.Errorf("auth %q, content type %q, body %q", rec.auth, rec.contentType, rec.body)
	}
	if out["name"] != "x" {
		t.Errorf("decoded %v", out)
	}
}

func TestDoBasicAuth(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, _ := r.BasicAuth()
		auth = u + ":" + p
	}))
	defer srv.Close()
	c, _ := core.New(core.Config{Endpoint: srv.URL, Username: "u", Password: "p"})
	if err := c.Do(context.Background(), "GET", "/x", nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if auth != "u:p" {
		t.Errorf("basic auth %q", auth)
	}
}

func TestDoSuccessStatuses(t *testing.T) {
	for _, st := range []int{200, 201, 202} {
		c, _ := server(t, st, `{"id":"1"}`)
		var out struct{ ID string }
		if err := c.Do(context.Background(), "GET", "/x", nil, nil, &out); err != nil || out.ID != "1" {
			t.Errorf("status %d: %v %v", st, out, err)
		}
	}
	c, _ := server(t, 204, "")
	out := map[string]any{"kept": true}
	if err := c.Do(context.Background(), "DELETE", "/x", nil, nil, &out); err != nil || out["kept"] != true {
		t.Errorf("204: %v %v", out, err)
	}
}

func TestDoRawBodies(t *testing.T) {
	c, rec := server(t, 200, `{"z":1,"a":2}`)
	var raw []byte
	if err := c.Do(context.Background(), "PUT", "/x", nil, []byte(`{"keep":"as is"}`), &raw); err != nil {
		t.Fatal(err)
	}
	if rec.body != `{"keep":"as is"}` || string(raw) != `{"z":1,"a":2}` {
		t.Errorf("sent %q, received %q", rec.body, raw)
	}
	var rm json.RawMessage
	if err := c.Do(context.Background(), "GET", "/x", nil, nil, &rm); err != nil || string(rm) != `{"z":1,"a":2}` {
		t.Errorf("raw message %q %v", rm, err)
	}
}

func TestDoErrors(t *testing.T) {
	c, _ := server(t, 404, `{"status":404,"message":"no such entity","errorCode":"NOT_FOUND"}`)
	err := c.Do(context.Background(), "GET", "/x/1", nil, nil, nil)
	var e *core.Error
	if !errors.As(err, &e) || e.Status != 404 || e.Message != "no such entity" || e.ErrorCode != "NOT_FOUND" {
		t.Fatalf("error %#v", err)
	}
	if !core.IsNotFound(err) || err.Error() != "core responded with 404 Not Found: no such entity" {
		t.Errorf("error text %q", err)
	}

	c, _ = server(t, 502, `<html>bad gateway</html>`)
	err = c.Do(context.Background(), "GET", "/x", nil, nil, nil)
	if core.StatusCode(err) != 502 || err.Error() != "core responded with 502 Bad Gateway" {
		t.Errorf("error %v", err)
	}
}

func TestPaths(t *testing.T) {
	cases := map[string]string{
		core.Path("projects"):                                         "/projects",
		core.Path("artifacts", "templates"):                           "/artifacts/templates",
		core.ContextPath("p1", "runs"):                                "/-/p1/runs",
		core.JoinPath(core.ContextPath("p1", "runs"), "id/x", "stop"): "/-/p1/runs/id%2Fx/stop",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestPageable(t *testing.T) {
	q := url.Values{"sort": {"old"}}
	core.Pageable{Page: 2, Size: 10, Sort: []string{"created,desc", "name"}}.Apply(q)
	if q.Get("page") != "2" || q.Get("size") != "10" || len(q["sort"]) != 2 || q["sort"][0] != "created,desc" {
		t.Errorf("query %v", q)
	}
	q = url.Values{}
	core.Pageable{}.Apply(q)
	if len(q) != 0 {
		t.Errorf("zero pageable wrote %v", q)
	}
}

func TestPageHasNext(t *testing.T) {
	var p core.Page[map[string]any]
	_ = json.Unmarshal([]byte(`{"content":[{}],"number":0,"totalPages":2,"last":false}`), &p)
	if !p.HasNext() {
		t.Error("page 0 of 2 should have a next page")
	}
	_ = json.Unmarshal([]byte(`{"content":[{}],"number":1,"totalPages":2,"last":true}`), &p)
	if p.HasNext() {
		t.Error("last page should have no next page")
	}
}
