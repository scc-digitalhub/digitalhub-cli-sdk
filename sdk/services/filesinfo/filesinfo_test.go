// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package filesinfo_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/filesinfo"
)

// ListAll follows Core's page numbers (files from the status) and continuation tokens (files
// listed from the store).
func TestListAll(t *testing.T) {
	for name, c := range map[string]struct {
		pages map[string]string // query -> body
		want  []string          // queries asked, in order
	}{
		"pages": {
			pages: map[string]string{
				"":       `{"content":[{"path":"a"}],"number":0,"last":false}`,
				"page=1": `{"content":[{"path":"b"}],"number":1,"last":true}`,
			},
			want: []string{"", "page=1"},
		},
		"tokens": {
			pages: map[string]string{
				"":         `{"content":[{"path":"a"}],"number":0,"last":false,"nextToken":"t1"}`,
				"token=t1": `{"content":[{"path":"b"}],"number":0,"last":true}`,
			},
			want: []string{"", "token=t1"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var asked []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.EscapedPath() != "/api/v1/-/p1/artifacts/a1/files/info" {
					t.Errorf("path %s", r.URL.EscapedPath())
				}
				asked = append(asked, r.URL.RawQuery)
				_, _ = io.WriteString(w, c.pages[r.URL.RawQuery])
			}))
			defer srv.Close()
			cl, _ := core.New(core.Config{Endpoint: srv.URL})

			files, err := filesinfo.New(cl, core.ContextPath("p1", "artifacts")).ListAll(context.Background(), "a1")
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != 2 || files[0].Path != "a" || files[1].Path != "b" {
				t.Errorf("files %+v", files)
			}
			if len(asked) != len(c.want) || asked[0] != c.want[0] || asked[1] != c.want[1] {
				t.Errorf("asked %q, want %q", asked, c.want)
			}
		})
	}
}
