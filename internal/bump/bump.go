// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

// Package bump implements the bump and bottle-plan subcommands. For each pulled
// project, bump opens, or finds, the tap pull request that moves the formula to
// the project's newest tag with the bottle block of its tap release, and
// enables auto-merge on it; bottle-plan selects the newest tags whose bottles
// the Bottle workflow builds.
package bump

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"msrl.dev/homebrew-tap/internal/actions"
	"msrl.dev/homebrew-tap/internal/bottle"
	"msrl.dev/homebrew-tap/internal/formula"
	"msrl.dev/homebrew-tap/internal/github"
	"msrl.dev/homebrew-tap/internal/release"
	"msrl.dev/homebrew-tap/internal/version"
)

const enableAutoMerge = `mutation($id: ID!) {
  enablePullRequestAutoMerge(input: {pullRequestId: $id, mergeMethod: SQUASH}) {
    pullRequest {
      number
    }
  }
}`

type repository struct {
	FullName string `json:"full_name"`
}

type pullHead struct {
	Ref  string      `json:"ref"`
	Repo *repository `json:"repo"`
}

type pull struct {
	Number    int      `json:"number"`
	NodeID    string   `json:"node_id"`
	AutoMerge any      `json:"auto_merge"`
	Head      pullHead `json:"head"`
}

type graphQLError struct {
	Message string `json:"message"`
}

type graphQLResponse struct {
	Errors []graphQLError `json:"errors"`
}

type bumper struct {
	job *actions.Job
	// tap reads the tap repository and, in bump, writes to it; src reads the
	// public source repositories and the tap's bottle releases.
	tap, src *github.Client
	tapName  string
}

// Run implements the bump subcommand. GH_TOKEN is the token that writes to
// the tap, GITHUB_TOKEN the one that reads the source repositories and the
// tap's bottle releases, and GITHUB_REPOSITORY the tap.
func Run(ctx context.Context, job *actions.Job) error {
	return runFor(ctx, job, release.Pulled)
}

func runFor(ctx context.Context, job *actions.Job, names []string) error {
	tapName, err := job.RequireEnv("GITHUB_REPOSITORY")
	if err != nil {
		return err
	}
	tap, err := job.GitHub("GH_TOKEN")
	if err != nil {
		return err
	}
	src, err := job.GitHub("GITHUB_TOKEN")
	if err != nil {
		return err
	}
	b := &bumper{job: job, tap: tap, src: src, tapName: tapName}

	var errs []error
	for _, name := range names {
		if err := b.bump(ctx, name); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}

	return errors.Join(errs...)
}

func (b *bumper) bump(ctx context.Context, name string) error {
	newest, err := b.newestVersion(ctx, "shields/"+name)
	if err != nil {
		return err
	}
	if newest == "" {
		b.job.Log.Printf("%s has no release tag", name)

		return nil
	}
	onMain, err := b.mainVersion(ctx, name)
	if err != nil {
		return err
	}
	title := "Add " + name + " " + newest
	if onMain != "" {
		if version.Compare(newest, onMain) <= 0 {
			b.job.Log.Printf("%s: %s main has %s; nothing to do for %s", name, b.tapName, onMain, newest)

			return nil
		}
		title = "Update " + name + " to " + newest
	}

	pulls, err := b.releasePulls(ctx, name)
	if err != nil {
		return err
	}
	var existing *pull
	var older []pull
	for _, p := range pulls {
		_, pullVersion, _ := release.ParseBranch(p.Head.Ref)
		switch order := version.Compare(newest, pullVersion); {
		case order < 0:
			b.job.Log.Printf("Open pull request #%d already has a newer %s; nothing to do for %s", p.Number, name, newest)

			return nil
		case order == 0:
			existing = &p
		default:
			older = append(older, p)
		}
	}

	return b.propose(ctx, name, newest, title, existing, older)
}

