// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

package github_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"msrl.dev/homebrew-tap/internal/github"
	"msrl.dev/homebrew-tap/internal/githubtest"
)

func newClient(tb testing.TB) (*github.Client, *githubtest.Server) {
	tb.Helper()
	srv := githubtest.New(tb)

	return github.New(srv.APIURL(), srv.ServerURL(), githubtest.TapToken), srv
}

func TestGetAndSend(t *testing.T) {
	t.Parallel()
	client, srv := newClient(t)
	srv.On("GET", "/repos/o/r", githubtest.Response{Body: map[string]string{"name": "r"}})
	srv.On("POST", "/repos/o/r/issues", githubtest.Response{Status: http.StatusCreated, Body: map[string]int{"number": 7}})

	var repo struct {
		Name string `json:"name"`
	}
	if err := client.Get(t.Context(), "repos/o/r", &repo); err != nil || repo.Name != "r" {
		t.Fatalf("Get = %+v, %v", repo, err)
	}
	var issue struct {
		Number int `json:"number"`
	}
	body := map[string]string{"title": "t"}
	err := client.Send(t.Context(), http.MethodPost, "repos/o/r/issues", body, &issue)
	if err != nil || issue.Number != 7 {
		t.Fatalf("Send = %+v, %v", issue, err)
	}

	calls := srv.Calls()
	for _, call := range calls {
		for key, want := range map[string]string{
			"Authorization":        "Bearer " + githubtest.TapToken,
			"Accept":               "application/vnd.github+json",
			"X-Github-Api-Version": "2022-11-28",
		} {
			if got := call.Header.Get(key); got != want {
				t.Errorf("%s: %s = %q, want %q", call, key, got, want)
			}
		}
	}
	if got := calls[1].Header.Get("Content-Type"); got != "application/json" || string(calls[1].Body) != `{"title":"t"}` {
		t.Errorf("POST sent %q as %q", calls[1].Body, got)
	}
}

func TestErrors(t *testing.T) {
	t.Parallel()
	client, srv := newClient(t)
	srv.On("GET", "/missing", githubtest.NotFound)
	srv.On("GET", "/broken", githubtest.Response{Status: http.StatusBadGateway, Body: "upstream down"})
	srv.On("GET", "/invalid", githubtest.Response{
		Status: http.StatusUnprocessableEntity,
		Body:   map[string]any{"message": "Validation Failed", "errors": []map[string]string{{"message": "already exists"}}},
	})
	srv.On("GET", "/garbage", githubtest.Response{Body: "not json"})

	err := client.Get(t.Context(), "missing", nil)
	if !github.IsNotFound(err) || !strings.Contains(err.Error(), "Not Found") {
		t.Errorf("missing: %v", err)
	}
	err = client.Get(t.Context(), "broken", nil)
	if err == nil || github.IsNotFound(err) || !strings.Contains(err.Error(), "HTTP 502: upstream down") {
		t.Errorf("broken: %v", err)
	}
	err = client.Get(t.Context(), "invalid", nil)
	if err == nil || !strings.Contains(err.Error(), "HTTP 422") || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("invalid: %v", err)
	}
	var out map[string]string
	if err := client.Get(t.Context(), "garbage", &out); err == nil || !strings.Contains(err.Error(), "decode response") {
		t.Errorf("garbage: %v", err)
	}
	if got := len(srv.Calls()); got != 4 {
		t.Errorf("made %d requests; failed requests are not retried", got)
	}
}

func TestGetPages(t *testing.T) {
	t.Parallel()
	client, srv := newClient(t)
	srv.On("GET", "/list?per_page=2", githubtest.Response{
		Body: []int{1, 2}, Header: srv.NextPage("/list?per_page=2&page=2"),
	})
	srv.On("GET", "/list?per_page=2&page=2", githubtest.Response{Body: []int{3}})
	got, err := github.GetPages[int](t.Context(), client, "list?per_page=2")
	if err != nil || !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("GetPages = %v, %v", got, err)
	}
}

func TestGetPagesRefusesALinkOutsideTheAPI(t *testing.T) {
	t.Parallel()
	client, srv := newClient(t)
	srv.On("GET", "/list?per_page=2", githubtest.Response{
		Body: []int{1, 2}, Header: http.Header{"Link": {`<https://other.invalid/list?page=2>; rel="next"`}},
	})

	got, err := github.GetPages[int](t.Context(), client, "list?per_page=2")

	if err == nil || !strings.Contains(err.Error(), "outside") || got != nil {
		t.Errorf("GetPages = %v, %v; want an error", got, err)
	}
	if calls := len(srv.Calls()); calls != 1 {
		t.Errorf("made %d requests; the token must not go to the other host", calls)
	}
}

func TestFileAtAndDownload(t *testing.T) {
	t.Parallel()
	client, srv := newClient(t)
	srv.On("GET", "/repos/o/r/contents/dir/file?ref=release%2Fx", githubtest.Response{Body: "raw\n"})
	srv.OnWeb("/o/r/archive.tar.gz", githubtest.Response{Body: "archive"})

	data, err := client.FileAt(t.Context(), "o/r", "dir/file", "release/x")
	if err != nil || string(data) != "raw\n" {
		t.Errorf("FileAt = %q, %v", data, err)
	}
	if got := srv.Calls()[0].Header.Get("Accept"); got != "application/vnd.github.raw+json" {
		t.Errorf("FileAt Accept = %q", got)
	}
	data, err = client.Download(t.Context(), "o/r/archive.tar.gz")
	if err != nil || string(data) != "archive" {
		t.Errorf("Download = %q, %v", data, err)
	}
}

func TestTagCommit(t *testing.T) {
	t.Parallel()
	const commit = "cccccccccccccccccccccccccccccccccccccccc"
	object := func(kind, sha string) githubtest.Response {
		return githubtest.Response{Body: map[string]any{"object": map[string]string{"type": kind, "sha": sha}}}
	}
	client, srv := newClient(t)
	srv.On("GET", "/repos/o/r/git/ref/tags/light", object("commit", commit))
	srv.On("GET", "/repos/o/r/git/ref/tags/annotated", object("tag", "t1"))
	srv.On("GET", "/repos/o/r/git/tags/t1", object("tag", "t2"))
	srv.On("GET", "/repos/o/r/git/tags/t2", object("commit", commit))
	srv.On("GET", "/repos/o/r/git/ref/tags/tree", object("tree", "d"))
	srv.On("GET", "/repos/o/r/git/ref/tags/gone", githubtest.NotFound)

	for _, tag := range []string{"light", "annotated"} {
		if got, err := client.TagCommit(t.Context(), "o/r", tag); err != nil || got != commit {
			t.Errorf("TagCommit(%s) = %q, %v", tag, got, err)
		}
	}
	_, err := client.TagCommit(t.Context(), "o/r", "tree")
	if err == nil || !strings.Contains(err.Error(), "not a commit") {
		t.Errorf("tree: %v", err)
	}
	if _, err = client.TagCommit(t.Context(), "o/r", "gone"); !github.IsNotFound(err) {
		t.Errorf("gone: %v", err)
	}
}
