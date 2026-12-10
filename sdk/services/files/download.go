// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package files

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// download is one remote file to write to a local path.
type download struct {
	key   string // s3 key; unused for http(s)
	local string
	name  string // relative path in a folder, or the file name
	size  int64  // -1 when unknown
}

// Download writes the file or folder at the store path src to local and returns the local paths
// written.
//
//   - an s3 folder (ending with "/") is written into the local folder local, every file keeping
//     its relative path; keys that would escape local are rejected;
//   - a file (s3 or http/https) is written to local, or under its own name when local is an
//     existing folder or ends with a path separator.
//
// Missing parent folders are created. Without opts.Overwrite, Download fails with an
// *ExistsError before writing when any local file exists.
func (s *Service) Download(ctx context.Context, src, local string, opts *Options) ([]string, error) {
	if opts == nil {
		opts = &Options{}
	}
	pp, err := ParsePath(src)
	if err != nil {
		return nil, err
	}
	plan, err := s.planDownload(ctx, pp, local)
	if err != nil {
		return nil, err
	}

	if !opts.Overwrite {
		var names []string
		for _, d := range plan {
			if _, err := os.Stat(d.local); err == nil {
				names = append(names, d.name)
			}
		}
		if len(names) > 0 {
			return nil, &ExistsError{Target: local, Names: names}
		}
	}

	var total int64
	for _, d := range plan {
		if d.size < 0 {
			total = -1
			break
		}
		total += d.size
	}

	t := newTracker(opts.Progress, len(plan), total)
	out := make([]string, 0, len(plan))
	for i, d := range plan {
		t.start(i+1, d.name, d.size)
		if err := os.MkdirAll(filepath.Dir(d.local), 0o755); err != nil {
			return out, fmt.Errorf("files: %w", err)
		}
		if pp.Scheme == "s3" {
			err = s.downloadS3(ctx, pp.Bucket, d, t)
		} else {
			err = s.downloadHTTP(ctx, pp.String(), d, t)
		}
		if err != nil {
			return out, err
		}
		t.done()
		out = append(out, d.local)
	}
	return out, nil
}

func (s *Service) planDownload(ctx context.Context, pp Path, local string) ([]download, error) {
	if pp.Scheme == "s3" && pp.IsFolder() {
		files, err := s.listFolder(ctx, pp)
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			return nil, fmt.Errorf("files: %s has no files", pp)
		}
		plan := make([]download, 0, len(files))
		for _, f := range files {
			rel := filepath.FromSlash(f.Path)
			if !filepath.IsLocal(rel) {
				return nil, fmt.Errorf("files: %s contains %q, which is outside the folder", pp, f.Path)
			}
			plan = append(plan, download{key: pp.Key + f.Path, local: filepath.Join(local, rel), name: f.Path, size: f.Size})
		}
		return plan, nil
	}

	name := pp.Name()
	if name == "" || name == "." || name == "/" {
		return nil, fmt.Errorf("files: %s has no file name", pp)
	}
	target := local
	if strings.HasSuffix(local, string(os.PathSeparator)) || strings.HasSuffix(local, "/") {
		target = filepath.Join(local, name)
	} else if st, err := os.Stat(local); err == nil && st.IsDir() {
		target = filepath.Join(local, name)
	}
	d := download{key: pp.Key, local: target, name: name, size: -1}
	if pp.Scheme == "s3" {
		fi, err := s.head(ctx, pp)
		if err != nil {
			return nil, err
		}
		if fi == nil {
			return nil, fmt.Errorf("files: %s does not exist", pp)
		}
		d.size = fi.Size
	}
	return []download{d}, nil
}

func (s *Service) downloadS3(ctx context.Context, bucket string, d download, t *tracker) error {
	res, err := s.s3.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(d.key)})
	if err != nil {
		return fmt.Errorf("files: download s3://%s/%s: %w", bucket, d.key, err)
	}
	defer res.Body.Close()
	return writeFile(d.local, &countingReader{r: res.Body, t: t})
}

func (s *Service) downloadHTTP(ctx context.Context, url string, d download, t *tracker) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("files: %w", err)
	}
	res, err := s.http.Do(req)
	if err != nil {
		return fmt.Errorf("files: download %s: %w", url, err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("files: download %s: %s", url, res.Status)
	}
	if res.ContentLength >= 0 {
		t.cur.Size = res.ContentLength
		if t.count == 1 {
			t.totalSize = res.ContentLength
		}
	}
	return writeFile(d.local, &countingReader{r: res.Body, t: t})
}

// writeFile writes r to a temporary file next to target, then renames it, so a failed download
// leaves no partial file.
func writeFile(target string, r io.Reader) error {
	f, err := os.CreateTemp(filepath.Dir(target), "."+path.Base(filepath.ToSlash(target))+".*.part")
	if err != nil {
		return fmt.Errorf("files: %w", err)
	}
	tmp := f.Name()
	// CreateTemp makes the file private: give it the usual permissions.
	_ = f.Chmod(0o644)
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("files: write %s: %w", target, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("files: write %s: %w", target, err)
	}
	if err := os.Rename(tmp, target); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("files: write %s: %w", target, err)
	}
	return nil
}
