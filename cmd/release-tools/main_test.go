// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"io"
	"log"
	"strings"
	"testing"

	"msrl.dev/homebrew-tap/internal/actions"
)

func TestRun(t *testing.T) {
	t.Parallel()
	const usage = "Usage: release-tools <bump|bottle-plan|guard|test-formulae>"
	repository := map[string]string{"GITHUB_REPOSITORY": "shields/homebrew-tap"}
	missingBase := map[string]string{"TAP_BASE_REF": "refs/heads/none"}
	otherPull := map[string]string{
		"GITHUB_REPOSITORY": "shields/homebrew-tap", "PR_NUMBER": "12", "PR_AUTHOR": "someone",
		"PR_HEAD_REF": "feature", "PR_HEAD_SHA": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	}
	for _, tc := range []struct {
		name   string
		args   []string
		env    map[string]string
		status int
		want   string
	}{
		{"no command", nil, nil, 2, usage},
		{"unknown command", []string{"deploy"}, nil, 2, usage},
		{"extra argument", []string{"bump", "now"}, nil, 2, usage},
		{"bump", []string{"bump"}, repository, 1, "Missing GH_TOKEN"},
		{"bottle-plan", []string{"bottle-plan"}, repository, 1, "Missing PLAN_DIR"},
		{"guard", []string{"guard"}, repository, 1, "Missing PR_NUMBER"},
		{"guard passes other pull requests", []string{"guard"}, otherPull, 0, ""},
		{"test-formulae", []string{"test-formulae"}, missingBase, 1, "refs/heads/none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var stderr bytes.Buffer
			job := &actions.Job{Getenv: func(key string) string { return tc.env[key] }, Log: log.New(io.Discard, "", 0)}

			status := run(t.Context(), tc.args, job, log.New(&stderr, "", 0))

			if status != tc.status || !strings.Contains(stderr.String(), tc.want) {
				t.Errorf("run(%q) = %d with %q, want %d with %q", tc.args, status, stderr.String(), tc.status, tc.want)
			}
		})
	}
}
