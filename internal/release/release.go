// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

// Package release holds what bump and guard share about the projects the tap
// pulls: their names, the release branches of their formula pull requests, and
// the one rendering of their formulae from a tag.
package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"msrl.dev/homebrew-tap/internal/formula"
	"msrl.dev/homebrew-tap/internal/github"
	"msrl.dev/homebrew-tap/internal/version"
)

// BranchPrefix starts the name of every release branch in the tap.
const BranchPrefix = "release/"

// Pulled lists the repositories under shields/ whose tags the tap pulls. Each
// name is both the repository and the formula.
var Pulled = []string{"ghist", "freshl"}

var branchPattern = regexp.MustCompile("^" + BranchPrefix + "([a-z][a-z0-9-]*)-(" + version.Core + ")$")

// ParseBranch splits a tap branch name of the form release/<name>-<version>.
func ParseBranch(ref string) (name, releaseVersion string, ok bool) {
	m := branchPattern.FindStringSubmatch(ref)
	if m == nil {
		return "", "", false
	}

	return m[1], m[2], true
}

// Source is the rendered formula of a project at a tag and the source identity
// that it fills in.
type Source struct {
	Name     string
	Version  string
	Revision string
	// SHA256 is the checksum of the tag archive.
	SHA256 string
	// Formula has no bottle block.
	Formula string
}

// Render returns the formula of the project name at tag, which is the template
// at the tagged commit with the version, that commit, and the checksum of the
// tag archive filled in, together with that source identity. src reads the
// public source repository.
func Render(ctx context.Context, src *github.Client, name, tag string) (Source, error) {
	releaseVersion, ok := version.FromTag(tag)
	if !ok {
		return Source{}, fmt.Errorf("Invalid release tag: %s", tag)
	}
	repository := "shields/" + name
	commit, err := src.TagCommit(ctx, repository, tag)
	if err != nil {
		return Source{}, fmt.Errorf("resolve tag %s of %s: %w", tag, repository, err)
	}
	const templatePath = "packaging/homebrew/formula.rb.in"
	template, err := src.FileAt(ctx, repository, templatePath, commit)
	if err != nil {
		return Source{}, fmt.Errorf("read %s of %s at %s: %w", templatePath, repository, tag, err)
	}
	archive, err := src.Download(ctx, repository+"/archive/refs/tags/"+tag+".tar.gz")
	if err != nil {
		return Source{}, fmt.Errorf("download the archive of %s %s: %w", repository, tag, err)
	}
	sum := sha256.Sum256(archive)
	checksum := hex.EncodeToString(sum[:])

	text := strings.NewReplacer(
		"@@VERSION@@", releaseVersion,
		"@@REVISION@@", commit,
		"@@SOURCE_SHA256@@", checksum,
	).Replace(string(template))
	if err := formula.Validate(text, name, tag, checksum); err != nil {
		return Source{}, fmt.Errorf("%s of %s at %s: %w", templatePath, repository, tag, err)
	}

	return Source{Name: name, Version: releaseVersion, Revision: commit, SHA256: checksum, Formula: text}, nil
}
