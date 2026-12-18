// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

// Package formulatest implements the test-formulae subcommand: it selects the
// pulled formulae that a change affects and checks each one against the commit
// of its tag with Homebrew. It pours the bottle when the formula has one, then
// builds from source, and tests and uninstalls each installation.
package formulatest

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"msrl.dev/homebrew-tap/internal/actions"
	"msrl.dev/homebrew-tap/internal/formula"
	"msrl.dev/homebrew-tap/internal/github"
	"msrl.dev/homebrew-tap/internal/release"
	"msrl.dev/homebrew-tap/internal/version"
)

const (
	defaultBaseRef = "refs/remotes/origin/main"
	tapPrefix      = "shields/tap/"
	waitDelay      = 10 * time.Second
)

var formulaPattern = regexp.MustCompile(`^Formula/([^/]+)\.rb$`)

// bottled is the formula that test-bottle.sh qualifies; it is not pulled.
const bottled = "mute-on-lock"

// Run implements the test-formulae subcommand. Run it from the root of the
// tap. TAP_TEST_ALL=1 tests every pulled formula; otherwise it tests the pulled
// formulae that differ from TAP_BASE_REF (default refs/remotes/origin/main),
// and every pulled formula if anything outside Formula and Casks differs.
// TAP_BREW names the brew program (default brew).
func Run(ctx context.Context, job *actions.Job) error {
	r := &runner{job: job, baseRef: job.Getenv("TAP_BASE_REF"), brewExe: job.Getenv("TAP_BREW")}
	if r.baseRef == "" {
		r.baseRef = defaultBaseRef
	}
	if r.brewExe == "" {
		r.brewExe = "brew"
	}
	if err := r.resolveBase(ctx); err != nil {
		return err
	}

	names, err := r.selectedFormulae(ctx)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		job.Log.Print("No formulae to test")

		return nil
	}
	client, err := job.GitHub("GH_TOKEN")
	if err != nil {
		return err
	}
	r.client = client
	for _, name := range names {
		if err := r.testFormula(ctx, name); err != nil {
			return err
		}
	}

	return nil
}

type runner struct {
	job     *actions.Job
	client  *github.Client
	baseRef string
	// mergeBase is the commit that formulae are compared with, or empty when
	// there is no base ref.
	mergeBase string
	brewExe   string
}

func (r *runner) resolveBase(ctx context.Context) error {
	_, err := r.git(ctx, "rev-parse", "--verify", "--quiet", r.baseRef+"^{commit}")
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && exitErr.ExitCode() == 1 {
		return nil
	}
	if err != nil {
		return err
	}
	if r.mergeBase, err = r.git(ctx, "merge-base", r.baseRef, "HEAD"); err != nil {
		return fmt.Errorf("Cannot diff against %s: %w", r.baseRef, err)
	}

	return nil
}

func (r *runner) selectedFormulae(ctx context.Context) ([]string, error) {
	if r.job.Getenv("TAP_TEST_ALL") == "1" {
		return r.allFormulae()
	}
	if r.mergeBase == "" {
		return nil, fmt.Errorf("Missing base ref: %s", r.baseRef)
	}
	changed, err := r.git(ctx, "diff", "--no-renames", "--name-only", "-z", r.mergeBase)
	if err != nil {
		return nil, fmt.Errorf("Cannot diff against %s: %w", r.baseRef, err)
	}
	untracked, err := r.git(ctx, "ls-files", "--others", "--exclude-standard", "-z", "--", "Formula")
	if err != nil {
		return nil, fmt.Errorf("Cannot list untracked formulae: %w", err)
	}
	var names []string
	outside := false
	for _, path := range append(strings.Split(changed, "\x00"), strings.Split(untracked, "\x00")...) {
		if path == "" || path == formula.Path(bottled) || strings.HasPrefix(path, "Casks/") {
			continue
		}
		match := formulaPattern.FindStringSubmatch(path)
		if match == nil {
			outside = true

			continue
		}
		if !slices.Contains(release.Pulled, match[1]) {
			return nil, fmt.Errorf("%s is not a pulled formula", path)
		}
		info, err := os.Stat(filepath.Join(r.job.Dir, path))
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return nil, fmt.Errorf("Cannot inspect %s: %w", path, err)
		case info.Mode().IsRegular():
			names = append(names, match[1])
		default:
			return nil, fmt.Errorf("%s is not a regular file", path)
		}
	}
	if outside {
		return r.allFormulae()
	}
	slices.Sort(names)

	return slices.Compact(names), nil
}

func (r *runner) allFormulae() ([]string, error) {
	var names []string
	for _, name := range release.Pulled {
		_, err := os.Stat(filepath.Join(r.job.Dir, formula.Path(name)))
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return nil, fmt.Errorf("Cannot inspect %s: %w", formula.Path(name), err)
		default:
			names = append(names, name)
		}
	}
	slices.Sort(names)

	return names, nil
}

