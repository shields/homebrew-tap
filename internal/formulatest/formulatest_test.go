// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

package formulatest

import (
	"bytes"
	"context"
	"errors"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"msrl.dev/homebrew-tap/internal/actions"
	"msrl.dev/homebrew-tap/internal/githubtest"
)

const (
	v1       = "0.20261010.1"
	v2       = "0.20261010.2"
	revision = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

var fakeExe = sync.OnceValue(func() string {
	path, err := filepath.Abs("testdata/fake.sh")
	if err != nil {
		panic(err)
	}

	return path
})

// logBuffer is the job log. It cancels the run when cancelOn appears in it.
type logBuffer struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	cancelOn string
	cancel   context.CancelFunc
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, err := b.buf.Write(p)
	if b.cancelOn != "" && strings.Contains(b.buf.String(), b.cancelOn) {
		b.cancel()
	}

	return n, err
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// tap is a tap repository in a temporary directory with a mock Homebrew and a
// fake GitHub. The formulae are the pulled ones; the tag of ghist is annotated.
type tap struct {
	t    *testing.T
	root string
	dir  string
	srv  *githubtest.Server
	env  map[string]string
	out  *logBuffer
}

func newTap(t *testing.T) *tap {
	t.Helper()
	a := &tap{t: t, root: t.TempDir(), dir: t.TempDir(), srv: githubtest.New(t), out: &logBuffer{}}
	for _, dir := range []string{"bin", "versions"} {
		a.must(os.MkdirAll(filepath.Join(a.root, dir), 0o750))
	}
	a.must(os.Symlink(fakeExe(), filepath.Join(a.root, "bin", "brew")))
	for _, name := range []string{"ghist", "freshl", "mute-on-lock"} {
		a.must(os.MkdirAll(filepath.Join(a.root, "prefix", name, "bin"), 0o750))
		a.must(os.Symlink(fakeExe(), filepath.Join(a.root, "prefix", name, "bin", name)))
	}
	a.env = a.srv.Env()
	a.env["TAP_BREW"] = filepath.Join(a.root, "bin", "brew")
	a.git("init", "--quiet")
	a.write("README.md", "Test tap\n")

	return a
}

func (a *tap) must(err error) {
	a.t.Helper()
	if err != nil {
		a.t.Fatal(err)
	}
}

func (a *tap) write(path, content string) {
	a.t.Helper()
	full := filepath.Join(a.dir, path)
	a.must(os.MkdirAll(filepath.Dir(full), 0o750))
	a.must(os.WriteFile(full, []byte(content), 0o600))
}

func (a *tap) mock(name, content string) {
	a.t.Helper()
	a.must(os.WriteFile(filepath.Join(a.root, name), []byte(content), 0o600))
}

func (a *tap) git(args ...string) {
	a.t.Helper()
	cmd := exec.CommandContext(a.t.Context(), "git", append([]string{
		"-c", "user.name=Tests", "-c", "user.email=tests@example.invalid", "-c", "commit.gpgsign=false",
		"-c", "init.defaultBranch=main", "-c", "core.hooksPath=/dev/null",
	}, args...)...)
	cmd.Dir = a.dir
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(e string) bool { return strings.HasPrefix(e, "GIT_") }),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		a.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (a *tap) base() {
	a.t.Helper()
	a.git("add", "-A")
	a.git("commit", "--quiet", "--allow-empty", "--message", "Base")
	a.git("update-ref", "refs/remotes/origin/main", "HEAD")
}

func (a *tap) commit() {
	a.t.Helper()
	a.git("add", "-A")
	a.git("commit", "--quiet", "--allow-empty", "--message", "Change")
}

func (a *tap) fixture(name, version string) {
	a.t.Helper()
	text := "class Test < Formula\n" +
		"  url \"https://github.com/shields/" + name + "/archive/refs/tags/v" + version + ".tar.gz\"\n" +
		"  sha256 \"" + strings.Repeat("c", 64) + "\"\n  resource \"dependency\" do\n" +
		"    url \"https://github.com/shields/dependency/archive/refs/tags/v1.tar.gz\"\n" +
		"    sha256 \"" + strings.Repeat("e", 64) + "\"\n  end\n"
	a.write("Formula/"+name+".rb", text+"end\n")
	a.mock("versions/"+name, version+" ("+revision+")\n")

	tag := "v" + version
	object := map[string]string{"type": "commit", "sha": revision}
	if name == "ghist" {
		a.srv.On("GET", "/repos/shields/ghist/git/tags/annotated",
			githubtest.Response{Body: map[string]any{"object": object}})
		object = map[string]string{"type": "tag", "sha": "annotated"}
	}
	a.srv.On("GET", "/repos/shields/"+name+"/git/ref/tags/"+tag,
		githubtest.Response{Body: map[string]any{"object": object}})
}

func (a *tap) run(vars ...string) error {
	a.t.Helper()
	ctx, cancel := context.WithCancel(a.t.Context())
	defer cancel()
	a.out.cancel = cancel
	env := maps.Clone(a.env)
	for _, v := range vars {
		name, value, _ := strings.Cut(v, "=")
		env[name] = value
	}
	job := &actions.Job{Getenv: func(key string) string { return env[key] }, Dir: a.dir, Log: log.New(a.out, "", 0)}

	return Run(ctx, job)
}

func (a *tap) brewCalls() []string {
	var calls []string
	for line := range strings.Lines(a.out.String()) {
		if call, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "brew "); ok {
			calls = append(calls, call)
		}
	}

	return calls
}

