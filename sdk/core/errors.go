// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// Error is a non-2xx response from Core. Status, Message and ErrorCode follow Core's
// ErrorResponse; Body keeps the raw response.
type Error struct {
	Status    int    `json:"status"`
	Message   string `json:"message"`
	ErrorCode string `json:"errorCode"`

	Method string `json:"-"`
	URL    string `json:"-"`
	Body   []byte `json:"-"`
}

func newError(method, url string, resp *http.Response, body []byte) *Error {
	e := &Error{}
	_ = json.Unmarshal(body, e)
	e.Status = resp.StatusCode
	e.Method = method
	e.URL = url
	e.Body = body
	return e
}

func (e *Error) Error() string {
	text := http.StatusText(e.Status)
	if e.Message != "" {
		return fmt.Sprintf("core responded with %d %s: %s", e.Status, text, e.Message)
	}
	return fmt.Sprintf("core responded with %d %s", e.Status, text)
}

// StatusCode returns the HTTP status of err when it is (or wraps) an *Error, 0 otherwise.
func StatusCode(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

// IsNotFound reports whether err is a 404 from Core.
func IsNotFound(err error) bool {
	return StatusCode(err) == http.StatusNotFound
}
