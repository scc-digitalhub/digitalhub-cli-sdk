// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package files

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestParsePath(t *testing.T) {
	p, err := ParsePath("s3://bucket/a/b/")
	if err != nil || p.Scheme != "s3" || p.Bucket != "bucket" || p.Key != "a/b/" || !p.IsFolder() || p.Name() != "b" {
		t.Errorf("folder %+v %v", p, err)
	}
	p, _ = ParsePath("s3://bucket/a/f.csv")
	if p.IsFolder() || p.Name() != "f.csv" || p.String() != "s3://bucket/a/f.csv" {
		t.Errorf("file %+v", p)
	}
	p, _ = ParsePath("s3://bucket")
	if !p.IsFolder() || p.Key != "" {
		t.Errorf("bucket root %+v", p)
	}
	p, _ = ParsePath("https://host/x/data.parquet?sig=1")
	if p.Scheme != "https" || p.Name() != "data.parquet" || p.String() != "https://host/x/data.parquet?sig=1" {
		t.Errorf("https %+v", p)
	}
	for _, bad := range []string{"local/path", "/abs/path", "ftp://h/x", "s3:///key"} {
		if _, err := ParsePath(bad); err == nil {
			t.Errorf("ParsePath(%q): expected an error", bad)
		}
	}
}

