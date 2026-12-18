// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

// Package guard implements the guard subcommand, which checks a pull request
// against the tap before it can merge. It runs from the base commit of the
// pull request, never from its head.
package guard

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"msrl.dev/homebrew-tap/internal/actions"
	"msrl.dev/homebrew-tap/internal/bottle"
	"msrl.dev/homebrew-tap/internal/formula"
	"msrl.dev/homebrew-tap/internal/github"
	"msrl.dev/homebrew-tap/internal/release"
	"msrl.dev/homebrew-tap/internal/version"
)

const (
	bot = "shields-homebrew-tap[bot]"
	// bottled is the one project that publishes its own formula.
	bottled = "mute-on-lock"
	// caskName is the one project that publishes its own cask. A release may
	// change only its version and sha256 lines; test-cask.sh checks that they
	// name the release's disk image.
	caskName = "typefaceoff"
	caskPath = "Casks/" + caskName + ".rb"
)

var (
	caskVersionLine = regexp.MustCompile(`(?m)^  version "(` + version.Core + `)"$`)
	caskSHA256Line  = regexp.MustCompile(`(?m)^  sha256 "[0-9a-f]{64}"$`)
)

func reject(format string, args ...any) error {
	return fmt.Errorf("Release pull request rejected: "+format, args...)
}

// Run implements the guard subcommand. It reads GITHUB_REPOSITORY and
// PR_NUMBER, PR_AUTHOR, PR_HEAD_REF, and PR_HEAD_SHA of the pull request.
// TAP_GH names the gh program that verifies attestations (default gh).
func Run(ctx context.Context, job *actions.Job) error {
	tap, err := job.RequireEnv("GITHUB_REPOSITORY")
	if err != nil {
		return err
	}
	number, err := job.RequireEnv("PR_NUMBER")
	if err != nil {
		return err
	}
	author, err := job.RequireEnv("PR_AUTHOR")
	if err != nil {
		return err
	}
	headRef, err := job.RequireEnv("PR_HEAD_REF")
	if err != nil {
		return err
	}
	headSHA, err := job.RequireEnv("PR_HEAD_SHA")
	if err != nil {
		return err
	}
	if author != bot && !strings.HasPrefix(headRef, release.BranchPrefix) {
		job.Log.Printf("Pull request #%s by %s is not a release pull request", number, author)

		return nil
	}

	name, releaseVersion, ok := release.ParseBranch(headRef)
	if !ok {
		return reject("branch %s is not release/<name>-<version>", headRef)
	}
	if name != bottled && name != caskName && !slices.Contains(release.Pulled, name) {
		return reject("%s is not a known project", name)
	}
	client, err := job.GitHub("GH_TOKEN")
	if err != nil {
		return err
	}
	path := formula.Path(name)
	if name == caskName {
		path = caskPath
	}

	files, err := github.GetPages[struct {
		Filename string `json:"filename"`
		Status   string `json:"status"`
	}](ctx, client, "repos/"+tap+"/pulls/"+number+"/files?per_page=100")
	if err != nil {
		return reject("cannot list the changed files: %w", err)
	}
	if len(files) != 1 || files[0].Filename != path ||
		(files[0].Status != "added" && files[0].Status != "modified") {
		return reject("the only change must be an added or modified %s, found %d files", path, len(files))
	}
	var current pullRequest
	if err = client.Get(ctx, "repos/"+tap+"/pulls/"+number, &current); err != nil {
		return reject("cannot read the pull request: %w", err)
	}
	if current.Head.SHA != headSHA {
		return reject("the head of the pull request moved to %s", current.Head.SHA)
	}

	head, err := client.FileAt(ctx, tap, path, headSHA)
	if err != nil {
		return reject("cannot read %s at %s: %w", path, headSHA, err)
	}
	if name != caskName {
		want, expectedErr := expected(ctx, client, cmp.Or(job.Getenv("TAP_GH"), "gh"), tap, name, releaseVersion)
		if expectedErr != nil {
			return reject("%w", expectedErr)
		}
		if !bytes.Equal(head, want) {
			return reject("%s differs from the formula of %s", path, version.Tag(releaseVersion))
		}
	}
	versionOf := func(text string) (string, error) {
		if name == caskName {
			return caskVersion(text)
		}

		return formula.Version(text, name)
	}
	if got, versionErr := versionOf(string(head)); versionErr != nil || got != releaseVersion {
		return reject("%s is not version %s", path, releaseVersion)
	}

	onMain, err := client.FileAt(ctx, tap, path, "main")
	if err != nil && !github.IsNotFound(err) {
		return fmt.Errorf("read %s on main: %w", path, err)
	}
	if err != nil && name == caskName {
		return reject("%s is not on main", path)
	}
	if err == nil {
		mainVersion, err := versionOf(string(onMain))
		if err != nil {
			return fmt.Errorf("%s on main: %w", path, err)
		}
		if version.Compare(releaseVersion, mainVersion) <= 0 {
			return reject("%s is not newer than %s on main", releaseVersion, mainVersion)
		}
		if name == caskName && caskSkeleton(string(head)) != caskSkeleton(string(onMain)) {
			return reject("%s changes more than its version and sha256 lines", path)
		}
	}
	job.Log.Printf("Release pull request #%s verified: %s %s", number, name, releaseVersion)

	return nil
}

func caskVersion(text string) (string, error) {
	matches := caskVersionLine.FindAllStringSubmatch(text, -1)
	if len(matches) != 1 {
		return "", fmt.Errorf("Cask must have exactly one version line, found %d", len(matches))
	}

	return matches[0][1], nil
}

func caskSkeleton(text string) string {
	text = caskVersionLine.ReplaceAllLiteralString(text, `  version ""`)

	return caskSHA256Line.ReplaceAllLiteralString(text, `  sha256 ""`)
}

type pullHead struct {
	SHA string `json:"sha"`
}

type pullRequest struct {
	Head pullHead `json:"head"`
}

// expected returns the formula that the release of name at releaseVersion
// requires: for a pulled project, the rendering with the bottle block of its
// verified bottle release in tap, and for the bottled one, the formula asset of
// the project's own release.
func expected(ctx context.Context, client *github.Client, gh, tap, name, releaseVersion string) ([]byte, error) {
	tag := version.Tag(releaseVersion)
	if name == bottled {
		return client.Download(ctx, "shields/"+name+"/releases/download/"+tag+"/"+name+".rb")
	}
	source, err := release.Render(ctx, client, name, tag)
	if err != nil {
		return nil, err
	}
	rel, published, err := bottle.Lookup(ctx, client, tap, name, releaseVersion)
	if err != nil {
		return nil, err
	}
	if !published {
		return nil, fmt.Errorf("release %s is not published", bottle.ReleaseTag(name, releaseVersion))
	}
	m, manifest, err := bottle.FetchManifest(ctx, client, tap, source)
	if err != nil {
		return nil, err
	}
	if err = bottle.Verify(ctx, gh, tap, rel, m, manifest); err != nil {
		return nil, err
	}
	text, err := bottle.Formula(source, tap, m)

	return []byte(text), err
}
