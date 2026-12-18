// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

package guard_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"msrl.dev/homebrew-tap/internal/actions"
	"msrl.dev/homebrew-tap/internal/bottle"
	"msrl.dev/homebrew-tap/internal/githubtest"
	"msrl.dev/homebrew-tap/internal/guard"
)

const (
	tap      = "shields/homebrew-tap"
	commit   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	headSHA  = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	released = "0.20261010.2"
	previous = "0.20261010.1"
)

var archive = []byte("archive bytes")

type file struct {
	Filename string `json:"filename"`
	Status   string `json:"status"`
}

// scenario is a pull request for a pulled project that the guard accepts;
// tests change one thing and expect it to be rejected.
type scenario struct {
	author, branch string
	files          []file
	head           string
	// currentHead is the head of the pull request when the guard looks.
	currentHead string
	// onMain is the version on the tap's main branch; empty means no formula.
	onMain string
	// mainText replaces the formula text on main.
	mainText string
	// failing names the request that GitHub answers with an error: files, pull,
	// head, main, tag, or release.
	failing string
	// bottles changes the manifest before the release is made from it, release
	// changes the release, and manifest replaces the bottles.json it serves.
	bottles  func(*bottle.Manifest)
	release  func(*bottle.Release)
	manifest []byte
	// unpublished serves no bottle release.
	unpublished bool
	// gh is the gh program; empty means one that accepts every attestation.
	gh string
}

var (
	source   = githubtest.RenderedSource("ghist", "v"+released, commit, archive)
	manifest = githubtest.Manifest(source)
)

