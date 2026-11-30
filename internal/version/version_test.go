// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

package version_test

import (
	"testing"

	"msrl.dev/homebrew-tap/internal/version"
)

func TestValid(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"0.20261010.1", "0.20261010.123456789"} {
		if !version.Valid(v) {
			t.Errorf("Valid(%q) = false", v)
		}
	}
	for _, v := range []string{
		"", "1.20261010.1", "0.2026101.1", "0.20261010.0", "0.20261010.01", "0.20261010.1234567890",
		"0.20261010.1\n", "v0.20261010.1", "0.20261010.1-rc1", " 0.20261010.1",
	} {
		if version.Valid(v) {
			t.Errorf("Valid(%q) = true", v)
		}
	}
}

func TestFromTag(t *testing.T) {
	t.Parallel()
	if v, ok := version.FromTag("v0.20261010.1"); !ok || v != "0.20261010.1" {
		t.Errorf("FromTag = %q, %t", v, ok)
	}
	for _, tag := range []string{"0.20261010.1", "v1.0.0", "v0.20261010.1-rc1", ""} {
		if _, ok := version.FromTag(tag); ok {
			t.Errorf("FromTag(%q) is a release tag", tag)
		}
	}
	if got := version.Tag("0.20261010.1"); got != "v0.20261010.1" {
		t.Errorf("Tag = %q", got)
	}
}

func TestCompare(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"0.20261010.1", "0.20261010.1", 0},
		{"0.20261010.2", "0.20261010.1", 1},
		{"0.20261010.1", "0.20261010.2", -1},
		{"0.20261010.10", "0.20261010.9", 1},
		{"0.20261010.9", "0.20261010.10", -1},
		{"0.20261011.1", "0.20261010.99", 1},
		{"0.20261010.99", "0.20261011.1", -1},
		{"0.20261231.1", "0.20270101.1", -1},
	} {
		if got := version.Compare(tc.a, tc.b); got != tc.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