func (a *tap) requireCalls(want ...string) {
	a.t.Helper()
	if got := a.brewCalls(); !slices.Equal(got, want) {
		a.t.Errorf("brew calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func (a *tap) requireError(err error, want string) {
	a.t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		a.t.Errorf("error = %v, want one containing %q\nlog:\n%s", err, want, a.out)
	}
}

func TestVerifiesPulledFormulae(t *testing.T) {
	t.Parallel()
	a := newTap(t)
	a.fixture("ghist", v1)
	a.fixture("freshl", v1)
	a.commit()

	if err := a.run("TAP_TEST_ALL=1"); err != nil {
		t.Fatalf("%v\n%s", err, a.out)
	}

	a.requireCalls(
		"list --versions shields/tap/freshl",
		"audit --strict --formula shields/tap/freshl",
		"install --build-from-source shields/tap/freshl",
		"--prefix shields/tap/freshl",
		"test shields/tap/freshl",
		"uninstall shields/tap/freshl",
		"list --versions shields/tap/ghist",
		"audit --strict --formula shields/tap/ghist",
		"install --build-from-source shields/tap/ghist",
		"--prefix shields/tap/ghist",
		"test shields/tap/ghist",
		"uninstall shields/tap/ghist",
	)
	want := []string{
		"GET /repos/shields/freshl/git/ref/tags/v" + v1,
		"GET /repos/shields/ghist/git/ref/tags/v" + v1,
		"GET /repos/shields/ghist/git/tags/annotated",
	}
	if got := a.srv.Log(); !slices.Equal(got, want) {
		t.Errorf("requests = %q, want %q", got, want)
	}
}

func TestRefusesInstalledFormula(t *testing.T) {
	t.Parallel()
	a := newTap(t)
	a.fixture("ghist", v1)
	a.commit()
	a.mock("installed", "ghist\n")

	a.requireError(a.run("TAP_TEST_ALL=1"), "requires a clean installation of shields/tap/ghist")
	a.requireCalls("list --versions shields/tap/ghist")
}

func TestListFailureOtherThanNotInstalledFails(t *testing.T) {
	t.Parallel()
	a := newTap(t)
	a.fixture("ghist", v1)
	a.commit()
	a.env["TAP_BREW"] = filepath.Join(a.root, "missing-brew")

	a.requireError(a.run("TAP_TEST_ALL=1"), "brew list --versions")
}

func TestListExitStatusOtherThanOneFails(t *testing.T) {
	t.Parallel()
	a := newTap(t)
	a.fixture("ghist", v1)
	a.commit()
	a.mock("fail", "list --versions")
	a.mock("status", "2")

	a.requireError(a.run("TAP_TEST_ALL=1"), "brew list --versions")
	a.requireCalls("list --versions shields/tap/ghist")
}

func TestBottledFormulaAndCasksAreNotSelected(t *testing.T) {
	t.Parallel()
	a := newTap(t)
	a.fixture("ghist", v1)
	a.base()
	a.write("Formula/mute-on-lock.rb", "class MuteOnLock < Formula\nend\n")
	a.write("Casks/typefaceoff.rb", "cask \"typefaceoff\" do\nend\n")
	a.commit()

	if err := a.run(); err != nil {
		t.Fatalf("%v\n%s", err, a.out)
	}
	a.requireCalls()
}

func TestUnknownFormulaFails(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, also string }{
		{"alone", ""},
		{"with a change that sorts before it", ".github/workflows/x.yml"},
		{"with a change that sorts after it", "docs/x.md"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := newTap(t)
			a.fixture("ghist", v1)
			a.base()
			a.write("Formula/other.rb", "class Other < Formula\nend\n")
			if tc.also != "" {
				a.write(tc.also, "x\n")
			}
			a.commit()

			a.requireError(a.run(), "Formula/other.rb is not a pulled formula")
			a.requireCalls()
		})
	}
}