func (r *runner) testFormula(ctx context.Context, name string) error {
	path := formula.Path(name)
	tapFormula := tapPrefix + name
	r.job.Log.Printf("==> Testing %s", tapFormula)

	data, err := os.ReadFile(filepath.Join(r.job.Dir, path)) //nolint:gosec // The path is under the tap checkout.
	if err != nil {
		return fmt.Errorf("Cannot read %s: %w", path, err)
	}
	text := string(data)
	candidate, err := formula.Version(text, name)
	if err != nil {
		return err
	}
	if err = r.checkNotDowngrade(ctx, path, name, candidate); err != nil {
		return err
	}
	if err = r.refuseInstalled(ctx, tapFormula); err != nil {
		return err
	}
	revision, err := r.tagCommit(ctx, name, candidate)
	if err != nil {
		return err
	}

	if err = r.brew(ctx, "audit", "--strict", "--formula", tapFormula); err != nil {
		return err
	}
	installed := installation{name: name, tapFormula: tapFormula, candidate: candidate, revision: revision}
	if formula.HasBottle(text) {
		// Homebrew pours the bottle of an older macOS on a newer one.
		if err = r.brew(ctx, "install", tapFormula); err != nil {
			return err
		}
		if err = r.checkPoured(ctx, tapFormula); err != nil {
			return err
		}
		if err = r.checkAndUninstall(ctx, installed); err != nil {
			return err
		}
	}
	if err = r.brew(ctx, "install", "--build-from-source", tapFormula); err != nil {
		return err
	}

	return r.checkAndUninstall(ctx, installed)
}

// installation is a formula that test-formulae has installed and the release
// that it must identify.
type installation struct {
	name, tapFormula, candidate, revision string
}

func (r *runner) checkAndUninstall(ctx context.Context, i installation) error {
	err := r.checkInstalled(ctx, i.name, i.tapFormula, i.candidate, i.revision)
	if err != nil {
		return err
	}
	if err = r.brew(ctx, "test", i.tapFormula); err != nil {
		return err
	}

	return r.brew(ctx, "uninstall", i.tapFormula)
}

type brewKeg struct {
	PouredFromBottle bool `json:"poured_from_bottle"`
}

type brewFormula struct {
	Installed []brewKeg `json:"installed"`
}

// brewInfo is what brew info --json=v2 reports.
type brewInfo struct {
	Formulae []brewFormula `json:"formulae"`
}

func (r *runner) checkPoured(ctx context.Context, tapFormula string) error {
	data, err := r.output(ctx, r.brewExe, "info", "--json=v2", tapFormula)
	if err != nil {
		return err
	}
	var info brewInfo
	if err = json.Unmarshal([]byte(data), &info); err != nil {
		return fmt.Errorf("brew info %s: %w", tapFormula, err)
	}
	if len(info.Formulae) != 1 || len(info.Formulae[0].Installed) != 1 ||
		!info.Formulae[0].Installed[0].PouredFromBottle {
		return fmt.Errorf("%s was not poured from a bottle", tapFormula)
	}

	return nil
}

// refuseInstalled fails when the formula is installed, because the test
// uninstalls it and must not remove an installation that someone uses.
func (r *runner) refuseInstalled(ctx context.Context, tapFormula string) error {
	err := r.brew(ctx, "list", "--versions", tapFormula)
	if err == nil {
		return fmt.Errorf("Formula qualification requires a clean installation of %s", tapFormula)
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && exitErr.ExitCode() == 1 {
		return nil
	}

	return err
}

// checkNotDowngrade compares the formula's version with the one at the merge
// base, so that a branch behind the base ref is not mistaken for a downgrade. A
// formula that is new there, or a run without a base, has nothing to compare
// with.
func (r *runner) checkNotDowngrade(ctx context.Context, path, name, candidate string) error {
	if r.mergeBase == "" {
		return nil
	}
	listing, err := r.git(ctx, "ls-tree", "--name-only", r.mergeBase, "--", path)
	if err != nil || listing == "" {
		return err
	}
	text, err := r.git(ctx, "show", r.mergeBase+":"+path)
	if err != nil {
		return err
	}
	current, err := formula.Version(text, name)
	if err != nil {
		return err
	}
	if version.Compare(candidate, current) < 0 {
		return fmt.Errorf("Formula downgrade for %s: %s to %s", name, current, candidate)
	}

	return nil
}

// tagCommit returns the commit that the tag of a formula's version names,
// which is what the built executable must identify.
func (r *runner) tagCommit(ctx context.Context, name, candidate string) (string, error) {
	repository := "shields/" + name
	tag := version.Tag(candidate)
	commit, err := r.client.TagCommit(ctx, repository, tag)
	if err != nil {
		return "", fmt.Errorf("Cannot resolve tag %s of %s: %w", tag, repository, err)
	}

	return commit, nil
}

func (r *runner) checkInstalled(ctx context.Context, name, tapFormula, candidate, revision string) error {
	prefix, err := r.output(ctx, r.brewExe, "--prefix", tapFormula)
	if err != nil {
		return err
	}
	identity, err := r.output(ctx, filepath.Join(prefix, "bin", name), "--version")
	if err != nil {
		return err
	}
	want := candidate + " (" + revision + ")"
	if identity != want {
		return fmt.Errorf("%s identifies another release: --version printed %q, want %q", name, identity, want)
	}

	return nil
}

func (r *runner) output(ctx context.Context, program string, args ...string) (string, error) {
	var stdout bytes.Buffer
	cmd := exec.CommandContext(ctx, program, args...) //nolint:gosec // The arguments come from the tap under test.
	cmd.Dir = r.job.Dir
	cmd.Stdout = &stdout
	cmd.Stderr = r.job.Log.Writer()
	cmd.WaitDelay = waitDelay
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s %s: %w", filepath.Base(program), strings.Join(args, " "), err)
	}

	return strings.TrimRight(stdout.String(), "\n"), nil
}

func (r *runner) git(ctx context.Context, args ...string) (string, error) {
	return r.output(ctx, "git", args...)
}

func (r *runner) brew(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, r.brewExe, args...) //nolint:gosec // The arguments come from the tap under test.
	cmd.Dir = r.job.Dir
	cmd.Stdout = r.job.Log.Writer()
	cmd.Stderr = r.job.Log.Writer()
	cmd.WaitDelay = waitDelay
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("brew %s: %w", strings.Join(args, " "), err)
	}

	return nil
}
