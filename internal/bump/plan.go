// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

package bump

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"msrl.dev/homebrew-tap/internal/actions"
	"msrl.dev/homebrew-tap/internal/bottle"
	"msrl.dev/homebrew-tap/internal/release"
	"msrl.dev/homebrew-tap/internal/version"
)

// Identity is <name>.json in the plan directory: the source of the formula
// that the bottles are built from.
type Identity struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	Revision     string `json:"revision"`
	SourceSHA256 string `json:"sourceSHA256"`
}

// Plan implements the bottle-plan subcommand: for each pulled project whose
// newest tag is newer than the formula on the tap's main branch and has no
// published bottle release, it writes the rendered formula <name>.rb and its
// Identity <name>.json to PLAN_DIR, and it appends the JSON list of those
// names to GITHUB_OUTPUT as projects. GITHUB_TOKEN reads the source
// repositories and the tap, which GITHUB_REPOSITORY names.
func Plan(ctx context.Context, job *actions.Job) error {
	return planFor(ctx, job, release.Pulled)
}

func planFor(ctx context.Context, job *actions.Job, names []string) error {
	tapName, err := job.RequireEnv("GITHUB_REPOSITORY")
	if err != nil {
		return err
	}
	dir, err := job.RequireEnv("PLAN_DIR")
	if err != nil {
		return err
	}
	outputPath, err := job.RequireEnv("GITHUB_OUTPUT")
	if err != nil {
		return err
	}
	src, err := job.GitHub("GITHUB_TOKEN")
	if err != nil {
		return err
	}
	b := &bumper{job: job, tap: src, src: src, tapName: tapName}
	dir = filepath.Join(job.Dir, dir)
	if err = os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // The plan is public and becomes a workflow artifact.
		return err
	}

	planned := []string{}
	var errs []error
	for _, name := range names {
		ok, planErr := b.plan(ctx, dir, name)
		if planErr != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, planErr))
		}
		if ok {
			planned = append(planned, name)
		}
	}
	list, err := json.Marshal(planned)
	if err != nil {
		return err
	}
	//nolint:gosec // GITHUB_OUTPUT names the runner's output file.
	output, err := os.OpenFile(filepath.Join(job.Dir, outputPath), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := fmt.Fprintf(output, "projects=%s\n", list)

	return errors.Join(append(errs, writeErr, output.Close())...)
}

// plan writes the formula and identity of name's newest tag to dir and reports
// whether its bottles are to be built.
func (b *bumper) plan(ctx context.Context, dir, name string) (bool, error) {
	newest, err := b.newestVersion(ctx, "shields/"+name)
	if err != nil || newest == "" {
		return false, err
	}
	onMain, err := b.mainVersion(ctx, name)
	if err != nil {
		return false, err
	}
	if onMain != "" && version.Compare(newest, onMain) <= 0 {
		b.job.Log.Printf("%s: %s main has %s; no bottles to build for %s", name, b.tapName, onMain, newest)

		return false, nil
	}
	_, published, err := bottle.Lookup(ctx, b.src, b.tapName, name, newest)
	if err != nil {
		return false, err
	}
	if published {
		b.job.Log.Printf("%s: release %s is already published", name, bottle.ReleaseTag(name, newest))

		return false, nil
	}
	source, err := release.Render(ctx, b.src, name, version.Tag(newest))
	if err != nil {
		return false, err
	}
	identity, err := json.Marshal(Identity{
		Name: source.Name, Version: source.Version, Revision: source.Revision, SourceSHA256: source.SHA256,
	})
	if err != nil {
		return false, err
	}
	//nolint:gosec // The plan is public.
	if err = os.WriteFile(filepath.Join(dir, name+".rb"), []byte(source.Formula), 0o644); err != nil {
		return false, err
	}
	//nolint:gosec // The plan is public.
	if err = os.WriteFile(filepath.Join(dir, name+".json"), append(identity, '\n'), 0o644); err != nil {
		return false, err
	}
	b.job.Log.Printf("%s: planned the bottles of %s", name, newest)

	return true, nil
}
