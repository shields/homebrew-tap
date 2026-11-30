// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

// Package version validates and orders release versions of the form
// 0.YYYYMMDD.N.
package version

import (
	"cmp"
	"regexp"
	"strings"
)

// Core is the regular expression source of a release version, without anchors
// or capture groups, for embedding in larger patterns.
const Core = `0\.[0-9]{8}\.[1-9][0-9]{0,8}`

var pattern = regexp.MustCompile("^" + Core + "$")

// Valid reports whether s is a release version.
func Valid(s string) bool {
	return pattern.MatchString(s)
}

// Tag returns the git tag of a version.
func Tag(version string) string {
	return "v" + version
}

// FromTag returns the version of a release tag and reports whether tag is one.
func FromTag(tag string) (string, bool) {
	version, ok := strings.CutPrefix(tag, "v")

	return version, ok && Valid(version)
}

// Compare returns -1, 0, or 1 as a is older than, equal to, or newer than b.
// Both must be Valid.
func Compare(a, b string) int {
	aParts := strings.Split(a, ".")
	bParts := strings.Split(b, ".")

	// The date has a fixed width and the count has no leading zeros, so a
	// longer count is a larger one.
	return cmp.Or(
		cmp.Compare(aParts[1], bParts[1]),
		cmp.Compare(len(aParts[2]), len(bParts[2])),
		cmp.Compare(aParts[2], bParts[2]),
	)
}