// propose makes the tap pull request for name at version, reusing the branch,
// commit, and pull request that an earlier run left, and closes the older ones.
// It closes them before it creates the branch, so that a close that fails
// because an older pull request just merged leaves no branch cut from the old
// main behind.
func (b *bumper) propose(ctx context.Context, name, newest, title string, existing *pull, older []pull) error {
	tag := version.Tag(newest)
	source, err := release.Render(ctx, b.src, name, tag)
	if err != nil {
		return err
	}
	_, published, err := bottle.Lookup(ctx, b.src, b.tapName, name, newest)
	if err != nil {
		return err
	}
	if !published {
		b.job.Log.Printf("%s: waiting for release %s with the bottles of %s", name, bottle.ReleaseTag(name, newest), newest)

		return nil
	}
	m, _, err := bottle.FetchManifest(ctx, b.src, b.tapName, source)
	if err != nil {
		return err
	}
	text, err := bottle.Formula(source, b.tapName, m)
	if err != nil {
		return err
	}
	for _, p := range older {
		if err = b.closePull(ctx, p); err != nil {
			return err
		}
	}
	branch := release.BranchPrefix + name + "-" + newest
	if err = b.ensureBranch(ctx, branch); err != nil {
		return err
	}
	if err = b.commit(ctx, formula.Path(name), branch, title, []byte(text)); err != nil {
		return err
	}
	if existing == nil {
		if existing, err = b.open(ctx, branch, title, name, tag); err != nil {
			return err
		}
	}

	if err = b.autoMerge(ctx, existing); err != nil {
		return err
	}
	b.job.Log.Printf("%s: pull request #%d moves the formula to %s with auto-merge enabled", name, existing.Number, newest)

	return nil
}

// mainVersion returns the version of the formula on the tap's main branch, or
// "" if there is none.
func (b *bumper) mainVersion(ctx context.Context, name string) (string, error) {
	data, err := b.tap.FileAt(ctx, b.tapName, formula.Path(name), "main")
	if github.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s on main: %w", formula.Path(name), err)
	}

	return formula.Version(string(data), name)
}

// newestVersion returns the greatest version among the release tags of
// repository, or "" if there is none.
func (b *bumper) newestVersion(ctx context.Context, repository string) (newest string, err error) {
	refs, err := github.GetPages[github.Ref](ctx, b.src, "repos/"+repository+"/git/matching-refs/tags/v0.?per_page=100")
	if err != nil {
		return "", fmt.Errorf("list tags of %s: %w", repository, err)
	}
	for _, ref := range refs {
		candidate, ok := version.FromTag(strings.TrimPrefix(ref.Ref, "refs/tags/"))
		if !ok {
			continue
		}
		if !plausibleDate(candidate) {
			b.job.Log.Printf("Ignoring tag %s of %s: its date does not exist or is in the future", ref.Ref, repository)

			continue
		}
		if newest == "" || version.Compare(candidate, newest) > 0 {
			newest = candidate
		}
	}

	return newest, nil
}

// plausibleDate reports whether the date of a version exists and is not in the
// future, so that a stray tag cannot become a version that nothing can exceed.
func plausibleDate(candidate string) bool {
	date, err := time.Parse("20060102", candidate[2:10])

	return err == nil && date.Before(time.Now().AddDate(0, 0, 1))
}

// releasePulls returns the open pull requests of the tap that carry a release
// of name from a branch of the tap itself.
func (b *bumper) releasePulls(ctx context.Context, name string) ([]pull, error) {
	pulls, err := github.GetPages[pull](ctx, b.tap, "repos/"+b.tapName+"/pulls?state=open&per_page=100")
	if err != nil {
		return nil, fmt.Errorf("list open pull requests of %s: %w", b.tapName, err)
	}

	return slices.DeleteFunc(pulls, func(p pull) bool {
		branchName, _, ok := release.ParseBranch(p.Head.Ref)

		return !ok || branchName != name || p.Head.Repo == nil || p.Head.Repo.FullName != b.tapName
	}), nil
}

