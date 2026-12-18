// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

package release_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"msrl.dev/homebrew-tap/internal/github"
	"msrl.dev/homebrew-tap/internal/githubtest"
	"msrl.dev/homebrew-tap/internal/release"
)

const (
	tag    = "v0.20261010.1"
	commit = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

func TestBranch(t *testing.T) {
	t.Parallel()
	name, version, ok := release.ParseBranch("release/mute-on-lock-0.20261010.1")
	if !ok || name != "mute-on-lock" || version != "0.20261010.1" {
		t.Errorf("ParseBranch = %q, %q, %t", name, version, ok)
	}
	for _, ref := range []string{
		"", "main", "release/ghist", "release/ghist-1.0", "release/-0.20261010.1", "release/Ghist-0.20261010.1",
		"release/ghist-0.20261010.1/x", "xrelease/ghist-0.20261010.1", "release/ghist-0.20261010.0",
	} {
		if _, _, ok := release.ParseBranch(ref); ok {
			t.Errorf("ParseBranch(%q) accepted", ref)
		}
	}
}

func TestRender(t *testing.T) {
	t.Parallel()
	srv := githubtest.New(t)
	archive := []byte("archive bytes")
	srv.Source("ghist", tag, commit, archive)
	client := github.New(srv.APIURL(), srv.ServerURL(), githubtest.SourceToken)

	source, err := release.Render(t.Context(), client, "ghist", tag)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archive)
	if source.Name != "ghist" || source.Version != "0.20261010.1" || source.Revision != commit ||
		source.SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("Render identity = %+v", source)
	}
	got := source.Formula
	if want := githubtest.Rendered("ghist", tag, commit, archive); got != want {
		t.Errorf("Render =\n%s\nwant\n%s", got, want)
	}
	if !strings.Contains(got, "("+commit+")") {
		t.Error("the formula does not name the tagged commit")
	}
}

func TestRenderFailures(t *testing.T) {
	t.Parallel()
	srv := githubtest.New(t)
	srv.Source("ghist", tag, commit, []byte("archive"))
	srv.On("GET", "/repos/shields/ghist/git/ref/tags/v0.20261010.2", githubtest.NotFound)
	srv.On("GET", "/repos/shields/bottled/git/ref/tags/"+tag,
		githubtest.Response{Body: map[string]any{"object": map[string]string{"type": "commit", "sha": commit}}})
	withBottle := strings.Replace(githubtest.Template("bottled"), "  license", "  bottle do\n  end\n  license", 1)
	srv.On("GET", "/repos/shields/bottled/contents/packaging/homebrew/formula.rb.in?ref="+commit,
		githubtest.Response{Body: withBottle})
	srv.OnWeb("/shields/bottled/archive/refs/tags/"+tag+".tar.gz", githubtest.Response{Body: "archive"})
	client := github.New(srv.APIURL(), srv.ServerURL(), githubtest.SourceToken)

	for _, tc := range []struct{ name, tag, want string }{
		{"ghist", "v0.20261010.2", "HTTP 404"},
		{"ghist", "v1.0", "Invalid release tag"},
		{"bottled", tag, "must not have a bottle"},
	} {
		_, err := release.Render(t.Context(), client, tc.name, tc.tag)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Render(%s, %s) = %v, want error containing %q", tc.name, tc.tag, err, tc.want)
		}
	}
}
