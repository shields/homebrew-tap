// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

package bump

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msrl.dev/homebrew-tap/internal/githubtest"
)

// plan runs bottle-plan for names in a temporary directory and returns that
// directory and the output it appended.
func (f *fixture) plan(names ...string) (dir, output string, err error) {
	f.t.Helper()
	f.job.Dir = f.t.TempDir()
	env := f.job.Getenv
	f.job.Getenv = func(key string) string {
		switch key {
		case "PLAN_DIR":
			return "plan"
		case "GITHUB_OUTPUT":
			return "output"
		default:
			return env(key)
		}
	}
	err = planFor(f.t.Context(), f.job, names)
	data, readErr := os.ReadFile(filepath.Join(f.job.Dir, "output"))
	if readErr != nil {
		f.t.Fatal(readErr)
	}

	return filepath.Join(f.job.Dir, "plan"), string(data), err
}

func TestPlan(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.tags("v0.20261010.9", updateTag)
	f.onMain("0.20261010.9")
	f.srv.On("GET", "/repos/"+tap+"/releases/tags/ghist-"+newest, githubtest.NotFound)
	f.srv.Source("ghist", updateTag, commit, archive)

	dir, output, err := f.plan("ghist")
	if err != nil {
		t.Fatal(err)
	}

	if output != `projects=["ghist"]`+"\n" {
		t.Errorf("output = %q", output)
	}
	source := githubtest.RenderedSource("ghist", updateTag, commit, archive)
	formula, err := os.ReadFile(filepath.Join(dir, "ghist.rb"))
	if err != nil || string(formula) != source.Formula {
		t.Errorf("ghist.rb = %q, %v", formula, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "ghist.json"))
	if err != nil {
		t.Fatal(err)
	}
	var identity Identity
	if err = json.Unmarshal(data, &identity, json.RejectUnknownMembers(true)); err != nil ||
		identity != (Identity{Name: "ghist", Version: newest, Revision: commit, SourceSHA256: source.SHA256}) {
		t.Errorf("ghist.json = %s, %v", data, err)
	}
}

func TestPlanSkips(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, onMain, log string }{
		{"current", newest, "no bottles to build for " + newest},
		{"published", "0.20261010.9", "release ghist-" + newest + " is already published"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.tags(updateTag)
			f.onMain(tc.onMain)
			f.srv.Source("ghist", updateTag, commit, archive)
			f.bottles(updateTag)

			dir, output, err := f.plan("ghist")

			if err != nil || output != "projects=[]\n" || !strings.Contains(f.out.String(), tc.log) {
				t.Errorf("err = %v, output = %q, log = %q", err, output, f.out)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Errorf("planned %v", entries)
			}
		})
	}
}

func TestPlanFailureKeepsOtherProjects(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.srv.On("GET", "/repos/shields/broken/git/matching-refs/tags/v0.?per_page=100",
		githubtest.Response{Status: http.StatusInternalServerError, Body: map[string]string{"message": "boom"}})
	f.tags(updateTag)
	f.onMain("")
	f.srv.On("GET", "/repos/"+tap+"/releases/tags/ghist-"+newest, githubtest.NotFound)
	f.srv.Source("ghist", updateTag, commit, archive)

	_, output, err := f.plan("broken", "ghist")

	if err == nil || !strings.HasPrefix(err.Error(), "broken: ") || output != `projects=["ghist"]`+"\n" {
		t.Errorf("err = %v, output = %q", err, output)
	}
}
