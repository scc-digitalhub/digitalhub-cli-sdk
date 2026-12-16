// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package metrics_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/core"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/metrics"
)

// Every shape of Core's NumberOrNumberArray, as in Core's NumberOrNumberArrayTest.
const body = `{"a":1.5,"b":[1,2.5],"c":{"_time":1,"step":100,"value":3},"d":[{"_time":1,"value":4}],"e":[]}`

func TestGet(t *testing.T) {
	var path, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.EscapedPath(), r.URL.RawQuery
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	c, _ := core.New(core.Config{Endpoint: srv.URL})

	step := int64(10)
	m, err := metrics.New(c, core.ContextPath("p1", "runs")).Get(context.Background(), "r1", &metrics.Query{
		Names: []string{"loss", "acc*"}, From: time.UnixMilli(5), StepFrom: &step, Limit: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if path != "/api/v1/-/p1/runs/r1/metrics" || query != "from=5&limit=2&name=loss&name=acc%2A&stepFrom=10" {
		t.Errorf("request %s?%s", path, query)
	}
	if *m["a"].Number != 1.5 || len(m["b"].Numbers) != 2 || m["c"].Point.Value != 3 || *m["c"].Point.Step != 100 ||
		m["d"].Points[0].Value != 4 || m["d"].Points[0].Step != nil || m["e"].Numbers == nil {
		t.Errorf("decoded %+v", m)
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"a":1.5,"b":[1,2.5],"c":{"_time":1,"step":100,"value":3},"d":[{"_time":1,"value":4}],"e":[]}`; string(out) != want {
		t.Errorf("encoded %s, want %s", out, want)
	}
}
