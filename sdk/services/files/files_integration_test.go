// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package files

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Run against an S3-compatible store, e.g. MinIO:
//
//	DH_TEST_S3_ENDPOINT=http://localhost:9000 DH_TEST_S3_ACCESS_KEY=minioadmin \
//	DH_TEST_S3_SECRET_KEY=minioadmin go test -tags integration ./sdk/services/files/
func integrationService(t *testing.T) (*Service, string) {
	t.Helper()
	endpoint := os.Getenv("DH_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("DH_TEST_S3_ENDPOINT not set")
	}
	bucket := os.Getenv("DH_TEST_S3_BUCKET")
	if bucket == "" {
		bucket = "dh-sdk-test"
	}
	ctx := context.Background()
	s, err := New(ctx, Config{
		AccessKey: os.Getenv("DH_TEST_S3_ACCESS_KEY"),
		SecretKey: os.Getenv("DH_TEST_S3_SECRET_KEY"),
		Region:    "us-east-1",
		Endpoint:  endpoint,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.s3.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(bucket)}); err != nil {
		if _, err := s.s3.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(bucket)}); err != nil {
			t.Fatalf("create bucket: %v", err)
		}
	}
	return s, "s3://" + bucket + "/" + strings.ReplaceAll(t.Name(), "/", "_") + "/"
}

func TestIntegrationFolderRoundTrip(t *testing.T) {
	s, root := integrationService(t)
	ctx := context.Background()
	src := t.TempDir()
	write(t, filepath.Join(src, "a.csv"), "1,2\n")
	write(t, filepath.Join(src, "sub", "b.json"), `{"k":1}`)

	var events []Progress
	opts := &Options{Progress: func(p Progress) { events = append(events, p) }}
	infos, err := s.Upload(ctx, src, root+"art/", opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 2 || infos[0].Path != "a.csv" || infos[0].ContentType != "text/csv; charset=utf-8" ||
		infos[1].Path != "sub/b.json" || !strings.HasPrefix(infos[0].Hash, "ETAG:") {
		t.Errorf("upload infos %+v", infos)
	}
	end := events[len(events)-1]
	if !end.FileDone || end.Index != 2 || end.TotalBytes != 11 || end.TotalSize != 11 {
		t.Errorf("last progress %+v", end)
	}

	listed, err := s.List(ctx, root+"art/")
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range listed {
		paths = append(paths, f.Path)
	}
	sort.Strings(paths)
	if strings.Join(paths, ",") != "a.csv,sub/b.json" {
		t.Errorf("listed %v", paths)
	}

	// Again, without and with Overwrite.
	_, err = s.Upload(ctx, src, root+"art/", nil)
	var ee *ExistsError
	if !errors.As(err, &ee) || len(ee.Names) != 2 {
		t.Errorf("expected ExistsError for 2 files, got %v", err)
	}
	if _, err := s.Upload(ctx, src, root+"art/", &Options{Overwrite: true}); err != nil {
		t.Errorf("overwrite: %v", err)
	}

	dst := t.TempDir()
	got, err := s.Download(ctx, root+"art/", dst, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Errorf("downloaded %v", got)
	}
	for rel, want := range map[string]string{"a.csv": "1,2\n", "sub/b.json": `{"k":1}`} {
		if b, _ := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rel))); string(b) != want {
			t.Errorf("%s: %q", rel, b)
		}
	}
	if _, err := s.Download(ctx, root+"art/", dst, nil); !errors.Is(err, ErrExists) {
		t.Errorf("expected ErrExists, got %v", err)
	}
}

func TestIntegrationSingleFile(t *testing.T) {
	s, root := integrationService(t)
	ctx := context.Background()
	src := filepath.Join(t.TempDir(), "model.bin")
	write(t, src, "weights")

	infos, err := s.Upload(ctx, src, root+"m/model-v1.bin", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 1 || infos[0].Path != "" || infos[0].Name != "model.bin" || infos[0].Size != 7 {
		t.Errorf("upload %+v", infos)
	}

	listed, err := s.List(ctx, root+"m/model-v1.bin")
	if err != nil || len(listed) != 1 || listed[0].Path != "" || listed[0].Name != "model-v1.bin" ||
		listed[0].Size != 7 || listed[0].ContentType == "" || listed[0].Hash == "" {
		t.Errorf("list file %+v %v", listed, err)
	}
	missing, err := s.List(ctx, root+"m/missing.bin")
	if err != nil || len(missing) != 0 {
		t.Errorf("list missing %+v %v", missing, err)
	}

	dst := t.TempDir()
	got, err := s.Download(ctx, root+"m/model-v1.bin", dst, nil)
	if err != nil || len(got) != 1 || got[0] != filepath.Join(dst, "model-v1.bin") {
		t.Fatalf("download %v %v", got, err)
	}
	if b, _ := os.ReadFile(got[0]); string(b) != "weights" {
		t.Errorf("content %q", b)
	}
	if _, err := s.Download(ctx, root+"m/missing.bin", dst, nil); err == nil {
		t.Error("downloading a missing file must fail")
	}
}

func TestIntegrationMultipart(t *testing.T) {
	if os.Getenv("DH_TEST_S3_LARGE") == "" {
		t.Skip("DH_TEST_S3_LARGE not set")
	}
	s, root := integrationService(t)
	ctx := context.Background()
	src := filepath.Join(t.TempDir(), "big.bin")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	size := int64(multipartThreshold + 5*1024*1024)
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	f.Close()

	var maxBytes int64
	var end Progress
	opts := &Options{Progress: func(p Progress) {
		if p.Bytes > maxBytes {
			maxBytes = p.Bytes
		}
		end = p
	}}
	infos, err := s.Upload(ctx, src, root, opts)
	if err != nil {
		t.Fatal(err)
	}
	if infos[0].Size != size || !end.FileDone || end.Bytes != size || maxBytes > size {
		t.Errorf("info %+v, last progress %+v, max bytes %d", infos[0], end, maxBytes)
	}
	listed, err := s.List(ctx, root+"big.bin")
	if err != nil || len(listed) != 1 || listed[0].Size != size {
		t.Errorf("listed %+v %v", listed, err)
	}
}
