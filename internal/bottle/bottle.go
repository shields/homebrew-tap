// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

// Package bottle reads the bottles of the pulled formulae. The Bottle workflow
// builds them from the rendered formula of a tag and publishes them in the tap
// release <name>-<version>, with a manifest, bottles.json, that names their
// source and checksums. bump and guard derive the formula's bottle block from
// that manifest, and guard verifies the release and the manifest's attestation.
package bottle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"msrl.dev/homebrew-tap/internal/github"
	"msrl.dev/homebrew-tap/internal/release"
)

// Tags lists the platforms that every pulled formula has a bottle for, in the
// order that brew bottle writes them. arm64_sequoia also pours on later macOS.
var Tags = []string{"arm64_sequoia", "arm64_linux", "x86_64_linux"}

const (
	// ManifestAsset is the release asset that describes the bottles.
	ManifestAsset = "bottles.json"
	// Workflow is the path of the workflow that builds, attests, and
	// publishes the bottles.
	Workflow = ".github/workflows/bottle.yml"
	// Publisher is the account that creates a release from the workflow's
	// GITHUB_TOKEN.
	Publisher = "github-actions[bot]"
	ghWait    = 10 * time.Second
)

var (
	cellars = []string{"any", "any_skip_relocation"}
	hex64   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Bottle is one platform's bottle in a manifest.
type Bottle struct {
	Tag    string `json:"tag"`
	Cellar string `json:"cellar"`
	SHA256 string `json:"sha256"`
}

// Manifest is bottles.json: the source that the bottles were built from and
// one bottle for each of Tags, in that order.
type Manifest struct {
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Revision     string   `json:"revision"`
	SourceSHA256 string   `json:"sourceSHA256"`
	Bottles      []Bottle `json:"bottles"`
}

// ReleaseTag returns the tag of the tap release of name at version.
func ReleaseTag(name, version string) string {
	return name + "-" + version
}

// File returns the name of a bottle asset, which is the name Homebrew
// downloads from the root URL.
func File(name, version, tag string) string {
	return name + "-" + version + "." + tag + ".bottle.tar.gz"
}

// RootURL returns where Homebrew downloads the bottles of name at version.
func RootURL(tap, name, version string) string {
	return "https://github.com/" + tap + "/releases/download/" + ReleaseTag(name, version)
}

// ParseManifest decodes bottles.json strictly and checks that it describes the
// bottles of source.
func ParseManifest(data []byte, source release.Source) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m, json.RejectUnknownMembers(true)); err != nil {
		return Manifest{}, fmt.Errorf("decode %s: %w", ManifestAsset, err)
	}
	if m.Name != source.Name || m.Version != source.Version || m.Revision != source.Revision ||
		m.SourceSHA256 != source.SHA256 {
		return Manifest{}, fmt.Errorf("%s describes %s %s (%s, source %s), not %s %s (%s, source %s)", ManifestAsset,
			m.Name, m.Version, m.Revision, m.SourceSHA256, source.Name, source.Version, source.Revision, source.SHA256)
	}
	if len(m.Bottles) != len(Tags) {
		return Manifest{}, fmt.Errorf("%s has %d bottles, want %d", ManifestAsset, len(m.Bottles), len(Tags))
	}
	for i, b := range m.Bottles {
		if b.Tag != Tags[i] {
			return Manifest{}, fmt.Errorf("%s bottle %d is for %q, want %s", ManifestAsset, i, b.Tag, Tags[i])
		}
		if !slices.Contains(cellars, b.Cellar) {
			return Manifest{}, fmt.Errorf("%s bottle for %s has cellar %q", ManifestAsset, b.Tag, b.Cellar)
		}
		if !hex64.MatchString(b.SHA256) {
			return Manifest{}, fmt.Errorf("%s bottle for %s has an invalid sha256", ManifestAsset, b.Tag)
		}
	}

	return m, nil
}

// Block returns the bottle block of m, laid out as brew bottle --merge --write
// lays it out.
func Block(rootURL string, m Manifest) string {
	tagColumn, digestColumn := 0, 0
	for _, b := range m.Bottles {
		tagColumn = max(tagColumn, len("cellar: :"+b.Cellar+", "))
		digestColumn = max(digestColumn, len(b.Tag)+len(": "))
	}
	digestColumn += tagColumn
	var block strings.Builder
	block.WriteString("  bottle do\n")
	block.WriteString(`    root_url "` + rootURL + `"` + "\n")
	for _, b := range m.Bottles {
		line := "cellar: :" + b.Cellar + ","
		line += strings.Repeat(" ", tagColumn-len(line)) + b.Tag + ":"
		line += strings.Repeat(" ", digestColumn-len(line))
		block.WriteString(`    sha256 ` + line + `"` + b.SHA256 + `"` + "\n")
	}
	block.WriteString("  end\n")

	return block.String()
}