func (b *bumper) ensureBranch(ctx context.Context, branch string) error {
	err := b.tap.Get(ctx, "repos/"+b.tapName+"/git/ref/heads/"+branch, nil)
	if err == nil {
		return nil
	}
	if !github.IsNotFound(err) {
		return fmt.Errorf("read branch %s: %w", branch, err)
	}
	var tip github.Ref
	if err := b.tap.Get(ctx, "repos/"+b.tapName+"/git/ref/heads/main", &tip); err != nil {
		return fmt.Errorf("read main: %w", err)
	}
	ref := map[string]string{"ref": "refs/heads/" + branch, "sha": tip.Object.SHA}
	if err := b.tap.Send(ctx, http.MethodPost, "repos/"+b.tapName+"/git/refs", ref, nil); err != nil {
		return fmt.Errorf("create branch %s: %w", branch, err)
	}

	return nil
}

func (b *bumper) commit(ctx context.Context, path, branch, message string, content []byte) error {
	api := "repos/" + b.tapName + "/contents/" + path
	body := map[string]string{
		"message": message,
		"branch":  branch,
		"content": base64.StdEncoding.EncodeToString(content),
	}
	var existing struct {
		SHA     string `json:"sha"`
		Content string `json:"content"`
	}
	err := b.tap.Get(ctx, api+"?ref="+url.QueryEscape(branch), &existing)
	switch {
	case github.IsNotFound(err):
	case err != nil:
		return fmt.Errorf("read %s on %s: %w", path, branch, err)
	default:
		current, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(existing.Content, "\n", ""))
		if err != nil {
			return fmt.Errorf("decode %s on %s: %w", path, branch, err)
		}
		if bytes.Equal(current, content) {
			return nil
		}
		body["sha"] = existing.SHA
	}
	if err := b.tap.Send(ctx, http.MethodPut, api, body, nil); err != nil {
		return fmt.Errorf("commit %s to %s: %w", path, branch, err)
	}

	return nil
}

func (b *bumper) open(ctx context.Context, branch, title, name, tag string) (*pull, error) {
	request := map[string]string{
		"title": title,
		"head":  branch,
		"base":  "main",
		"body":  "Tag https://msrl.dev/" + name + "/releases/tag/" + tag,
	}
	var created pull
	if err := b.tap.Send(ctx, http.MethodPost, "repos/"+b.tapName+"/pulls", request, &created); err != nil {
		return nil, fmt.Errorf("open pull request for %s: %w", branch, err)
	}

	return &created, nil
}

func (b *bumper) autoMerge(ctx context.Context, p *pull) error {
	if p.AutoMerge != nil {
		return nil
	}
	request := map[string]any{"query": enableAutoMerge, "variables": map[string]string{"id": p.NodeID}}
	var response graphQLResponse
	if err := b.tap.Send(ctx, http.MethodPost, "graphql", request, &response); err != nil {
		return fmt.Errorf("enable auto-merge on pull request #%d: %w", p.Number, err)
	}
	if len(response.Errors) > 0 {
		return fmt.Errorf("enable auto-merge on pull request #%d: %s", p.Number, response.Errors[0].Message)
	}

	return nil
}

func (b *bumper) closePull(ctx context.Context, p pull) error {
	closed := map[string]string{"state": "closed"}
	pullPath := "repos/" + b.tapName + "/pulls/" + strconv.Itoa(p.Number)
	if err := b.tap.Send(ctx, http.MethodPatch, pullPath, closed, nil); err != nil {
		return fmt.Errorf("close pull request #%d: %w", p.Number, err)
	}
	if err := b.tap.Send(ctx, http.MethodDelete, "repos/"+b.tapName+"/git/refs/heads/"+p.Head.Ref, nil, nil); err != nil {
		return fmt.Errorf("delete branch %s: %w", p.Head.Ref, err)
	}

	return nil
}
