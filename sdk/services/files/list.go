// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package files

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// List describes the files at an s3 path, as Core's files store does: for a folder, every file
// under it, with Path relative to the folder; for a single file, its details (content type, hash
// and user metadata included). A missing file or an empty folder returns no files and no error.
func (s *Service) List(ctx context.Context, p string) ([]FileInfo, error) {
	pp, err := ParsePath(p)
	if err != nil {
		return nil, err
	}
	if pp.Scheme != "s3" {
		return nil, fmt.Errorf("files: list supports only s3 paths, got %s", pp)
	}
	if pp.IsFolder() {
		return s.listFolder(ctx, pp)
	}
	fi, err := s.head(ctx, pp)
	if err != nil || fi == nil {
		return nil, err
	}
	return []FileInfo{*fi}, nil
}

func (s *Service) listFolder(ctx context.Context, pp Path) ([]FileInfo, error) {
	var out []FileInfo
	pager := s3.NewListObjectsV2Paginator(s.s3, &s3.ListObjectsV2Input{
		Bucket: aws.String(pp.Bucket),
		Prefix: aws.String(pp.Key),
	})
	for pager.HasMorePages() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("files: list %s: %w", pp, err)
		}
		for _, o := range page.Contents {
			key := aws.ToString(o.Key)
			// Skip folder placeholders.
			if strings.HasSuffix(key, "/") {
				continue
			}
			fi := FileInfo{
				Path: strings.TrimPrefix(key, pp.Key),
				Name: path.Base(key),
				Size: aws.ToInt64(o.Size),
			}
			if o.LastModified != nil {
				fi.LastModified = o.LastModified.UTC()
			}
			if etag := aws.ToString(o.ETag); etag != "" {
				fi.Hash = "ETAG:" + etag
			}
			out = append(out, fi)
		}
	}
	return out, nil
}

// head returns the details of a single file, nil when it does not exist.
func (s *Service) head(ctx context.Context, pp Path) (*FileInfo, error) {
	h, err := s.s3.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(pp.Bucket),
		Key:    aws.String(pp.Key),
	})
	if err != nil {
		var re *smithyhttp.ResponseError
		if errors.As(err, &re) && re.HTTPStatusCode() == http.StatusNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("files: stat %s: %w", pp, err)
	}
	fi := &FileInfo{
		Name:        pp.Name(),
		ContentType: aws.ToString(h.ContentType),
		Size:        aws.ToInt64(h.ContentLength),
	}
	if h.LastModified != nil {
		fi.LastModified = h.LastModified.UTC()
	}
	if v := aws.ToString(h.ChecksumSHA256); v != "" {
		fi.Hash = "sha256:" + v
	} else if v := aws.ToString(h.ETag); v != "" {
		fi.Hash = "ETAG:" + v
	}
	if len(h.Metadata) > 0 {
		fi.Metadata = make(map[string]any, len(h.Metadata))
		for k, v := range h.Metadata {
			fi.Metadata["Metadata."+k] = v
		}
	}
	return fi, nil
}
