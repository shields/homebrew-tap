// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

package formula_test

import (
	"strings"
	"testing"

	"msrl.dev/homebrew-tap/internal/formula"
	"msrl.dev/homebrew-tap/internal/githubtest"
)

const (
	tag      = "v0.20261010.1"
	revision = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	checksum = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
)

const emptySHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

const urlLine = `  url "https://github.com/shields/example/archive/refs/tags/` + tag + `.tar.gz"`

func TestVersion(t *testing.T) {
	t.Parallel()
	const resource = "  resource \"r\" do\n    url \"https://example.org/r.tar.gz\"\n  end\n"
	for _, tc := range []struct {
		name, text, want string
	}{
		{"valid", urlLine + "\n" + resource, "0.20261010.1"},
		{"other project", strings.Replace(urlLine, "example", "other", 1), ""},
		{"other owner", strings.Replace(urlLine, "shields", "other", 1), ""},
		{"not a tag archive", strings.Replace(urlLine, "refs/tags", "refs/heads", 1), ""},
		{"invalid version", strings.Replace(urlLine, "0.20261010.1", "1.0", 1), ""},
		{"no url", "  desc \"x\"\n", ""},
		{"two urls", urlLine + "\n" + urlLine + "\n", ""},
		{"valid and another url", urlLine + "\n  url \"https://example.org/x.tar.gz\"\n", ""},
		{"indented only", "    " + strings.TrimSpace(urlLine) + "\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := formula.Version(tc.text, "example")
			if (err == nil) != (tc.want != "") || got != tc.want {
				t.Errorf("Version = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestHasBottle(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, line string
		want       bool
	}{
		{"block", "  bottle do", true},
		{"brace block", "  bottle {", true},
		{"unneeded", "  bottle :unneeded", true},
		{"call", "  bottle(:x)", true},
		{"root_url", "    root_url \"https://example.org\"", true},
		{"unindented root_url", "root_url \"https://example.org\"", true},
		{"cellar sha256", "    sha256 cellar: :any_skip_relocation, arm64_golden_gate: \"" + checksum + "\"", true},
		{"platform sha256", "    sha256 arm64_golden_gate: \"" + checksum + "\"", true},
		{"old sha256", "    sha256 \"" + checksum + "\" => :arm64_golden_gate", true},
		{"source sha256", `  sha256 "` + checksum + `"`, false},
		{"resource sha256", `    sha256 "` + checksum + `"`, false},
		{"comment", "  # bottle do", false},
		{"other word", "  bottled = true", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := formula.HasBottle("class X < Formula\n" + tc.line + "\nend\n"); got != tc.want {
				t.Errorf("HasBottle = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	const sum = emptySHA256
	valid := githubtest.Rendered("example", tag, revision, nil)
	if err := formula.Validate(valid, "example", tag, sum); err != nil {
		t.Fatalf("valid formula rejected: %v", err)
	}
	const headBlock = "  head do\n    url \"https://github.com/shields/example.git\", branch: \"main\"\n  end\n\n  test {"
	if err := formula.Validate(strings.Replace(valid, "  test {", headBlock, 1), "example", tag, sum); err != nil {
		t.Errorf("formula with a head block rejected: %v", err)
	}

	for _, tc := range []struct{ name, old, replacement string }{
		{"placeholder", `desc "Example"`, `desc "@@X@@"`},
		{"bottle block", "  license", "  bottle do\n  end\n  license"},
		{"root_url", "  license", "  root_url \"https://example.org\"\n  license"},
		{"bottle checksum", "  license", "  sha256 cellar: :any, x: \"" + sum + "\"\n  license"},
		{"other url", "archive/refs/tags/" + tag, "archive/refs/tags/v0.20261010.2"},
		{"second url", "  license", urlLine + "\n  license"},
		{"other checksum", sum, checksum},
		{"second checksum", "  license", "  sha256 \"" + sum + "\"\n  license"},
		{"version", "  license", "  version \"1\"\n  license"},
		{"homepage", "msrl.dev/example\"\n", "msrl.dev/other\"\n"},
		{"no homepage", `  homepage "https://msrl.dev/example"` + "\n", ""},
		{"no desc", `  desc "Example"` + "\n", ""},
		{"second license", "  license", "  license \"MIT\"\n  license"},
		{"no license", `  license "Apache-2.0"` + "\n", ""},
		{"revision", "  test {", "  revision 1\n\n  test {"},
		{"head url", "  test {", "  head \"https://github.com/shields/example.git\", branch: \"main\"\n\n  test {"},
		{"livecheck", "  test {", "  livecheck do\n    url :stable\n  end\n\n  test {"},
		{"no_autobump!", "  test {", "  no_autobump! because: :requires_manual_review\n\n  test {"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := strings.Replace(valid, tc.old, tc.replacement, 1)
			if text == valid {
				t.Fatalf("%q not in the formula", tc.old)
			}
			if err := formula.Validate(text, "example", tag, sum); err == nil {
				t.Errorf("accepted:\n%s", text)
			}
		})
	}
}
