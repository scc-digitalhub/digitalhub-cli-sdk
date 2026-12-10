// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package files reads and writes the files of DigitalHub stores directly: S3 with credentials,
// and plain HTTP(S) downloads. It does not use Core's presigned URLs, and knows no entity: callers
// decide the paths (usually an entity's spec.path) and what to do with the returned FileInfo.
package files

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// DefaultRegion is the region used when Config.Region is empty.
const DefaultRegion = "us-east-1"

// Config holds the store credentials. The caller provides every value: the SDK reads nothing from
// the environment or the AWS shared files.
type Config struct {
	AccessKey    string
	SecretKey    string
	SessionToken string
	// Region is the S3 region; DefaultRegion when empty (S3-compatible stores usually ignore it).
	Region string
	// Endpoint is the URL of an S3-compatible store (e.g. MinIO); AWS when empty. A custom
	// endpoint uses path-style addressing.
	Endpoint string
	// HTTPClient is used for HTTP(S) downloads and S3 requests; http.DefaultClient when nil.
	HTTPClient *http.Client
}

// Service transfers files between the local filesystem and the stores.
type Service struct {
	s3   *s3.Client
	http *http.Client
}

// New returns a Service for cfg. The SDK uses only what cfg holds: it reads no environment
// variable, AWS profile or shared config file. Without an access key, S3 requests are anonymous.
func New(_ context.Context, cfg Config) (*Service, error) {
	hc := cfg.HTTPClient
	if hc == nil {
		hc = http.DefaultClient
	}
	var creds aws.CredentialsProvider = aws.AnonymousCredentials{}
	if cfg.AccessKey != "" {
		creds = aws.NewCredentialsCache(
			credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, cfg.SessionToken))
	}
	region := cfg.Region
	if region == "" {
		region = DefaultRegion
	}
	opts := s3.Options{
		Region:      region,
		Credentials: creds,
		HTTPClient:  hc,
	}
	if cfg.Endpoint != "" {
		opts.BaseEndpoint = aws.String(cfg.Endpoint)
		opts.UsePathStyle = true
	}
	return &Service{s3: s3.New(opts), http: hc}, nil
}

// Path is a parsed store path: s3://bucket/key or http(s)://host/path.
type Path struct {
	Scheme string
	// Bucket is the S3 bucket, or the host of an HTTP(S) URL.
	Bucket string
	// Key is the S3 key, or the path of an HTTP(S) URL, without the leading slash.
	Key string

	raw string
}

// ParsePath parses a store path. Supported schemes: s3, http, https.
func ParsePath(s string) (Path, error) {
	u, err := url.Parse(s)
	if err != nil {
		return Path{}, fmt.Errorf("files: invalid path %q: %w", s, err)
	}
	switch u.Scheme {
	case "s3", "http", "https":
	case "":
		return Path{}, fmt.Errorf("files: invalid path %q: a scheme is required (s3, http, https)", s)
	default:
		return Path{}, fmt.Errorf("files: unsupported scheme %q in %q", u.Scheme, s)
	}
	if u.Host == "" {
		return Path{}, fmt.Errorf("files: invalid path %q: missing bucket or host", s)
	}
	return Path{Scheme: u.Scheme, Bucket: u.Host, Key: strings.TrimPrefix(u.Path, "/"), raw: s}, nil
}

// IsFolder reports whether p is a folder: an empty key or one ending with "/".
func (p Path) IsFolder() bool {
	return p.Key == "" || strings.HasSuffix(p.Key, "/")
}

// Name returns the last element of the key.
func (p Path) Name() string {
	return path.Base(strings.TrimSuffix(p.Key, "/"))
}

// String returns the path as it was parsed.
func (p Path) String() string {
	if p.raw != "" {
		return p.raw
	}
	return p.Scheme + "://" + p.Bucket + "/" + p.Key
}

