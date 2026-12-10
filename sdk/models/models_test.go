// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package models_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/models"
)

// artifact is composed as Core's Artifact: BaseDTO, MetadataDTO, SpecDTO, StatusDTO, ExtensibleDTO.
type artifact struct {
	models.Base
	models.Metadata   `json:"metadata,omitempty"`
	models.Spec       `json:"spec,omitempty"`
	models.Status     `json:"status,omitempty"`
	models.Extensions `json:"extensions,omitempty"`
}

// task is composed as Core's Task: BaseDTO, SpecDTO.
type task struct {
	models.Base
	models.Spec `json:"spec,omitempty"`
}

var (
	_ models.WithBase       = artifact{}
	_ models.WithMetadata   = artifact{}
	_ models.WithSpec       = artifact{}
	_ models.WithStatus     = artifact{}
	_ models.WithExtensions = artifact{}
	_ models.WithBase       = task{}
	_ models.WithSpec       = task{}
)

func TestArtifactRoundTrip(t *testing.T) {
	in := `{"id":"a1","name":"art","kind":"artifact","project":"p1","key":"store://p1/artifact/artifact/art:a1","user":"me",` +
		`"metadata":{"description":"d","labels":["x"],"created":"2026-01-02T03:04:05.123Z","created_by":"me","version":"a1","custom":{"k":1}},` +
		`"spec":{"path":"s3://b/k/"},"status":{"state":"READY","files":[{"path":"f.csv"}]},"extensions":[{"kind":"ext"}]}`
	var a artifact
	if err := json.Unmarshal([]byte(in), &a); err != nil {
		t.Fatal(err)
	}
	if a.GetID() != "a1" || a.GetProject() != "p1" || a.Spec["path"] != "s3://b/k/" || a.State() != models.StateReady {
		t.Errorf("decoded %+v", a)
	}
	if len(a.GetExtensions()) != 1 || a.GetMetadata()["custom"] == nil {
		t.Errorf("extensions or nested metadata lost: %+v", a)
	}

	out, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var want, got map[string]any
	_ = json.Unmarshal([]byte(in), &want)
	_ = json.Unmarshal(out, &got)
	wb, _ := json.Marshal(want)
	gb, _ := json.Marshal(got)
	if string(wb) != string(gb) {
		t.Errorf("round trip changed the document:\n in: %s\nout: %s", wb, gb)
	}

	bm, err := models.BaseMetadataFrom(a.Metadata)
	if err != nil || bm.Description != "d" || len(bm.Labels) != 1 || bm.Created == nil ||
		!bm.Created.Equal(time.Date(2026, 1, 2, 3, 4, 5, 123e6, time.UTC)) {
		t.Errorf("base metadata %+v %v", bm, err)
	}
	am, _ := models.AuditMetadataFrom(a.Metadata)
	vm, _ := models.VersioningMetadataFrom(a.Metadata)
	if am.CreatedBy != "me" || vm.Version != "a1" {
		t.Errorf("audit %+v versioning %+v", am, vm)
	}
}

func TestOmittedParts(t *testing.T) {
	// A patch carries Base and only the parts that change: nil maps are left out.
	p := artifact{Base: models.Base{Name: "art", Kind: "artifact", Project: "p1"}, Status: models.Status{"state": "READY"}}
	out, _ := json.Marshal(p)
	if string(out) != `{"name":"art","kind":"artifact","project":"p1","status":{"state":"READY"}}` {
		t.Errorf("patch body %s", out)
	}

	tk := task{Base: models.Base{Name: "t", Kind: "python+job"}, Spec: models.Spec{"function": "python://p1/fn:abc"}}
	out, _ = json.Marshal(tk)
	if string(out) != `{"name":"t","kind":"python+job","spec":{"function":"python://p1/fn:abc"}}` {
		t.Errorf("task body %s", out)
	}
}

func TestUnknownTopLevelFieldsAreDropped(t *testing.T) {
	// Documented behaviour, as Core's DTO classes.
	var tk task
	_ = json.Unmarshal([]byte(`{"name":"t","kind":"k","status":{"state":"READY"}}`), &tk)
	out, _ := json.Marshal(tk)
	if string(out) != `{"name":"t","kind":"k"}` {
		t.Errorf("task body %s", out)
	}
}