func TestEverythingSkipsTheBottledFormula(t *testing.T) {
	t.Parallel()
	a := newTap(t)
	a.fixture("ghist", v1)
	a.write("Formula/mute-on-lock.rb", "class MuteOnLock < Formula\nend\n")
	a.commit()

	if err := a.run("TAP_TEST_ALL=1"); err != nil {
		t.Fatalf("%v\n%s", err, a.out)
	}
	for _, call := range a.brewCalls() {
		if strings.Contains(call, "mute-on-lock") {
			t.Errorf("brew call %q for the bottled formula", call)
		}
	}
}

func TestSelection(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(a *tap)
		vars   []string
		want   []string
	}{
		{"change outside Formula", func(a *tap) {
			a.write("Makefile", "all:\n")
			a.commit()
		}, nil, []string{"ghist"}},
		{"changed formula only", func(a *tap) {
			a.fixture("ghist", v2)
			a.commit()
		}, nil, []string{"ghist"}},
		{"untracked formula", func(a *tap) { a.fixture("freshl", v1) }, nil, []string{"freshl"}},
		{"uncommitted change", func(a *tap) { a.fixture("ghist", v2) }, nil, []string{"ghist"}},
		{"added and changed", func(a *tap) {
			a.fixture("ghist", v2)
			a.fixture("freshl", v1)
			a.commit()
		}, nil, []string{"freshl", "ghist"}},
		{"nothing changed", func(a *tap) { a.commit() }, nil, nil},
		{"removed formula", func(a *tap) {
			a.must(os.Remove(filepath.Join(a.dir, "Formula", "ghist.rb")))
			a.commit()
		}, nil, nil},
		{"everything", func(*tap) {}, []string{"TAP_TEST_ALL=1"}, []string{"ghist"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := newTap(t)
			a.fixture("ghist", v1)
			a.base()
			tc.change(a)

			if err := a.run(tc.vars...); err != nil {
				t.Fatalf("%v\n%s", err, a.out)
			}

			var audited []string
			for _, call := range a.brewCalls() {
				if name, ok := strings.CutPrefix(call, "audit --strict --formula shields/tap/"); ok {
					audited = append(audited, name)
				}
			}
			if !slices.Equal(audited, tc.want) {
				t.Errorf("audited %q, want %q", audited, tc.want)
			}
		})
	}
}

func TestNonRegularFormulaFails(t *testing.T) {
	t.Parallel()
	a := newTap(t)
	a.fixture("ghist", v1)
	a.base()
	a.must(os.Remove(filepath.Join(a.dir, "Formula", "ghist.rb")))
	a.must(os.Symlink(a.dir, filepath.Join(a.dir, "Formula", "ghist.rb")))
	a.commit()

	a.requireError(a.run(), "Formula/ghist.rb is not a regular file")
	a.requireCalls()
}

func TestMissingBase(t *testing.T) {
	t.Parallel()
	a := newTap(t)
	a.fixture("ghist", v1)
	a.commit()

	a.requireError(a.run(), "Missing base ref: refs/remotes/origin/main")
	a.requireCalls()
}

func TestDowngrade(t *testing.T) {
	t.Parallel()
	a := newTap(t)
	a.fixture("ghist", v2)
	a.base()
	a.fixture("ghist", v1)
	a.commit()

	a.requireError(a.run(), "Formula downgrade for ghist: "+v2+" to "+v1)
	a.requireCalls()
}

func TestBranchBehindBaseIsNotADowngrade(t *testing.T) {
	t.Parallel()
	a := newTap(t)
	a.fixture("ghist", v1)
	a.base()
	a.fixture("ghist", v2)
	a.commit()
	a.git("update-ref", "refs/remotes/origin/main", "HEAD")
	a.git("reset", "--quiet", "--hard", "HEAD~")
	a.fixture("ghist", v1)
	a.write("Makefile", "all:\n")
	a.commit()

	if err := a.run(); err != nil {
		t.Fatalf("%v\n%s", err, a.out)
	}
}

