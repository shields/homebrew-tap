// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

package bump

import (
	"bytes"
	"encoding/base64"
	"encoding/json/v2"
	"log"
	"maps"
	"net/http"
	"strings"
	"testing"

	"msrl.dev/homebrew-tap/internal/actions"
	"msrl.dev/homebrew-tap/internal/githubtest"
)

const (
	tap    = "shields/homebrew-tap"
	commit = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	// 10 sorts before 9 as text, so choosing it as the newest needs numeric order.
	newest = "0.20261010.10"
)

var archive = []byte("archive bytes")

type fixture struct {
	t   *testing.T
	srv *githubtest.Server
	job *actions.Job
	out *bytes.Buffer
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	srv := githubtest.New(t)
	env := srv.Env()
	env["GITHUB_REPOSITORY"] = tap
	out := &bytes.Buffer{}
	job := &actions.Job{Getenv: func(key string) string { return env[key] }, Log: log.New(out, "", 0)}

	return &fixture{t: t, srv: srv, job: job, out: out}
}

func (f *fixture) tags(tags ...string) {
	refs := make([]map[string]any, len(tags))
	for i, tag := range tags {
		object := map[string]string{"type": "commit", "sha": commit}
		refs[i] = map[string]any{"ref": "refs/tags/" + tag, "object": object}
	}
	f.srv.On("GET", "/repos/shields/ghist/git/matching-refs/tags/v0.?per_page=100", githubtest.Response{Body: refs})
}

// onMain serves the ghist formula on the tap's main branch; an empty version
// means there is none.
func (f *fixture) onMain(version string) {
	if version == "" {
		f.srv.On("GET", contentsPath("main"), githubtest.NotFound)

		return
	}
	f.srv.On("GET", contentsPath("main"), githubtest.Response{
		Body: `  url "https://github.com/shields/ghist/archive/refs/tags/v` + version + `.tar.gz"` + "\n",
	})
}

func (f *fixture) pulls(pulls ...map[string]any) {
	if pulls == nil {
		pulls = []map[string]any{}
	}
	f.srv.On("GET", "/repos/"+tap+"/pulls?state=open&per_page=100", githubtest.Response{Body: pulls})
}

func openPull(number int, branch, repo string, autoMerge any) map[string]any {
	return map[string]any{
		"number":     number,
		"node_id":    "node" + branch,
		"auto_merge": autoMerge,
		"head":       map[string]any{"ref": branch, "repo": map[string]string{"full_name": repo}},
	}
}

func (f *fixture) run(names ...string) error {
	f.t.Helper()

	return runFor(f.t.Context(), f.job, names)
}

