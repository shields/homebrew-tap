// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

package bottle_test

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"msrl.dev/homebrew-tap/internal/bottle"
	"msrl.dev/homebrew-tap/internal/githubtest"
	"msrl.dev/homebrew-tap/internal/release"
)

const commit = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

var source = githubtest.RenderedSource("ghist", "v0.20261217.2", commit, []byte("archive"))

func manifest() bottle.Manifest {
	return bottle.Manifest{
		Name: source.Name, Version: source.Version, Revision: source.Revision, SourceSHA256: source.SHA256,
		Bottles: []bottle.Bottle{
			{Tag: "arm64_sequoia", Cellar: "any_skip_relocation", SHA256: strings.Repeat("1", 64)},
			{Tag: "arm64_linux", Cellar: "any", SHA256: strings.Repeat("2", 64)},
			{Tag: "x86_64_linux", Cellar: "any", SHA256: strings.Repeat("3", 64)},
		},
	}
}

// TestFormula expects the layout of brew bottle --merge --write, which brew style accepts.
func TestFormula(t *testing.T) {
	t.Parallel()
	got, err := bottle.Formula(source, "shields/homebrew-tap", manifest())
	if err != nil {
		t.Fatal(err)
	}
	block := `  license "Apache-2.0"

  bottle do
    root_url "https://github.com/shields/homebrew-tap/releases/download/ghist-0.20261217.2"
    sha256 cellar: :any_skip_relocation, arm64_sequoia: "` + strings.Repeat("1", 64) + `"
    sha256 cellar: :any,                 arm64_linux:   "` + strings.Repeat("2", 64) + `"
    sha256 cellar: :any,                 x86_64_linux:  "` + strings.Repeat("3", 64) + `"
  end

  test {`
	if want := strings.Replace(source.Formula, "  license \"Apache-2.0\"\n\n  test {", block, 1); got != want {
		t.Errorf("Formula =\n%s\nwant\n%s", got, want)
	}
	if _, err = bottle.Formula(release.Source{Formula: "class X < Formula\nend\n"}, "t", manifest()); err == nil {
		t.Error("accepted a formula without a license line")
	}
}

func TestParseManifest(t *testing.T) {
	t.Parallel()
	encode := func(m bottle.Manifest) []byte {
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}

		return data
	}
	got, err := bottle.ParseManifest(encode(manifest()), source)
	if err != nil || got.Revision != commit || len(got.Bottles) != 3 {
		t.Fatalf("ParseManifest = %+v, %v", got, err)
	}

	change := func(modify func(*bottle.Manifest)) []byte {
		m := manifest()
		modify(&m)

		return encode(m)
	}
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"name":         {change(func(m *bottle.Manifest) { m.Name = "freshl" }), "describes freshl"},
		"version":      {change(func(m *bottle.Manifest) { m.Version = "0.20261217.1" }), "describes"},
		"revision":     {change(func(m *bottle.Manifest) { m.Revision = strings.Repeat("b", 40) }), "describes"},
		"source":       {change(func(m *bottle.Manifest) { m.SourceSHA256 = strings.Repeat("0", 64) }), "describes"},
		"no bottles":   {change(func(m *bottle.Manifest) { m.Bottles = nil }), "has 0 bottles"},
		"extra bottle": {change(func(m *bottle.Manifest) { m.Bottles = append(m.Bottles, m.Bottles[0]) }), "has 4 bottles"},
		"other tag":    {change(func(m *bottle.Manifest) { m.Bottles[0].Tag = "arm64_tahoe" }), `is for "arm64_tahoe"`},
		"fixed cellar": {change(func(m *bottle.Manifest) { m.Bottles[2].Cellar = "/opt/homebrew/Cellar" }), "has cellar"},
		"short sha256": {change(func(m *bottle.Manifest) { m.Bottles[1].SHA256 = "abc" }), "invalid sha256"},
		"upper sha256": {
			change(func(m *bottle.Manifest) { m.Bottles[1].SHA256 = strings.Repeat("A", 64) }), "invalid sha256",
		},
		"unknown field": {[]byte(`{"name":"ghist","rebuild":1}`), "unknown"},
		"trailing data": {append(encode(manifest()), []byte(" {}")...), "decode"},
		"not JSON":      {[]byte("bottles"), "decode"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := bottle.ParseManifest(tc.data, source); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want one containing %q", err, tc.want)
			}
		})
	}
}
