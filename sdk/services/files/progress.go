// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package files

import (
	"io"
	"time"
)

const progressInterval = 100 * time.Millisecond

// tracker counts the bytes of a transfer and emits throttled Progress events.
type tracker struct {
	fn         func(Progress)
	count      int
	totalSize  int64
	totalBytes int64
	last       time.Time

	cur Progress
}

func newTracker(fn func(Progress), count int, totalSize int64) *tracker {
	return &tracker{fn: fn, count: count, totalSize: totalSize}
}

// start begins file index (1-based) of size bytes (-1 when unknown).
func (t *tracker) start(index int, name string, size int64) {
	t.cur = Progress{Name: name, Index: index, Count: t.count, Size: size}
	t.emit(true)
}

// add counts n bytes of the current file; n may be negative when a retry rewinds the file.
func (t *tracker) add(n int64) {
	t.cur.Bytes += n
	t.totalBytes += n
	t.emit(false)
}

// done ends the current file.
func (t *tracker) done() {
	t.cur.FileDone = true
	t.emit(true)
}

func (t *tracker) emit(force bool) {
	if t.fn == nil {
		return
	}
	now := time.Now()
	if !force && now.Sub(t.last) < progressInterval {
		return
	}
	t.last = now
	p := t.cur
	p.TotalBytes = t.totalBytes
	p.TotalSize = t.totalSize
	t.fn(p)
}

// countingReader counts what is read from r. Seek is forwarded when r supports it, so the S3
// client can rewind on retries; the count follows the position.
type countingReader struct {
	r   io.Reader
	t   *tracker
	pos int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.pos += int64(n)
		c.t.add(int64(n))
	}
	return n, err
}

func (c *countingReader) Seek(offset int64, whence int) (int64, error) {
	s, ok := c.r.(io.Seeker)
	if !ok {
		return 0, io.ErrUnexpectedEOF
	}
	pos, err := s.Seek(offset, whence)
	if err == nil {
		c.t.add(pos - c.pos)
		c.pos = pos
	}
	return pos, err
}