func TestFileInfoJSON(t *testing.T) {
	fi := FileInfo{
		Path: "d/f.csv", Name: "f.csv", ContentType: "text/csv", Size: 3,
		LastModified: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Hash: `ETAG:"abc"`,
		Metadata: map[string]any{"Metadata.k": "v"},
	}
	b, err := json.Marshal(fi)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"Metadata.k":"v","content_type":"text/csv","hash":"ETAG:\"abc\"","last_modified":"2026-01-02T03:04:05Z","name":"f.csv","path":"d/f.csv","size":3}`
	if string(b) != want {
		t.Errorf("marshal\n got %s\nwant %s", b, want)
	}
	var back FileInfo
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.Path != fi.Path || !back.LastModified.Equal(fi.LastModified) || back.Metadata["Metadata.k"] != "v" || back.Hash != fi.Hash {
		t.Errorf("round trip %+v", back)
	}

	// A single file has no path; status.files written by older clients use RFC 1123 dates.
	b, _ = json.Marshal(FileInfo{Name: "f", Size: 0})
	if string(b) != `{"name":"f","size":0}` {
		t.Errorf("single file %s", b)
	}
	for _, s := range []string{`"Fri, 02 Jan 2026 03:04:05 UTC"`, `"2026-01-02T03:04:05.000+00:00"`, `"2026-01-02T03:04:05.000+0000"`, `1767323045000`} {
		var f FileInfo
		if err := json.Unmarshal([]byte(`{"last_modified":`+s+`}`), &f); err != nil || !f.LastModified.Equal(fi.LastModified) {
			t.Errorf("last_modified %s parsed as %v (%v)", s, f.LastModified, err)
		}
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPlanUpload(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "data", "a.csv"), "1,2")
	write(t, filepath.Join(dir, "data", "sub", "b.json"), "{}")
	if err := os.Symlink(filepath.Join(dir, "data", "sub"), filepath.Join(dir, "data", "link")); err != nil {
		t.Fatal(err)
	}

	folder, _ := ParsePath("s3://b/p/art/")
	file, _ := ParsePath("s3://b/p/art/x.csv")

	plan, total, err := planUpload(filepath.Join(dir, "data"), folder)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, u := range plan {
		keys = append(keys, u.key+"|"+u.rel)
	}
	sort.Strings(keys)
	if strings.Join(keys, " ") != "p/art/a.csv|a.csv p/art/sub/b.json|sub/b.json" || total != 5 {
		t.Errorf("folder plan %v total %d (the symbolic link must be skipped)", keys, total)
	}

	plan, _, _ = planUpload(filepath.Join(dir, "data", "a.csv"), folder)
	if len(plan) != 1 || plan[0].key != "p/art/a.csv" || plan[0].rel != "a.csv" {
		t.Errorf("file into folder %+v", plan)
	}
	plan, _, _ = planUpload(filepath.Join(dir, "data", "a.csv"), file)
	if len(plan) != 1 || plan[0].key != "p/art/x.csv" || plan[0].rel != "" {
		t.Errorf("file to file %+v", plan)
	}

	if _, _, err := planUpload(filepath.Join(dir, "data"), file); err == nil {
		t.Error("a folder into a file destination must fail")
	}
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := planUpload(filepath.Join(dir, "empty"), folder); err == nil {
		t.Error("an empty folder must fail")
	}
	if _, _, err := planUpload(filepath.Join(dir, "missing"), folder); err == nil {
		t.Error("a missing file must fail")
	}
}

func TestUploadRejectsNonS3(t *testing.T) {
	s, err := New(context.Background(), Config{Region: "us-east-1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Upload(context.Background(), t.TempDir(), "https://h/x/", nil); err == nil {
		t.Error("upload to https must fail")
	}
	if _, err := s.List(context.Background(), "https://h/x/"); err == nil {
		t.Error("list of https must fail")
	}
}

func TestDownloadHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing.csv" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, "hello")
	}))
	defer srv.Close()
	ctx := context.Background()
	s, err := New(ctx, Config{Region: "us-east-1"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()

	var events []Progress
	opts := &Options{Progress: func(p Progress) { events = append(events, p) }}
	got, err := s.Download(ctx, srv.URL+"/x/data.csv?sig=1", dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "data.csv")
	if len(got) != 1 || got[0] != target {
		t.Fatalf("downloaded %v", got)
	}
	if b, _ := os.ReadFile(target); string(b) != "hello" {
		t.Errorf("content %q", b)
	}
	if st, _ := os.Stat(target); st.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", st.Mode())
	}
	end := events[len(events)-1]
	if !end.FileDone || end.Bytes != 5 || end.Size != 5 || end.TotalBytes != 5 || end.Index != 1 || end.Count != 1 {
		t.Errorf("last progress %+v", end)
	}

	// Existing target without Overwrite.
	_, err = s.Download(ctx, srv.URL+"/x/data.csv", target, nil)
	var ee *ExistsError
	if !errors.Is(err, ErrExists) || !errors.As(err, &ee) || ee.Names[0] != "data.csv" {
		t.Errorf("expected ExistsError, got %v", err)
	}
	// To an explicit file name, creating parent folders.
	other := filepath.Join(dir, "new", "renamed.csv")
	if _, err := s.Download(ctx, srv.URL+"/x/data.csv", other, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(other); string(b) != "hello" {
		t.Errorf("content %q", b)
	}
	// A failed download leaves nothing behind.
	if _, err := s.Download(ctx, srv.URL+"/missing.csv", dir, nil); err == nil {
		t.Error("404 must fail")
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") || e.Name() == "missing.csv" {
			t.Errorf("left %s behind", e.Name())
		}
	}
}

// The SDK uses only the Config it is given: AWS settings in the environment are ignored.
func TestNewIgnoresEnvironment(t *testing.T) {
	var auth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = append(auth, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/xml")
		_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><Name>b</Name><IsTruncated>false</IsTruncated></ListBucketResult>`)
	}))
	defer srv.Close()
	t.Setenv("AWS_ACCESS_KEY_ID", "ENVKEY")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "envsecret")
	t.Setenv("AWS_ENDPOINT_URL", "http://127.0.0.1:1")
	t.Setenv("AWS_ENDPOINT_URL_S3", "http://127.0.0.1:1")
	t.Setenv("AWS_REGION", "eu-south-1")
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "missing"))
	ctx := context.Background()

	// No credentials in Config: anonymous, even with keys in the environment.
	s, err := New(ctx, Config{Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(ctx, "s3://b/p/"); err != nil {
		t.Fatalf("list on the configured endpoint: %v", err)
	}
	if auth[0] != "" {
		t.Errorf("anonymous request sent %q", auth[0])
	}

	// Credentials from Config, signed for DefaultRegion.
	s, _ = New(ctx, Config{Endpoint: srv.URL, AccessKey: "CFGKEY", SecretKey: "cfgsecret"})
	if _, err := s.List(ctx, "s3://b/p/"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(auth[1], "Credential=CFGKEY/") || !strings.Contains(auth[1], "/us-east-1/s3/") {
		t.Errorf("signed with %q", auth[1])
	}
}