func (f *fixture) requireLog(want ...string) {
	f.t.Helper()
	if got := strings.Join(f.srv.Log(), "\n"); got != strings.Join(want, "\n") {
		f.t.Errorf("requests:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}

// bottles serves the published bottle release of ghist at tag and returns the
// formula that bump commits for it.
func (f *fixture) bottles(tag string) string {
	source := githubtest.RenderedSource("ghist", tag, commit, archive)
	m := githubtest.Manifest(source)
	data, err := json.Marshal(m)
	if err != nil {
		f.t.Fatal(err)
	}
	f.srv.Bottles(tap, "ghist-"+source.Version, githubtest.BottleRelease(m, data), data)

	return githubtest.Bottled(tap, source, m)
}

func contentsPath(ref string) string {
	return "/repos/" + tap + "/contents/Formula/ghist.rb?ref=" + ref
}

const (
	updateTag    = "v" + newest
	updateBranch = "release/ghist-" + newest
	updateOlder  = "release/ghist-0.20261010.3"
)

func (f *fixture) serveUpdate() {
	f.tags("v0.20261010.1", "v0.20261010.9", updateTag, "v0.20261010.99-rc1", "v1.0", "v0.29991231.1", "v0.20261301.1")
	f.onMain("0.20261010.9")
	f.pulls(
		openPull(5, updateOlder, tap, nil),
		openPull(6, "release/freshl-0.20261010.99", tap, nil),
		openPull(7, "release/ghist-0.20261010.99", "stranger/homebrew-tap", nil),
		openPull(8, "feature", tap, nil),
	)
	f.srv.Source("ghist", updateTag, commit, archive)
	f.bottles(updateTag)
	f.srv.On("GET", "/repos/"+tap+"/git/ref/heads/"+updateBranch, githubtest.NotFound)
	f.srv.On("GET", "/repos/"+tap+"/git/ref/heads/main", githubtest.Response{
		Body: map[string]any{"object": map[string]string{"type": "commit", "sha": "main-tip"}},
	})
	f.srv.On("POST", "/repos/"+tap+"/git/refs", githubtest.Response{Status: http.StatusCreated})
	f.srv.On("GET", contentsPath("release%2Fghist-"+newest), githubtest.NotFound)
	f.srv.On("PUT", "/repos/"+tap+"/contents/Formula/ghist.rb", githubtest.Response{Status: http.StatusCreated})
	f.srv.On("POST", "/repos/"+tap+"/pulls", githubtest.Response{
		Status: http.StatusCreated, Body: openPull(9, updateBranch, tap, nil),
	})
	f.srv.On("POST", "/graphql", githubtest.Response{Body: map[string]any{"data": map[string]any{}}})
	f.srv.On("PATCH", "/repos/"+tap+"/pulls/5", githubtest.Response{})
	f.srv.On("DELETE", "/repos/"+tap+"/git/refs/heads/"+updateOlder, githubtest.Response{Status: http.StatusNoContent})
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const (
		tag    = updateTag
		branch = updateBranch
		older  = updateOlder
	)
	f.serveUpdate()

	if err := f.run("ghist"); err != nil {
		t.Fatal(err)
	}

	f.requireLog(
		"GET /repos/shields/ghist/git/matching-refs/tags/v0.?per_page=100",
		"GET "+contentsPath("main"),
		"GET /repos/"+tap+"/pulls?state=open&per_page=100",
		"GET /repos/shields/ghist/git/ref/tags/"+tag,
		"GET /repos/shields/ghist/contents/packaging/homebrew/formula.rb.in?ref="+commit,
		"GET web:/shields/ghist/archive/refs/tags/"+tag+".tar.gz",
		"GET /repos/"+tap+"/releases/tags/ghist-"+newest,
		"GET web:/"+tap+"/releases/download/ghist-"+newest+"/bottles.json",
		"PATCH /repos/"+tap+"/pulls/5",
		"DELETE /repos/"+tap+"/git/refs/heads/"+older,
		"GET /repos/"+tap+"/git/ref/heads/"+branch,
		"GET /repos/"+tap+"/git/ref/heads/main",
		"POST /repos/"+tap+"/git/refs",
		"GET "+contentsPath("release%2Fghist-"+newest),
		"PUT /repos/"+tap+"/contents/Formula/ghist.rb",
		"POST /repos/"+tap+"/pulls",
		"POST /graphql",
	)
	calls := f.srv.Calls()
	for _, i := range []int{0, 3, 4, 5, 6, 7} {
		if got := calls[i].Header.Get("Authorization"); !calls[i].Web && got != "Bearer "+githubtest.SourceToken {
			t.Errorf("%s read the source with %q", calls[i], got)
		}
	}
	for _, i := range []int{1, 2, 8, 9, 10, 11, 12, 13, 14, 15, 16} {
		if got := calls[i].Header.Get("Authorization"); got != "Bearer "+githubtest.TapToken {
			t.Errorf("%s wrote to the tap with %q", calls[i], got)
		}
	}

	requireJSON(t, calls[12].Body, map[string]string{"ref": "refs/heads/" + branch, "sha": "main-tip"})
	var put map[string]string
	if err := json.Unmarshal(calls[14].Body, &put); err != nil {
		t.Fatal(err)
	}
	content, err := base64.StdEncoding.DecodeString(put["content"])
	if err != nil || string(content) != f.bottles(tag) || !strings.Contains(string(content), "  bottle do\n") {
		t.Errorf("committed %q, %v", content, err)
	}
	if put["branch"] != branch || put["message"] != "Update ghist to "+newest || put["sha"] != "" {
		t.Errorf("commit request = %v", put)
	}
	requireJSON(t, calls[15].Body, map[string]string{
		"title": "Update ghist to " + newest, "head": branch, "base": "main",
		"body": "Tag https://msrl.dev/ghist/releases/tag/" + tag,
	})
	var graphql struct {
		Variables map[string]string `json:"variables"`
	}
	if err := json.Unmarshal(calls[16].Body, &graphql); err != nil || graphql.Variables["id"] != "node"+branch {
		t.Errorf("auto-merge request = %s, %v", calls[16].Body, err)
	}
	requireJSON(t, calls[8].Body, map[string]string{"state": "closed"})
}

func TestWriteFailureStopsTheProject(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, method, path, want string }{
		{"close", "PATCH", "/repos/" + tap + "/pulls/5", "close pull request #5"},
		{
			"delete branch", "DELETE", "/repos/" + tap + "/git/refs/heads/" + updateOlder,
			"delete branch " + updateOlder,
		},
		{"create branch", "POST", "/repos/" + tap + "/git/refs", "create branch " + updateBranch},
		{
			"commit", "PUT", "/repos/" + tap + "/contents/Formula/ghist.rb",
			"commit Formula/ghist.rb to " + updateBranch,
		},
		{"open", "POST", "/repos/" + tap + "/pulls", "open pull request for " + updateBranch},
		{"auto-merge", "POST", "/graphql", "enable auto-merge on pull request #9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.serveUpdate()
			f.srv.On(tc.method, tc.path, githubtest.Response{
				Status: http.StatusInternalServerError, Body: map[string]string{"message": "boom"},
			})

			err := f.run("ghist")

			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want one containing %q", err, tc.want)
			}
			if log := f.srv.Log(); log[len(log)-1] != tc.method+" "+tc.path {
				t.Errorf("requests continued after the failure: %q", log)
			}
		})
	}
}