func manifestJSON(t *testing.T, m bottle.Manifest) []byte {
	t.Helper()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

// fakeGH links a gh that appends its arguments to calls and exits with status.
func fakeGH(t *testing.T, status int) (program, calls string) {
	t.Helper()
	// The script is committed and only linked: on Linux, executing a file that
	// a parallel test's fork still holds open for writing fails with ETXTBSY
	// (go.dev/issue/22315).
	script, err := filepath.Abs(filepath.Join("testdata", "gh.sh"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	program, calls = filepath.Join(dir, "gh"), filepath.Join(dir, "calls")
	if err = os.Symlink(script, program); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "status"), []byte(strconv.Itoa(status)), 0o600); err != nil {
		t.Fatal(err)
	}

	return program, calls
}

func valid() scenario {
	return scenario{
		author:      "shields-homebrew-tap[bot]",
		branch:      "release/ghist-" + released,
		files:       []file{{Filename: "Formula/ghist.rb", Status: "modified"}},
		currentHead: headSHA,
		head:        githubtest.Bottled(tap, source, manifest),
		onMain:      previous,
	}
}

func urlLine(name, version string) string {
	return `  url "https://github.com/shields/` + name + `/archive/refs/tags/v` + version + `.tar.gz"` + "\n"
}

func caskText(version string) string {
	return "cask \"typefaceoff\" do\n  version \"" + version + "\"\n  sha256 \"" + strings.Repeat("0", 64) + "\"\nend\n"
}

func (s scenario) run(t *testing.T) (*githubtest.Server, string, error) {
	t.Helper()
	srv := githubtest.New(t)
	env := srv.Env()
	env["GITHUB_REPOSITORY"] = tap
	env["PR_NUMBER"] = "12"
	env["PR_AUTHOR"] = s.author
	env["PR_HEAD_REF"] = s.branch
	env["PR_HEAD_SHA"] = headSHA
	env["TAP_GH"] = s.gh
	if s.gh == "" {
		env["TAP_GH"], _ = fakeGH(t, 0)
	}
	out := &bytes.Buffer{}
	job := &actions.Job{Getenv: func(key string) string { return env[key] }, Log: log.New(out, "", 0)}

	name, dir := "ghist", "Formula"
	switch {
	case strings.HasPrefix(s.branch, "release/mute-on-lock-"):
		name = "mute-on-lock"
	case strings.HasPrefix(s.branch, "release/typefaceoff-"):
		name, dir = "typefaceoff", "Casks"
	default:
	}
	path := "/repos/" + tap + "/contents/" + dir + "/" + name + ".rb?ref="
	srv.On("GET", "/repos/"+tap+"/pulls/12/files?per_page=100", githubtest.Response{Body: s.files})
	srv.On("GET", "/repos/"+tap+"/pulls/12", githubtest.Response{
		Body: map[string]any{"head": map[string]string{"sha": s.currentHead}},
	})
	srv.On("GET", path+headSHA, githubtest.Response{Body: s.head})
	switch {
	case s.mainText != "":
		srv.On("GET", path+"main", githubtest.Response{Body: s.mainText})
	case s.onMain == "":
		srv.On("GET", path+"main", githubtest.NotFound)
	case name == "typefaceoff":
		srv.On("GET", path+"main", githubtest.Response{Body: caskText(s.onMain)})
	default:
		srv.On("GET", path+"main", githubtest.Response{Body: urlLine(name, s.onMain)})
	}
	srv.Source("ghist", "v"+released, commit, archive)
	m := githubtest.Manifest(source)
	m.Bottles = slices.Clone(m.Bottles)
	if s.bottles != nil {
		s.bottles(&m)
	}
	data := manifestJSON(t, m)
	rel := githubtest.BottleRelease(m, data)
	if s.manifest != nil {
		data = s.manifest
	}
	if s.release != nil {
		s.release(&rel)
	}
	srv.Bottles(tap, "ghist-"+released, rel, data)
	if s.unpublished {
		srv.On("GET", "/repos/"+tap+"/releases/tags/ghist-"+released, githubtest.NotFound)
	}
	srv.OnWeb("/shields/mute-on-lock/releases/download/v"+released+"/mute-on-lock.rb",
		githubtest.Response{Body: urlLine("mute-on-lock", released)})
	srv.OnWeb("/shields/mute-on-lock/releases/download/v"+previous+"/mute-on-lock.rb",
		githubtest.Response{Body: urlLine("mute-on-lock", released)})
	routes := map[string]string{
		"files":   "/repos/" + tap + "/pulls/12/files?per_page=100",
		"pull":    "/repos/" + tap + "/pulls/12",
		"head":    path + headSHA,
		"main":    path + "main",
		"tag":     "/repos/shields/ghist/git/ref/tags/v" + released,
		"release": "/repos/" + tap + "/releases/tags/ghist-" + released,
	}
	if route, ok := routes[s.failing]; ok {
		srv.On("GET", route, githubtest.Response{
			Status: http.StatusInternalServerError, Body: map[string]string{"message": "boom"},
		})
	}

	err := guard.Run(t.Context(), job)

	return srv, out.String(), err
}

func TestAccepts(t *testing.T) {
	t.Parallel()
	mute := valid()
	mute.branch = "release/mute-on-lock-" + released
	mute.files = []file{{Filename: "Formula/mute-on-lock.rb", Status: "modified"}}
	mute.head = urlLine("mute-on-lock", released)
	cask := valid()
	cask.branch = "release/typefaceoff-" + released
	cask.files = []file{{Filename: "Casks/typefaceoff.rb", Status: "modified"}}
	cask.head = strings.Replace(caskText(released), strings.Repeat("0", 64), strings.Repeat("a", 64), 1)
	added := valid()
	added.files[0].Status = "added"
	added.onMain = ""
	human := valid()
	human.author = "shields"

	for name, s := range map[string]scenario{
		"update": valid(), "new formula": added, "release branch of a person": human, "mute-on-lock": mute, "cask": cask,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, out, err := s.run(t); err != nil || !strings.Contains(out, "verified") {
				t.Errorf("rejected: %v\n%s", err, out)
			}
		})
	}
}

func TestOtherPullRequestsPass(t *testing.T) {
	t.Parallel()
	s := valid()
	s.author, s.branch = "shields", "feature"
	srv, out, err := s.run(t)
	if err != nil || len(srv.Calls()) != 0 || !strings.Contains(out, "not a release pull request") {
		t.Errorf("err = %v, requests = %q, log = %q", err, srv.Log(), out)
	}
}