// FileInfo describes a file in a store (Core: files.models.FileInfo). In a folder, Path is
// relative to the folder; a single file has no Path. Metadata is flattened into the top level
// in JSON, as Core does.
type FileInfo struct {
	Path         string
	Name         string
	ContentType  string
	Size         int64
	LastModified time.Time
	Hash         string
	Metadata     map[string]any
}

var fileInfoFields = []string{"path", "name", "content_type", "size", "last_modified", "hash"}

// MarshalJSON writes f as Core does: unset fields omitted, metadata entries at the top level.
func (f FileInfo) MarshalJSON() ([]byte, error) {
	m := make(map[string]any, len(f.Metadata)+len(fileInfoFields))
	for k, v := range f.Metadata {
		m[k] = v
	}
	set := func(k string, v any, ok bool) {
		if ok {
			m[k] = v
		} else {
			delete(m, k)
		}
	}
	set("path", f.Path, f.Path != "")
	set("name", f.Name, f.Name != "")
	set("content_type", f.ContentType, f.ContentType != "")
	set("size", f.Size, true)
	set("last_modified", f.LastModified.UTC().Format(time.RFC3339), !f.LastModified.IsZero())
	set("hash", f.Hash, f.Hash != "")
	return json.Marshal(m)
}

// UnmarshalJSON reads f as Core writes it. last_modified may be an ISO-8601 or RFC 1123 string,
// or epoch milliseconds; unknown fields go to Metadata.
func (f *FileInfo) UnmarshalJSON(data []byte) error {
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	*f = FileInfo{}
	f.Path, _ = m["path"].(string)
	f.Name, _ = m["name"].(string)
	f.ContentType, _ = m["content_type"].(string)
	f.Hash, _ = m["hash"].(string)
	if v, ok := m["size"].(float64); ok {
		f.Size = int64(v)
	}
	switch v := m["last_modified"].(type) {
	case float64:
		f.LastModified = time.UnixMilli(int64(v)).UTC()
	case string:
		for _, layout := range []string{time.RFC3339Nano, time.RFC1123, time.RFC1123Z, "2006-01-02T15:04:05.000-0700"} {
			if t, err := time.Parse(layout, v); err == nil {
				f.LastModified = t.UTC()
				break
			}
		}
	}
	for _, k := range fileInfoFields {
		delete(m, k)
	}
	if len(m) > 0 {
		f.Metadata = m
	}
	return nil
}

// ErrExists is matched (errors.Is) by an *ExistsError.
var ErrExists = errors.New("files already exist")

// ExistsError reports the files a transfer would overwrite without Options.Overwrite.
type ExistsError struct {
	// Target is the destination: a store path or a local path.
	Target string
	// Names are the existing files, relative to Target when it is a folder.
	Names []string
}

func (e *ExistsError) Error() string {
	const limit = 10
	listed, more := e.Names, ""
	if len(listed) > limit {
		listed = listed[:limit]
		more = fmt.Sprintf(" and %d more", len(e.Names)-limit)
	}
	return fmt.Sprintf("%d files already exist in %s: %s%s", len(e.Names), e.Target, strings.Join(listed, ", "), more)
}

func (e *ExistsError) Is(target error) bool { return target == ErrExists }

// Progress reports a transfer. Events are throttled; the last event of each file has FileDone set.
type Progress struct {
	// Name is the file being transferred: its path relative to the folder, or its name.
	Name string
	// Index is the 1-based index of the file, Count the number of files.
	Index, Count int
	// Bytes and Size are the bytes transferred and the size of the file; Size is -1 when unknown.
	Bytes, Size int64
	// TotalBytes and TotalSize are the same across all files; TotalSize is -1 when unknown.
	TotalBytes, TotalSize int64
	// FileDone is set on the last event of a file.
	FileDone bool
}

// Options tunes a transfer.
type Options struct {
	// Overwrite allows replacing existing files; without it the transfer fails with an
	// *ExistsError before writing anything.
	Overwrite bool
	// Progress, when set, receives progress events.
	Progress func(Progress)
}
