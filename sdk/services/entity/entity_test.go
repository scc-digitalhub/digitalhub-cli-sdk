// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package entity_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/models"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/entity"
)

type artifact struct {
	models.Base
	models.Metadata `json:"metadata,omitempty"`
	models.Spec     `json:"spec,omitempty"`
	models.Status   `json:"status,omitempty"`
}

type call struct {
	Method, Path string
	Query        url.Values
	Body         string
}

// fake answers like Core: an entity echo for single objects, pages of `total` items for searches.
func fake(t *testing.T, total, size int) (*core.Client, *[]call) {
	t.Helper()
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls = append(calls, call{r.Method, r.URL.EscapedPath(), r.URL.Query(), string(b)})
		switch {
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/artifacts"):
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			pages := (total + size - 1) / size
			var content []string
			for i := page * size; i < total && i < (page+1)*size; i++ {
				content = append(content, fmt.Sprintf(`{"id":"a%d","name":"art","kind":"artifact","project":"p1"}`, i))
			}
			fmt.Fprintf(w, `{"content":[%s],"number":%d,"size":%d,"totalPages":%d,"totalElements":%d,"last":%t}`,
				strings.Join(content, ","), page, size, pages, total, page >= pages-1)
		case len(b) > 0:
			_, _ = w.Write(b)
		default:
			_, _ = io.WriteString(w, `{"id":"a1","name":"art","kind":"artifact","project":"p1","status":{"state":"READY"}}`)
		}
	}))
	t.Cleanup(srv.Close)
	c, err := core.New(core.Config{Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	return c, &calls
}

func last(calls *[]call) call { return (*calls)[len(*calls)-1] }

func TestCRUD(t *testing.T) {
	c, calls := fake(t, 0, 25)
	ctx := context.Background()
	svc := entity.New[artifact](c, core.ContextPath("p1", "artifacts"))
	base := "/api/v1/-/p1/artifacts"

	a := artifact{Base: models.Base{Name: "art", Kind: "artifact", Project: "p1"}, Spec: models.Spec{"path": "s3://b/k"}}
	out, err := svc.Create(ctx, a)
	if err != nil || out.Name != "art" || out.Spec["path"] != "s3://b/k" {
		t.Fatalf("create %+v %v", out, err)
	}
	if got := last(calls); got.Method != "POST" || got.Path != base {
		t.Errorf("create sent %+v", got)
	}

	out, err = svc.Get(ctx, "a1")
	if err != nil || out.ID != "a1" || out.State() != models.StateReady {
		t.Fatalf("get %+v %v", out, err)
	}
	if got := last(calls); got.Method != "GET" || got.Path != base+"/a1" {
		t.Errorf("get sent %+v", got)
	}

	if _, err := svc.Update(ctx, "a1", a, false); err != nil {
		t.Fatal(err)
	}
	if got := last(calls); got.Method != "PUT" || got.Path != base+"/a1" || got.Query.Has("force") {
		t.Errorf("update sent %+v", got)
	}
	if _, err := svc.Update(ctx, "a1", a, true); err != nil {
		t.Fatal(err)
	}
	if got := last(calls); got.Query.Get("force") != "true" {
		t.Errorf("forced update sent %+v", got)
	}

	patch := artifact{Base: out.Base, Status: models.Status{"state": "READY", "files": []any{}}}
	if _, err := svc.Patch(ctx, "a1", patch, false); err != nil {
		t.Fatal(err)
	}
	got := last(calls)
	var body map[string]any
	_ = json.Unmarshal([]byte(got.Body), &body)
	if got.Method != "PATCH" || got.Path != base+"/a1" || body["spec"] != nil || body["metadata"] != nil ||
		body["name"] != "art" || body["status"].(map[string]any)["state"] != "READY" {
		t.Errorf("patch sent %+v", got)
	}

	if err := svc.Delete(ctx, "a1"); err != nil {
		t.Fatal(err)
	}
	if got := last(calls); got.Method != "DELETE" || got.Path != base+"/a1" || len(got.Query) != 0 {
		t.Errorf("delete sent %+v", got)
	}
}

func TestSearch(t *testing.T) {
	c, calls := fake(t, 3, 25)
	ctx := context.Background()
	svc := entity.New[artifact](c, core.ContextPath("p1", "artifacts"))

	filter := url.Values{"kind": {"artifact"}, "q": {"a b+c"}}
	p, err := svc.Search(ctx, filter, core.Pageable{Size: 25, Sort: []string{"created,desc"}})
	if err != nil || len(p.Content) != 3 || p.TotalElements != 3 {
		t.Fatalf("search %+v %v", p, err)
	}
	got := last(calls)
	if got.Query.Get("q") != "a b+c" || got.Query.Get("kind") != "artifact" || got.Query.Get("sort") != "created,desc" ||
		got.Query.Has("versions") {
		t.Errorf("search sent %+v", got)
	}
	if len(filter) != 2 {
		t.Errorf("search modified the caller's filter: %v", filter)
	}
}

func TestSearchAllPages(t *testing.T) {
	c, calls := fake(t, 7, 3)
	svc := entity.New[artifact](c, core.ContextPath("p1", "artifacts"))
	all, err := svc.SearchAll(context.Background(), nil)
	if err != nil || len(all) != 7 || all[6].ID != "a6" {
		t.Fatalf("search all: %d items, %v", len(all), err)
	}
	if len(*calls) != 3 {
		t.Errorf("expected 3 page requests, got %d", len(*calls))
	}
	for i, cl := range *calls {
		if i > 0 && cl.Query.Get("page") != strconv.Itoa(i) {
			t.Errorf("request %d asked page %q", i, cl.Query.Get("page"))
		}
	}
}

func TestVersionable(t *testing.T) {
	c, calls := fake(t, 2, 25)
	ctx := context.Background()
	svc := entity.NewVersionable[artifact](c, core.ContextPath("p1", "artifacts"))

	if _, err := svc.Search(ctx, nil, core.Pageable{}); err != nil {
		t.Fatal(err)
	}
	if v := last(calls).Query.Get("versions"); v != "all" {
		t.Errorf("search versions=%q", v)
	}
	if _, err := svc.SearchLatest(ctx, nil, core.Pageable{}); err != nil {
		t.Fatal(err)
	}
	if v := last(calls).Query.Get("versions"); v != "latest" {
		t.Errorf("search latest versions=%q", v)
	}
	if _, err := svc.SearchAll(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if v := last(calls).Query.Get("versions"); v != "all" {
		t.Errorf("search all versions=%q", v)
	}

	all, err := svc.FindAll(ctx, "art")
	if err != nil || len(all) != 2 {
		t.Fatalf("find all %d %v", len(all), err)
	}
	if q := last(calls).Query; q.Get("name") != "art" || q.Get("versions") != "all" {
		t.Errorf("find all sent %v", q)
	}

	a, err := svc.GetLatestByName(ctx, "art")
	if err != nil || a.ID != "a0" {
		t.Fatalf("latest %+v %v", a, err)
	}
	if q := last(calls).Query; q.Get("name") != "art" || q.Get("versions") != "latest" || q.Get("size") != "1" {
		t.Errorf("latest sent %v", q)
	}

	if err := svc.DeleteAll(ctx, "art"); err != nil {
		t.Fatal(err)
	}
	if got := last(calls); got.Method != "DELETE" || got.Path != "/api/v1/-/p1/artifacts" || got.Query.Get("name") != "art" {
		t.Errorf("delete all sent %+v", got)
	}
}

func TestGetLatestByNameNotFound(t *testing.T) {
	c, _ := fake(t, 0, 25)
	svc := entity.NewVersionable[artifact](c, core.ContextPath("p1", "artifacts"))
	_, err := svc.GetLatestByName(context.Background(), "missing")
	if !core.IsNotFound(err) {
		t.Errorf("expected not found, got %v", err)
	}
}
