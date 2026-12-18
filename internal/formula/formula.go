// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

// Package formula reads and validates the Homebrew formulae of this
// tap. Every tool reads formulae through this package so that they agree on
// what a url, sha256, bottle, or service line is.
package formula

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"msrl.dev/homebrew-tap/internal/version"
)

var (
	// bottleLine matches every line that can declare or fill a bottle: a block,
	// a brace block, a call, a root_url, or any sha256 line. sourceSHA256Line
	// then takes back the plain checksum of a source archive or resource.
	bottleLine       = regexp.MustCompile(`^\s*(bottle|root_url|sha256)\b`)
	sourceSHA256Line = regexp.MustCompile(`^\s*sha256 "[0-9a-f]{64}"$`)
	// beforeBottle lists the starts of the top-level components that brew style
	// orders between license and the bottle block, which the tap inserts right
	// after license.
	beforeBottle = []string{
		"  revision ", "  version_scheme ", "  compatibility_version ", `  head "`, "  head(",
		"  stable do", "  livecheck do", "  no_autobump!",
	}
)

// Path returns the path of a formula file in the tap.
func Path(name string) string {
	return "Formula/" + name + ".rb"
}

// Version returns the version of the one top-level url line, which must be a
// tag archive of shields/<name>. Indented url lines, such as those of
// resources and bottles, are ignored.
func Version(text, name string) (string, error) {
	want := regexp.MustCompile(`^  url "https://github\.com/shields/` + regexp.QuoteMeta(name) +
		`/archive/refs/tags/v(` + version.Core + `)\.tar\.gz"$`)
	var found string
	count := 0
	for line := range strings.SplitSeq(text, "\n") {
		if !strings.HasPrefix(line, "  url ") {
			continue
		}
		count++
		if m := want.FindStringSubmatch(line); m != nil {
			found = m[1]
		}
	}
	if count != 1 || found == "" {
		return "", fmt.Errorf("Formula must have exactly one GitHub release tag source url for %s", name)
	}

	return found, nil
}

// HasBottle reports whether any line declares a bottle, in any spelling.
func HasBottle(text string) bool {
	for line := range strings.SplitSeq(text, "\n") {
		if bottleLine.MatchString(line) && !sourceSHA256Line.MatchString(line) {
			return true
		}
	}

	return false
}

// Validate checks a rendered formula of a release: no placeholder or bottle
// left, no version line, no component that brew style orders between license
// and the bottle block, exactly one source url, sha256, and homepage with the
// expected text, and exactly one license and desc.
func Validate(text, name, tag, sourceSHA256 string) error {
	if strings.Contains(text, "@@") {
		return errors.New("Unreplaced placeholder in the rendered formula")
	}
	if HasBottle(text) {
		return errors.New("The formula must not have a bottle block")
	}

	rules := []struct{ prefix, exact string }{
		{"  url ", `  url "https://github.com/shields/` + name + `/archive/refs/tags/` + tag + `.tar.gz"`},
		{"  sha256 ", `  sha256 "` + sourceSHA256 + `"`},
		{"  homepage ", `  homepage "https://msrl.dev/` + name + `"`},
		{`  desc "`, ""},
		{`  license "`, ""},
	}
	counts := make([]int, len(rules))
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(line, "  version ") {
			return fmt.Errorf("The formula must not set a version: %s", line)
		}
		if slices.ContainsFunc(beforeBottle, func(prefix string) bool { return strings.HasPrefix(line, prefix) }) {
			return fmt.Errorf("The formula must not have a component that brew style orders before "+
				"the bottle block, which the tap inserts right after license: %s", line)
		}
		for i, rule := range rules {
			if !strings.HasPrefix(line, rule.prefix) {
				continue
			}
			if rule.exact != "" && line != rule.exact {
				return fmt.Errorf("Unexpected formula line: %s", line)
			}
			counts[i]++
		}
	}
	for i, rule := range rules {
		if counts[i] != 1 {
			return fmt.Errorf("The formula must have exactly one %s line", strings.Fields(rule.prefix)[0])
		}
	}

	return nil
}