func TestRejects(t *testing.T) {
	t.Parallel()
	change := func(modify func(*scenario)) scenario {
		s := valid()
		modify(&s)

		return s
	}
	mute := func(modify func(*scenario)) scenario {
		return change(func(s *scenario) {
			s.branch = "release/mute-on-lock-" + released
			s.files = []file{{Filename: "Formula/mute-on-lock.rb", Status: "modified"}}
			s.head = urlLine("mute-on-lock", released)
			modify(s)
		})
	}
	cask := func(modify func(*scenario)) scenario {
		return change(func(s *scenario) {
			s.branch = "release/typefaceoff-" + released
			s.files = []file{{Filename: "Casks/typefaceoff.rb", Status: "modified"}}
			s.head = caskText(released)
			modify(s)
		})
	}
	for name, tc := range map[string]struct {
		s    scenario
		want string
	}{
		"bot with another branch": {change(func(s *scenario) { s.branch = "feature" }), "is not release/<name>-<version>"},
		"unknown project": {
			change(func(s *scenario) { s.branch = "release/other-" + released }), "not a known project",
		},
		"two files": {change(func(s *scenario) {
			s.files = append(s.files, file{Filename: "README.md", Status: "modified"})
		}), "the only change"},
		"head moved":      {change(func(s *scenario) { s.currentHead = commit }), "head of the pull request moved"},
		"no files":        {change(func(s *scenario) { s.files = nil }), "the only change"},
		"another formula": {change(func(s *scenario) { s.files[0].Filename = "Formula/freshl.rb" }), "the only change"},
		"deleted":         {change(func(s *scenario) { s.files[0].Status = "removed" }), "the only change"},
		"renamed":         {change(func(s *scenario) { s.files[0].Status = "renamed" }), "the only change"},
		"tampered formula": {change(func(s *scenario) {
			s.head = strings.Replace(s.head, "license", "license \"GPL\"\n  # license", 1)
		}), "differs from the formula"},
		"bottle added": {change(func(s *scenario) {
			s.head = strings.Replace(s.head, "  license", "  bottle do\n  end\n  license", 1)
		}), "differs from the formula"},
		"another version": {change(func(s *scenario) {
			s.head = githubtest.Rendered("ghist", "v"+previous, commit, archive)
		}), "differs from the formula"},
		"not newer":              {change(func(s *scenario) { s.onMain = released }), "is not newer"},
		"older":                  {change(func(s *scenario) { s.onMain = "0.20261010.3" }), "is not newer"},
		"mute-on-lock differs":   {mute(func(s *scenario) { s.head += "# extra\n" }), "differs from the formula"},
		"mute-on-lock not newer": {mute(func(s *scenario) { s.onMain = released }), "is not newer"},
		"cask not newer":         {cask(func(s *scenario) { s.onMain = released }), "is not newer"},
		"cask older":             {cask(func(s *scenario) { s.onMain = "0.20261010.3" }), "is not newer"},
		"cask another version": {cask(func(s *scenario) {
			s.head = caskText(previous)
		}), "is not version"},
		"cask without version": {cask(func(s *scenario) {
			s.head = "cask \"typefaceoff\" do\nend\n"
		}), "is not version"},
		"cask two versions": {cask(func(s *scenario) {
			s.head += "  version \"" + released + "\"\n"
		}), "is not version"},
		"cask with a formula": {cask(func(s *scenario) {
			s.files = append(s.files, file{Filename: "Formula/ghist.rb", Status: "modified"})
		}), "the only change"},
		"formula branch changing the cask": {change(func(s *scenario) {
			s.files[0].Filename = "Casks/typefaceoff.rb"
		}), "the only change"},
		"cask deleted": {cask(func(s *scenario) { s.files[0].Status = "removed" }), "the only change"},
		"cask not on main": {cask(func(s *scenario) {
			s.files[0].Status = "added"
			s.onMain = ""
		}), "is not on main"},
		"cask with a stanza": {cask(func(s *scenario) {
			s.head = strings.Replace(s.head, "end\n", "  depends_on formula: \"bash\"\nend\n", 1)
		}), "changes more than its version and sha256 lines"},
		"cask without a checksum": {cask(func(s *scenario) {
			s.head = "cask \"typefaceoff\" do\n  version \"" + released + "\"\nend\n"
		}), "changes more than its version and sha256 lines"},
		"mute-on-lock another version": {mute(func(s *scenario) {
			s.branch = "release/mute-on-lock-" + previous
		}), "is not version"},
		"no bottle release": {change(func(s *scenario) { s.unpublished = true }), "is not published"},
		"draft bottle release": {change(func(s *scenario) {
			s.release = func(r *bottle.Release) { r.Draft = true }
		}), "is a draft"},
		"mutable bottle release": {change(func(s *scenario) {
			s.release = func(r *bottle.Release) { r.Immutable = false }
		}), "is not immutable"},
		"bottle release by the app": {change(func(s *scenario) {
			s.release = func(r *bottle.Release) { r.Author.Login = "shields-homebrew-tap[bot]" }
		}), "was created by shields-homebrew-tap[bot]"},
		"bottle release with another tag": {change(func(s *scenario) {
			s.release = func(r *bottle.Release) { r.TagName = "ghist-" + previous }
		}), "has the tag"},
		"extra asset": {change(func(s *scenario) {
			s.release = func(r *bottle.Release) { r.Assets = append(r.Assets, bottle.Asset{Name: "x", State: "uploaded"}) }
		}), "has 5 assets"},
		"renamed asset": {change(func(s *scenario) {
			s.release = func(r *bottle.Release) { r.Assets[1].Name = "ghist.tar.gz" }
		}), "unexpected asset ghist.tar.gz"},
		"bottle asset digest": {change(func(s *scenario) {
			s.release = func(r *bottle.Release) { r.Assets[2].Digest = "sha256:" + strings.Repeat("f", 64) }
		}), "asset ghist-" + released + ".arm64_linux.bottle.tar.gz is uploaded with digest"},
		"asset not uploaded": {change(func(s *scenario) {
			s.release = func(r *bottle.Release) { r.Assets[1].State = "starter" }
		}), "is starter"},
		"manifest swapped": {change(func(s *scenario) {
			s.manifest = []byte(strings.Replace(string(manifestJSON(t, manifest)), `"1111`, `"ffff`, 1))
		}), "asset bottles.json is uploaded with digest"},
		"manifest of another revision": {change(func(s *scenario) {
			s.bottles = func(m *bottle.Manifest) { m.Revision = headSHA }
		}), "describes ghist " + released + " (" + headSHA},
		"manifest of another source": {change(func(s *scenario) {
			s.bottles = func(m *bottle.Manifest) { m.SourceSHA256 = strings.Repeat("0", 64) }
		}), "describes"},
		"bottles out of order": {change(func(s *scenario) {
			s.bottles = func(m *bottle.Manifest) { m.Bottles[0], m.Bottles[1] = m.Bottles[1], m.Bottles[0] }
		}), "bottle 0 is for \"arm64_linux\""},
		"bottle missing": {change(func(s *scenario) {
			s.bottles = func(m *bottle.Manifest) { m.Bottles = m.Bottles[:2] }
		}), "has 2 bottles"},
		"bottle cellar": {change(func(s *scenario) {
			s.bottles = func(m *bottle.Manifest) { m.Bottles[1].Cellar = "/home/linuxbrew/.linuxbrew/Cellar" }
		}), "has cellar"},
		"manifest field": {change(func(s *scenario) {
			s.manifest = []byte(`{"name":"ghist","rebuild":1}`)
			s.release = func(r *bottle.Release) {
				sum := sha256.Sum256([]byte(`{"name":"ghist","rebuild":1}`))
				r.Assets[0].Digest = "sha256:" + hex.EncodeToString(sum[:])
			}
		}), "unknown"},
		"unattested manifest": {change(func(s *scenario) { s.gh, _ = fakeGH(t, 1) }), "is not attested"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, _, err := tc.s.run(t)
			if err == nil || !strings.HasPrefix(err.Error(), "Release pull request rejected: ") ||
				!strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want rejection containing %q", err, tc.want)
			}
		})
	}
}