func requireJSON(t *testing.T, got []byte, want map[string]string) {
	t.Helper()
	var decoded map[string]string
	if err := json.Unmarshal(got, &decoded); err != nil || !maps.Equal(decoded, want) {
		t.Errorf("request body = %s, want %v (%v)", got, want, err)
	}
}

func TestNewFormula(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const tag = "v0.20261010.1"
	f.tags(tag)
	f.onMain("")
	f.pulls()
	f.srv.Source("ghist", tag, commit, archive)
	f.bottles(tag)
	f.srv.On("GET", "/repos/"+tap+"/git/ref/heads/release/ghist-0.20261010.1", githubtest.Response{})
	f.srv.On("GET", contentsPath("release%2Fghist-0.20261010.1"), githubtest.NotFound)
	f.srv.On("PUT", "/repos/"+tap+"/contents/Formula/ghist.rb", githubtest.Response{Status: http.StatusCreated})
	f.srv.On("POST", "/repos/"+tap+"/pulls", githubtest.Response{
		Status: http.StatusCreated, Body: openPull(1, "release/ghist-0.20261010.1", tap, nil),
	})
	f.srv.On("POST", "/graphql", githubtest.Response{
		Body: map[string]any{"errors": []map[string]string{{"message": "auto-merge is off"}}},
	})

	err := f.run("ghist")

	if err == nil || !strings.Contains(err.Error(), "auto-merge is off") {
		t.Errorf("a GraphQL error was not reported: %v", err)
	}
	calls := f.srv.Calls()
	var title struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(calls[len(calls)-2].Body, &title); err != nil || title.Title != "Add ghist 0.20261010.1" {
		t.Errorf("pull request title = %q, %v", title.Title, err)
	}
}

func TestNothingToDo(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, onMain, log string
		tags              []string
	}{
		{"current", "0.20261010.1", "nothing to do for 0.20261010.1", []string{"v0.20261010.1"}},
		{"main is newer", "0.20261010.2", "nothing to do for 0.20261010.1", []string{"v0.20261010.1"}},
		{"no tags", "", "ghist has no release tag", nil},
		{"no release tags", "", "ghist has no release tag", []string{"v0.20261010.1-rc1", "v0.1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.tags(tc.tags...)
			want := []string{"GET /repos/shields/ghist/git/matching-refs/tags/v0.?per_page=100"}
			if tc.onMain != "" {
				f.onMain(tc.onMain)
				want = append(want, "GET "+contentsPath("main"))
			}

			if err := f.run("ghist"); err != nil {
				t.Fatal(err)
			}

			f.requireLog(want...)
			if !strings.Contains(f.out.String(), tc.log) {
				t.Errorf("log %q does not contain %q", f.out.String(), tc.log)
			}
		})
	}
}

func TestNewerPullRequestOpen(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.tags("v0.20261010.1")
	f.onMain("")
	f.pulls(openPull(4, "release/ghist-0.20261010.2", tap, nil))

	if err := f.run("ghist"); err != nil {
		t.Fatal(err)
	}

	f.requireLog(
		"GET /repos/shields/ghist/git/matching-refs/tags/v0.?per_page=100",
		"GET "+contentsPath("main"),
		"GET /repos/"+tap+"/pulls?state=open&per_page=100",
	)
}

