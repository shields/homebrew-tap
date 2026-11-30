// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

package actions_test

import (
	"io"
	"log"
	"strings"
	"testing"

	"msrl.dev/homebrew-tap/internal/actions"
)

func newJob(env map[string]string) *actions.Job {
	return &actions.Job{Getenv: func(key string) string { return env[key] }, Log: log.New(io.Discard, "", 0)}
}

func TestRequireEnv(t *testing.T) {
	t.Parallel()
	job := newJob(map[string]string{"SET": "value", "EMPTY": ""})

	if got, err := job.RequireEnv("SET"); err != nil || got != "value" {
		t.Errorf("RequireEnv(SET) = %q, %v", got, err)
	}
	for _, key := range []string{"EMPTY", "UNSET"} {
		if _, err := job.RequireEnv(key); err == nil || !strings.Contains(err.Error(), "Missing "+key) {
			t.Errorf("RequireEnv(%s) = %v, want Missing %s", key, err, key)
		}
	}
}

func TestGitHubNeedsAToken(t *testing.T) {
	t.Parallel()
	if client, err := newJob(map[string]string{"GH_TOKEN": "token"}).GitHub("GH_TOKEN"); err != nil || client == nil {
		t.Errorf("GitHub(GH_TOKEN) = %v, %v", client, err)
	}
	if _, err := newJob(nil).GitHub("GH_TOKEN"); err == nil || !strings.Contains(err.Error(), "Missing GH_TOKEN") {
		t.Errorf("GitHub without a token = %v", err)
	}
}
