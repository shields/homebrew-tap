// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

// Package github is a small GitHub REST client for the release tools. It uses
// only the standard library and never retries: a failed bump run is repeated by
// the next scheduled run, and a failed guard run by re-running its job.
package github

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	acceptJSON = "application/vnd.github+json"
	acceptRaw  = "application/vnd.github.raw+json"
	apiVersion = "2022-11-28"
)

// Client talks to the GitHub REST API and to the web host for downloads.
type Client struct {
	apiURL    string
	serverURL string
	token     string
	http      *http.Client
}

// New returns a client that sends token to the API. Empty URLs mean the
// github.com ones.
func New(apiURL, serverURL, token string) *Client {
	return &Client{
		apiURL:    strings.TrimRight(cmp.Or(apiURL, "https://api.github.com"), "/"),
		serverURL: strings.TrimRight(cmp.Or(serverURL, "https://github.com"), "/"),
		token:     token,
		http:      &http.Client{Timeout: 2 * time.Minute},
	}
}

// Error is a GitHub response with a status outside 200-299.
type Error struct {
	Method     string
	URL        string
	StatusCode int
	// Message is the start of the response body.
	Message string
}

// Error implements error.
func (e *Error) Error() string {
	return fmt.Sprintf("GitHub %s %s: HTTP %d: %s", e.Method, e.URL, e.StatusCode, e.Message)
}

// IsNotFound reports whether err is a 404 response.
func IsNotFound(err error) bool {
	apiErr, ok := errors.AsType[*Error](err)

	return ok && apiErr.StatusCode == http.StatusNotFound
}

func (c *Client) apiHeader(accept string) http.Header {
	return http.Header{
		"Accept":               {accept},
		"X-Github-Api-Version": {apiVersion},
		"Authorization":        {"Bearer " + c.token},
	}
}

func (c *Client) request(
	ctx context.Context, method, rawURL string, header http.Header, payload any,
) ([]byte, http.Header, error) {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, nil, fmt.Errorf("encode request body of %s %s: %w", method, rawURL, err)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, nil, fmt.Errorf("build request %s %s: %w", method, rawURL, err)
	}
	req.Header = header
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("%s %s: %w", method, rawURL, err)
	}
	data, err := io.ReadAll(resp.Body)
	if err = errors.Join(err, resp.Body.Close()); err != nil {
		return nil, nil, fmt.Errorf("read response of %s %s: %w", method, rawURL, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		message := strings.TrimSpace(string(data[:min(len(data), 500)]))

		return nil, nil, &Error{Method: method, URL: rawURL, StatusCode: resp.StatusCode, Message: message}
	}

	return data, resp.Header, nil
}

func decode(method, rawURL string, data []byte, out any) error {
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode response of %s %s: %w", method, rawURL, err)
	}

	return nil
}

// Get fetches path from the API and decodes the JSON response into out. path
// is relative to the API root and may carry a query.
func (c *Client) Get(ctx context.Context, path string, out any) error {
	return c.Send(ctx, http.MethodGet, path, nil, out)
}

// Send makes an API request. A non-nil body is sent as JSON; a non-nil out
// receives the decoded JSON response.
func (c *Client) Send(ctx context.Context, method, path string, body, out any) error {
	rawURL := c.apiURL + "/" + path
	data, _, err := c.request(ctx, method, rawURL, c.apiHeader(acceptJSON), body)
	if err != nil || out == nil {
		return err
	}

	return decode(method, rawURL, data, out)
}

// GetPages fetches every page of a list endpoint and returns the elements in
// order. path should include per_page=100.
func GetPages[T any](ctx context.Context, c *Client, path string) ([]T, error) {
	var all []T
	next := c.apiURL + "/" + path
	for next != "" {
		data, header, err := c.request(ctx, http.MethodGet, next, c.apiHeader(acceptJSON), nil)
		if err != nil {
			return nil, err
		}
		var page []T
		if err := decode(http.MethodGet, next, data, &page); err != nil {
			return nil, err
		}
		all = append(all, page...)
		link := nextLink(header)
		if link != "" && !strings.HasPrefix(link, c.apiURL+"/") {
			return nil, fmt.Errorf("GitHub %s: next page %s is outside %s", next, link, c.apiURL)
		}
		next = link
	}

	return all, nil
}

func nextLink(header http.Header) string {
	for _, value := range header.Values("Link") {
		for part := range strings.SplitSeq(value, ",") {
			target, params, ok := strings.Cut(strings.TrimSpace(part), ";")
			if ok && strings.HasPrefix(target, "<") && strings.HasSuffix(target, ">") &&
				strings.ReplaceAll(params, " ", "") == `rel="next"` {
				return target[1 : len(target)-1]
			}
		}
	}

	return ""
}

// FileAt returns the contents of path in repository at ref (a branch, tag, or
// commit).
func (c *Client) FileAt(ctx context.Context, repository, path, ref string) ([]byte, error) {
	data, _, err := c.request(ctx, http.MethodGet,
		c.apiURL+"/repos/"+repository+"/contents/"+path+"?ref="+url.QueryEscape(ref), c.apiHeader(acceptRaw), nil)

	return data, err
}

// Download fetches path from the web host, following redirects, without
// credentials.
func (c *Client) Download(ctx context.Context, path string) ([]byte, error) {
	data, _, err := c.request(ctx, http.MethodGet, c.serverURL+"/"+path, http.Header{}, nil)

	return data, err
}

// Object is the git object a reference or an annotated tag points at.
type Object struct {
	Type string `json:"type"`
	SHA  string `json:"sha"`
}

// Ref is a git reference.
type Ref struct {
	Ref    string `json:"ref"`
	Object Object `json:"object"`
}

// TagCommit returns the commit that tag names in repository. It peels an
// annotated tag, so a lightweight and an annotated tag name their commit the
// same way.
func (c *Client) TagCommit(ctx context.Context, repository, tag string) (string, error) {
	var ref Ref
	if err := c.Get(ctx, "repos/"+repository+"/git/ref/tags/"+tag, &ref); err != nil {
		return "", err
	}
	for ref.Object.Type == "tag" {
		sha := ref.Object.SHA
		ref = Ref{}
		if err := c.Get(ctx, "repos/"+repository+"/git/tags/"+sha, &ref); err != nil {
			return "", err
		}
	}
	if ref.Object.Type != "commit" {
		return "", fmt.Errorf("Tag %s of %s names a %s, not a commit", tag, repository, ref.Object.Type)
	}

	return ref.Object.SHA, nil
}