func TestUnreadableMainFails(t *testing.T) {
	t.Parallel()
	s := valid()
	s.mainText = "not a formula\n"
	if _, _, err := s.run(t); err == nil || strings.Contains(err.Error(), "rejected") {
		t.Errorf("error = %v; an unreadable base is a failure of the guard, not a rejection", err)
	}
}

func TestGitHubErrorsFailTheGuard(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		failing, want string
		rejected      bool
	}{
		"changed files":  {"files", "cannot list the changed files", true},
		"pull request":   {"pull", "cannot read the pull request", true},
		"head":           {"head", "cannot read Formula/ghist.rb at " + headSHA, true},
		"main":           {"main", "read Formula/ghist.rb on main", false},
		"source tag":     {"tag", "resolve tag v" + released + " of shields/ghist", true},
		"bottle release": {"release", "read release ghist-" + released + " of " + tap, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := valid()
			s.failing = tc.failing

			_, out, err := s.run(t)

			if err == nil || !strings.Contains(err.Error(), tc.want) ||
				strings.HasPrefix(err.Error(), "Release pull request rejected: ") != tc.rejected {
				t.Errorf("error = %v, want one containing %q (a rejection: %t)\n%s", err, tc.want, tc.rejected, out)
			}
		})
	}
}

func TestVerifiesTheAttestation(t *testing.T) {
	t.Parallel()
	s := valid()
	var calls string
	s.gh, calls = fakeGH(t, 0)
	if _, out, err := s.run(t); err != nil {
		t.Fatalf("rejected: %v\n%s", err, out)
	}
	data, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Fields(string(data))
	want := []string{
		"attestation", "verify", "bottles.json", "--repo", tap, "--signer-workflow", tap + "/.github/workflows/bottle.yml",
		"--source-ref", "refs/heads/main", "--deny-self-hosted-runners",
	}
	if len(args) != len(want) || filepath.Base(args[2]) != want[2] {
		t.Fatalf("gh %q, want %q", args, want)
	}
	args[2] = filepath.Base(args[2])
	if !slices.Equal(args, want) {
		t.Errorf("gh %q, want %q", args, want)
	}
}