func TestRerunFinishesAutoMerge(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const (
		tag    = "v0.20261010.1"
		branch = "release/ghist-0.20261010.1"
	)
	f.tags(tag)
	f.onMain("")
	f.pulls(openPull(3, branch, tap, nil))
	f.srv.Source("ghist", tag, commit, archive)
	rendered := f.bottles(tag)
	f.srv.On("GET", "/repos/"+tap+"/git/ref/heads/"+branch, githubtest.Response{})
	f.srv.On("GET", contentsPath("release%2Fghist-0.20261010.1"), githubtest.Response{
		Body: map[string]string{"sha": "blob", "content": wrap(base64.StdEncoding.EncodeToString([]byte(rendered)))},
	})
	f.srv.On("POST", "/graphql", githubtest.Response{Body: "{}"})

	if err := f.run("ghist"); err != nil {
		t.Fatal(err)
	}

	requests := f.srv.Log()
	if got := requests[len(requests)-1]; got != "POST /graphql" {
		t.Errorf("last request = %q", got)
	}
	for _, request := range requests {
		if strings.HasPrefix(request, "PUT ") || strings.HasPrefix(request, "POST /repos/") {
			t.Errorf("rerun repeated %q", request)
		}
	}
}

func TestRerunUpdatesChangedCommit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const (
		tag    = "v0.20261010.1"
		branch = "release/ghist-0.20261010.1"
	)
	f.tags(tag)
	f.onMain("")
	f.pulls(openPull(3, branch, tap, map[string]string{"merge_method": "squash"}))
	f.srv.Source("ghist", tag, commit, archive)
	f.bottles(tag)
	f.srv.On("GET", "/repos/"+tap+"/git/ref/heads/"+branch, githubtest.Response{})
	f.srv.On("GET", contentsPath("release%2Fghist-0.20261010.1"), githubtest.Response{
		Body: map[string]string{"sha": "blob", "content": base64.StdEncoding.EncodeToString([]byte("stale"))},
	})
	f.srv.On("PUT", "/repos/"+tap+"/contents/Formula/ghist.rb", githubtest.Response{})

	if err := f.run("ghist"); err != nil {
		t.Fatal(err)
	}

	calls := f.srv.Calls()
	var put map[string]string
	if err := json.Unmarshal(calls[len(calls)-1].Body, &put); err != nil || put["sha"] != "blob" {
		t.Errorf("update request = %s, %v", calls[len(calls)-1].Body, err)
	}
	if strings.Contains(strings.Join(f.srv.Log(), "\n"), "graphql") {
		t.Error("auto-merge was enabled again")
	}
}

func wrap(encoded string) string {
	return encoded[:10] + "\n" + encoded[10:] + "\n"
}

func TestFailureDoesNotStopOtherProjects(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.srv.On("GET", "/repos/shields/broken/git/matching-refs/tags/v0.?per_page=100",
		githubtest.Response{Status: http.StatusInternalServerError, Body: map[string]string{"message": "boom"}})
	f.tags("v0.20261010.1")
	f.onMain("0.20261010.1")

	err := f.run("broken", "ghist")

	if err == nil || !strings.HasPrefix(err.Error(), "broken: ") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("error = %v", err)
	}
	if got := f.srv.Log(); len(got) != 3 || !strings.Contains(got[1], "/shields/ghist/") {
		t.Errorf("ghist was not processed after broken failed: %q", got)
	}
}

func TestWaitsForTheBottles(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serveUpdate()
	f.srv.On("GET", "/repos/"+tap+"/releases/tags/ghist-"+newest, githubtest.NotFound)

	if err := f.run("ghist"); err != nil {
		t.Fatal(err)
	}

	requests := f.srv.Log()
	if got := requests[len(requests)-1]; got != "GET /repos/"+tap+"/releases/tags/ghist-"+newest {
		t.Errorf("requests continued without the bottles: %q", requests)
	}
	if !strings.Contains(f.out.String(), "waiting for release ghist-"+newest) {
		t.Errorf("log = %q", f.out)
	}
}

func TestRejectsAManifestOfAnotherSource(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serveUpdate()
	source := githubtest.RenderedSource("ghist", updateTag, commit, archive)
	m := githubtest.Manifest(source)
	m.Revision = strings.Repeat("b", 40)
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	f.srv.Bottles(tap, "ghist-"+newest, githubtest.BottleRelease(m, data), data)

	err = f.run("ghist")

	if err == nil || !strings.Contains(err.Error(), "describes ghist "+newest+" ("+m.Revision) {
		t.Errorf("error = %v", err)
	}
	if requests := f.srv.Log(); !strings.HasSuffix(requests[len(requests)-1], "/bottles.json") {
		t.Errorf("requests continued after the failure: %q", requests)
	}
}
