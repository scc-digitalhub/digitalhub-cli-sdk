// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package files

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// multipartThreshold is the size above which files are uploaded in parts.
const multipartThreshold = 100 * 1024 * 1024

// upload is one local file to write to a key.
type upload struct {
	local string
	key   string
	rel   string // FileInfo.Path: relative to the destination folder, empty for a single file
	size  int64
}

// Upload writes the local file or folder at local to the s3 path dst and returns the FileInfo of
// every file written, as Core's files store would describe them.
//
//   - a folder goes into a folder dst (ending with "/"): every file keeps its relative path, and
//     symbolic links are skipped;
//   - a file goes into a folder dst under its own name, or to a file dst under that key.
//
// Without opts.Overwrite, Upload fails with an *ExistsError before writing when any target exists.
func (s *Service) Upload(ctx context.Context, local, dst string, opts *Options) ([]FileInfo, error) {
	if opts == nil {
		opts = &Options{}
	}
	pp, err := ParsePath(dst)
	if err != nil {
		return nil, err
	}
	if pp.Scheme != "s3" {
		return nil, fmt.Errorf("files: upload supports only s3 paths, got %s", pp)
	}
	plan, total, err := planUpload(local, pp)
	if err != nil {
		return nil, err
	}

	if !opts.Overwrite {
		if err := s.checkExisting(ctx, pp, plan); err != nil {
			return nil, err
		}
	}

	t := newTracker(opts.Progress, len(plan), total)
	out := make([]FileInfo, 0, len(plan))
	for i, u := range plan {
		name := u.rel
		if name == "" {
			name = filepath.Base(u.local)
		}
		t.start(i+1, name, u.size)
		fi, err := s.uploadFile(ctx, pp.Bucket, u, t)
		if err != nil {
			return out, err
		}
		t.done()
		out = append(out, fi)
	}
	return out, nil
}

// planUpload lists the files to write for local into dst, with their total size.
func planUpload(local string, dst Path) ([]upload, int64, error) {
	st, err := os.Stat(local)
	if err != nil {
		return nil, 0, fmt.Errorf("files: %w", err)
	}
	if !st.IsDir() {
		u := upload{local: local, key: dst.Key, size: st.Size()}
		if dst.IsFolder() {
			u.rel = filepath.Base(local)
			u.key = dst.Key + u.rel
		}
		return []upload{u}, st.Size(), nil
	}
	if !dst.IsFolder() {
		return nil, 0, fmt.Errorf("files: cannot upload folder %s to %s: the destination is a file, not a folder", local, dst)
	}

	var plan []upload
	var total int64
	err = filepath.WalkDir(local, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Only regular files: folders are walked, symbolic links and special files skipped.
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(local, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		plan = append(plan, upload{local: p, key: dst.Key + rel, rel: rel, size: info.Size()})
		total += info.Size()
		return nil
	})
	if err != nil {
		return nil, 0, fmt.Errorf("files: read folder %s: %w", local, err)
	}
	if len(plan) == 0 {
		return nil, 0, fmt.Errorf("files: folder %s has no files to upload", local)
	}
	return plan, total, nil
}

// checkExisting fails with an *ExistsError when a target of plan exists.
func (s *Service) checkExisting(ctx context.Context, dst Path, plan []upload) error {
	var names []string
	if dst.IsFolder() {
		existing, err := s.listFolder(ctx, dst)
		if err != nil {
			return err
		}
		present := make(map[string]bool, len(existing))
		for _, f := range existing {
			present[f.Path] = true
		}
		for _, u := range plan {
			if present[u.rel] {
				names = append(names, u.rel)
			}
		}
	} else {
		fi, err := s.head(ctx, dst)
		if err != nil {
			return err
		}
		if fi != nil {
			names = append(names, dst.Name())
		}
	}
	if len(names) > 0 {
		return &ExistsError{Target: dst.String(), Names: names}
	}
	return nil
}

func (s *Service) uploadFile(ctx context.Context, bucket string, u upload, t *tracker) (FileInfo, error) {
	f, err := os.Open(u.local)
	if err != nil {
		return FileInfo{}, fmt.Errorf("files: %w", err)
	}
	defer f.Close()

	contentType, err := detectContentType(f)
	if err != nil {
		return FileInfo{}, fmt.Errorf("files: read %s: %w", u.local, err)
	}

	body := &countingReader{r: f, t: t}
	var etag *string
	if u.size > multipartThreshold {
		res, err := manager.NewUploader(s.s3).Upload(ctx, &s3.PutObjectInput{
			Bucket:      aws.String(bucket),
			Key:         aws.String(u.key),
			Body:        body,
			ContentType: aws.String(contentType),
		})
		if err != nil {
			return FileInfo{}, fmt.Errorf("files: upload %s to s3://%s/%s: %w", u.local, bucket, u.key, err)
		}
		etag = res.ETag
	} else {
		res, err := s.s3.PutObject(ctx, &s3.PutObjectInput{
			Bucket:        aws.String(bucket),
			Key:           aws.String(u.key),
			Body:          body,
			ContentLength: aws.Int64(u.size),
			ContentType:   aws.String(contentType),
		})
		if err != nil {
			return FileInfo{}, fmt.Errorf("files: upload %s to s3://%s/%s: %w", u.local, bucket, u.key, err)
		}
		etag = res.ETag
	}

	fi := FileInfo{
		Path:         u.rel,
		Name:         filepath.Base(u.local),
		ContentType:  contentType,
		Size:         u.size,
		LastModified: time.Now().UTC().Truncate(time.Second),
	}
	if v := aws.ToString(etag); v != "" {
		fi.Hash = "ETAG:" + v
	}
	return fi, nil
}

// detectContentType returns the type for the file extension, or sniffs the first bytes. It leaves
// f at its start.
func detectContentType(f *os.File) (string, error) {
	if t := mime.TypeByExtension(filepath.Ext(f.Name())); t != "" {
		return t, nil
	}
	buf := make([]byte, 512)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return http.DetectContentType(buf[:n]), nil
}