// Formula returns source's formula with the bottle block of m, published in
// tap, after its license line, where brew style puts a bottle block.
func Formula(source release.Source, tap string, m Manifest) (string, error) {
	lines := strings.SplitAfter(source.Formula, "\n")
	at := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, `  license "`) })
	if at < 0 {
		return "", errors.New("The formula has no license line to put the bottle block after")
	}
	lines = slices.Insert(lines, at+1, "\n"+Block(RootURL(tap, m.Name, m.Version), m))

	return strings.Join(lines, ""), nil
}

// Asset is a file of a release.
type Asset struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Digest string `json:"digest"`
}

// Account is a GitHub user or app.
type Account struct {
	Login string `json:"login"`
}

// Release is a tap release as the REST API returns it.
type Release struct {
	TagName   string  `json:"tag_name"`
	Draft     bool    `json:"draft"`
	Immutable bool    `json:"immutable"`
	Author    Account `json:"author"`
	Assets    []Asset `json:"assets"`
}

// Lookup returns the release of name at version in tap and whether it is
// published. GitHub does not find a draft by its tag.
func Lookup(ctx context.Context, client *github.Client, tap, name, version string) (Release, bool, error) {
	var rel Release
	err := client.Get(ctx, "repos/"+tap+"/releases/tags/"+ReleaseTag(name, version), &rel)
	if github.IsNotFound(err) {
		return Release{}, false, nil
	}
	if err != nil {
		return Release{}, false, fmt.Errorf("read release %s of %s: %w", ReleaseTag(name, version), tap, err)
	}

	return rel, true, nil
}

// FetchManifest downloads and parses the manifest of the release of source in
// tap. It returns the bytes too, which Verify checks.
func FetchManifest(
	ctx context.Context, client *github.Client, tap string, source release.Source,
) (Manifest, []byte, error) {
	tag := ReleaseTag(source.Name, source.Version)
	data, err := client.Download(ctx, tap+"/releases/download/"+tag+"/"+ManifestAsset)
	if err != nil {
		return Manifest{}, nil, fmt.Errorf("download %s of release %s: %w", ManifestAsset, tag, err)
	}
	m, err := ParseManifest(data, source)
	if err != nil {
		return Manifest{}, nil, fmt.Errorf("release %s: %w", tag, err)
	}

	return m, data, nil
}

// Verify checks that rel is the release that the Bottle workflow published for
// m from manifest: published and immutable by Publisher, with exactly the
// manifest and the bottles as assets and their checksums as the manifest says,
// and a manifest that the workflow attested on main. gh names the gh program
// that verifies the attestation with GH_TOKEN from the environment.
func Verify(ctx context.Context, gh, tap string, rel Release, m Manifest, manifest []byte) error {
	tag := ReleaseTag(m.Name, m.Version)
	switch {
	case rel.TagName != tag:
		return fmt.Errorf("release %s has the tag %s", tag, rel.TagName)
	case rel.Draft:
		return fmt.Errorf("release %s is a draft", tag)
	case !rel.Immutable:
		return fmt.Errorf("release %s is not immutable", tag)
	case rel.Author.Login != Publisher:
		return fmt.Errorf("release %s was created by %s, not %s", tag, rel.Author.Login, Publisher)
	default:
	}
	sum := sha256.Sum256(manifest)
	want := map[string]string{ManifestAsset: hex.EncodeToString(sum[:])}
	for _, b := range m.Bottles {
		want[File(m.Name, m.Version, b.Tag)] = b.SHA256
	}
	if len(rel.Assets) != len(want) {
		return fmt.Errorf("release %s has %d assets, want %d", tag, len(rel.Assets), len(want))
	}
	for _, asset := range rel.Assets {
		digest, ok := want[asset.Name]
		if !ok {
			return fmt.Errorf("release %s has the unexpected asset %s", tag, asset.Name)
		}
		if asset.State != "uploaded" || asset.Digest != "sha256:"+digest {
			return fmt.Errorf("release %s asset %s is %s with digest %s, want uploaded with sha256:%s",
				tag, asset.Name, asset.State, asset.Digest, digest)
		}
		delete(want, asset.Name)
	}

	return verifyAttestation(ctx, gh, tap, manifest)
}

func verifyAttestation(ctx context.Context, gh, tap string, manifest []byte) (err error) {
	dir, err := os.MkdirTemp("", "bottle-manifest-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	path := filepath.Join(dir, ManifestAsset)
	if err = os.WriteFile(path, manifest, 0o600); err != nil {
		return err
	}
	var output bytes.Buffer
	//nolint:gosec // gh is the job's configured program.
	cmd := exec.CommandContext(ctx, gh, "attestation", "verify", path,
		"--repo", tap,
		"--signer-workflow", tap+"/"+Workflow,
		"--source-ref", "refs/heads/main",
		"--deny-self-hosted-runners")
	cmd.Stdout = &output
	cmd.Stderr = &output
	cmd.WaitDelay = ghWait
	if err = cmd.Run(); err != nil {
		return fmt.Errorf("%s is not attested by %s on main: %w\n%s",
			ManifestAsset, Workflow, err, output.String())
	}

	return nil
}
