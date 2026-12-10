// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

// Package core is the HTTP client for the DigitalHub Core API: configuration, authentication,
// request encoding, error decoding, paging and Core's path conventions. It knows nothing about
// entities: services are built on it with a base path, and callers decide which paths to use.
package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// DefaultAPIVersion is the API version used when Config.APIVersion is empty.
const DefaultAPIVersion = "v1"

// Config holds what is needed to reach Core.
type Config struct {
	// Endpoint is the base URL of Core, e.g. https://core.example.org.
	Endpoint string
	// APIVersion is the version segment of /api/{version}; DefaultAPIVersion when empty.
	APIVersion string
	// AccessToken, when set, is sent as a bearer token.
	AccessToken string
	// Username and Password, when Username is set, are sent with basic authentication.
	Username string
	Password string
	// HTTPClient is used for every request; http.DefaultClient when nil.
	HTTPClient *http.Client
}

// Client sends requests to Core. It is safe for concurrent use.
type Client struct {
	cfg  Config
	base string // endpoint + /api/{version}, without trailing slash
	http *http.Client
}

// New validates cfg and returns a Client.
func New(cfg Config) (*Client, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	if endpoint == "" {
		return nil, errors.New("core: endpoint is required")
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("core: invalid endpoint: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("core: invalid endpoint %q: scheme must be http or https", cfg.Endpoint)
	}
	if cfg.APIVersion == "" {
		cfg.APIVersion = DefaultAPIVersion
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = http.DefaultClient
	}
	return &Client{cfg: cfg, base: endpoint + "/api/" + url.PathEscape(cfg.APIVersion), http: hc}, nil
}

// URL returns the absolute URL of path (as built by Path, ContextPath or JoinPath) with query.
func (c *Client) URL(path string, query url.Values) string {
	u := c.base + path
	if q := query.Encode(); q != "" {
		u += "?" + q
	}
	return u
}

// Do sends a request to path with query and decodes the response into out.
//
// in is the request body: nil sends none, []byte and json.RawMessage are sent as they are, any
// other value is encoded as JSON. out receives the response: nil discards it, *[]byte and
// *json.RawMessage receive the raw body, any other pointer is decoded from JSON. An empty body
// (e.g. 204 No Content) leaves out untouched.
//
// Any 2xx status is a success; any other status returns an *Error.
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, in, out any) error {
	var body io.Reader
	if in != nil {
		var data []byte
		switch v := in.(type) {
		case []byte:
			data = v
		case json.RawMessage:
			data = v
		default:
			var err error
			if data, err = json.Marshal(in); err != nil {
				return fmt.Errorf("core: encode request body: %w", err)
			}
		}
		body = bytes.NewReader(data)
	}

	reqURL := c.URL(path, query)
	req, err := http.NewRequestWithContext(ctx, method, reqURL, body)
	if err != nil {
		return fmt.Errorf("core: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cfg.AccessToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.AccessToken)
	} else if c.cfg.Username != "" {
		req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("core: %s %s: %w", method, reqURL, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("core: %s %s: read response: %w", method, reqURL, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return newError(method, reqURL, resp, data)
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	switch v := out.(type) {
	case *[]byte:
		*v = data
	case *json.RawMessage:
		*v = data
	default:
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("core: %s %s: decode response: %w", method, reqURL, err)
		}
	}
	return nil
}