func TestUnreadableRepositoryFails(t *testing.T) {
	t.Parallel()
	a := newTap(t)
	a.fixture("ghist", v2)
	a.base()
	a.must(os.Rename(filepath.Join(a.dir, ".git"), filepath.Join(a.dir, "moved")))

	a.requireError(a.run("TAP_TEST_ALL=1"), "rev-parse")
	a.requireCalls()
}

func TestFaults(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		setup func(a *tap)
		want  string
	}{
		{"binary identifies another revision", func(a *tap) {
			a.mock("versions/ghist", v1+" (bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb)\n")
		}, "ghist identifies another release"},
		{"binary identifies another version", func(a *tap) {
			a.mock("versions/ghist", v2+" ("+revision+")\n")
		}, "ghist identifies another release"},
		{"tag is missing", func(a *tap) {
			a.srv.On("GET", "/repos/shields/ghist/git/ref/tags/v"+v1, githubtest.NotFound)
		}, "Cannot resolve tag v" + v1},
		{"brew install fails", func(a *tap) { a.mock("fail", "install --build-from-source") }, "brew install"},
		{"brew audit fails", func(a *tap) { a.mock("fail", "audit --strict") }, "brew audit"},
		{"brew test fails", func(a *tap) { a.mock("fail", "test shields/tap/ghist") }, "brew test"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := newTap(t)
			a.fixture("ghist", v1)
			a.commit()
			tc.setup(a)

			a.requireError(a.run("TAP_TEST_ALL=1"), tc.want)
			if slices.Contains(a.brewCalls(), "uninstall shields/tap/ghist") {
				t.Error("uninstalled a formula that failed")
			}
		})
	}
}

func TestCancellationStopsTheRun(t *testing.T) {
	t.Parallel()
	a := newTap(t)
	a.fixture("ghist", v1)
	a.commit()
	a.out.cancelOn = "==> Testing shields/tap/ghist"

	if err := a.run("TAP_TEST_ALL=1"); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context canceled\n%s", err, a.out)
	}
	a.requireCalls()
}

func (a *tap) bottle(name string) {
	a.t.Helper()
	path := filepath.Join(a.dir, "Formula", name+".rb")
	text, err := os.ReadFile(path)
	a.must(err)
	block := "  bottle do\n    sha256 cellar: :any, arm64_sequoia: \"" + strings.Repeat("d", 64) + "\"\n  end\n"
	a.must(os.WriteFile(path, []byte(strings.Replace(string(text), "  resource", block+"  resource", 1)), 0o600))
}

func TestPoursABottledFormulaFirst(t *testing.T) {
	t.Parallel()
	a := newTap(t)
	a.fixture("ghist", v1)
	a.bottle("ghist")
	a.commit()

	if err := a.run("TAP_TEST_ALL=1"); err != nil {
		t.Fatalf("%v\n%s", err, a.out)
	}

	a.requireCalls(
		"list --versions shields/tap/ghist",
		"audit --strict --formula shields/tap/ghist",
		"install shields/tap/ghist",
		"info --json=v2 shields/tap/ghist",
		"--prefix shields/tap/ghist",
		"test shields/tap/ghist",
		"uninstall shields/tap/ghist",
		"install --build-from-source shields/tap/ghist",
		"--prefix shields/tap/ghist",
		"test shields/tap/ghist",
		"uninstall shields/tap/ghist",
	)
}

func TestBottledFormulaBuiltFromSourceFails(t *testing.T) {
	t.Parallel()
	for name, info := range map[string]string{
		"built":         `{"formulae":[{"installed":[{"poured_from_bottle":false}]}]}`,
		"not installed": `{"formulae":[{"installed":[]}]}`,
		"no formula":    `{"formulae":[]}`,
		"not JSON":      `Error`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newTap(t)
			a.fixture("ghist", v1)
			a.bottle("ghist")
			a.commit()
			a.mock("info", info)

			err := a.run("TAP_TEST_ALL=1")

			want := "was not poured from a bottle"
			if name == "not JSON" {
				want = "brew info shields/tap/ghist"
			}
			a.requireError(err, want)
		})
	}
}
