<!--
Copyright © 2026 Michael Shields

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
-->

# Releases

The tap pulls ghist and freshl. Every commit to `main` of these repositories
that passes its CI is tagged `v0.YYYYMMDD.N` by a `tag` job in the repository
itself. The tap’s scheduled `bottle` workflow notices a newer tag, builds the
formula’s bottles, and publishes them in a tap release. Its last job, `bump`,
then opens a pull request that moves the formula to the tag, with a bottle block
for that release. Required checks verify the formula and the release before
GitHub merges the pull request. The source repositories hold no secrets,
environments, or knowledge of the tap.

mute-on-lock and Typeface/Off are not pulled. Their own pipelines push: the
mute-on-lock pipeline publishes bottles, `release.json`, and `mute-on-lock.rb`
in its release `v<version>`, and the Typeface/Off pipeline publishes its disk
image; each opens its own tap pull requests, which this tap checks. Bash tools
qualify them: `tools/test-bottle.sh` (`make test-bottle`) and
`tools/test-cask.sh` (`make test-cask`).

## Flow of a version

1. A push to `main` of a source repository runs its CI. The `tag` job then runs
   if the commit is still the tip of `main`, and gitcalver pushes the tag. A
   superseded commit is skipped with a notice; any other failure fails the job.
2. `bottle` runs at 15 and 45 minutes past each hour and on demand
   (`workflow_dispatch`), one run at a time. Its `plan` job
   (`release-tools bottle-plan`) takes, for each project, the greatest valid
   `v0.*` tag (an annotated tag is peeled to its commit), as `bump` does, and
   plans it unless that version is not newer than the formula on tap `main` or
   the tap release `<name>-<version>` is already published. It renders
   `packaging/homebrew/formula.rb.in` as it is at the tagged commit, filling
   `@@VERSION@@`, `@@REVISION@@` (the commit), and `@@SOURCE_SHA256@@` (the
   checksum of GitHub’s archive of the tag), validates the result, and passes it
   on with that identity as the artifact `plan`.
3. A `build` job for each planned project and bottle tag runs
   `tools/build-bottle.sh` with a read-only token. It builds `arm64_sequoia` on
   `macos-15`, and `arm64_linux` and `x86_64_linux` on Ubuntu 24.04 with the
   Homebrew that the runner image ships. It audits the rendered formula,
   installs it with `--build-bottle`, checks `--version`, runs `brew test`,
   bottles it without a rebuild number, refuses a bottle that needs a fixed
   cellar or holds a file outside its keg, pours the bottle back, and checks and
   tests it again. Homebrew pours the bottle of an older macOS on a newer one,
   so the oldest runner covers macOS 15 and later. The Linux bottles target the
   runner’s glibc, 2.39, as Homebrew’s own Linux bottles do; on a system with an
   older glibc, Homebrew installs its `glibc` formula to run them.
4. A `publish` job for each project, the only job that creates releases, runs in
   the environment `bottle`. `tools/publish-bottles.sh manifest` treats the
   build output as data: it checks each bottle’s name and cellar and computes
   its checksum, and writes `bottles.json`, the manifest of the project,
   version, revision, source checksum, and one `{tag, cellar, sha256}` per
   bottle tag in the order that `brew bottle` writes them. `actions/attest`
   signs a SLSA provenance attestation of the manifest as an output of
   `bottle.yml` on `main`. `tools/publish-bottles.sh release` deletes a draft
   that an earlier run left, creates the release `<name>-<version>` as a draft
   with the manifest and bottles, and publishes it, which makes it immutable.
5. The `bump` job runs last in every `bottle` run, even when nothing was planned
   or a `publish` job failed, in the environment `release`, which holds the App
   key. For each project it takes the greatest valid tag and does nothing unless
   that version is newer than the formula on tap `main`.
6. It renders the formula as `plan` does. If the release `<name>-<version>` is
   not published yet, it logs that it is waiting and stops. Otherwise it reads
   the manifest, checks that it names the rendered source, and inserts the
   bottle block after the `license` line, with `root_url` at the release and the
   layout of `brew bottle --merge --write`.
7. It closes older open release pull requests for the formula, commits the
   formula to `release/<name>-<version>` (cut from `main` after the closes, so a
   pull request that merged meanwhile fails the run before a branch exists),
   opens the pull request (`Add <name> <version>` or
   `Update <name> to <version>`), and enables squash auto-merge. It does nothing
   if an open pull request already has a newer version, and a rerun finishes
   whatever an earlier run left undone.
8. `Check tap` and `Check release PR` pass, and GitHub merges.

A failure of one project does not stop the others, but the run fails. There are
no retries: the next run, scheduled or by hand, tries again.

`cmd/release-tools` is a Go program on the standard library only, with the
subcommands `bottle-plan`, `bump`, `guard`, and `test-formulae`; each takes its
inputs from environment variables. Its linters come from the separate module
`tools/lint` through `go tool -modfile`. `bump` reads the public source
repositories and the tap’s bottle releases with the job’s `GITHUB_TOKEN` and
writes the tap with the App token in `GH_TOKEN`.

## Contracts

### `--version`

A Homebrew build of `<name>` prints exactly `<version> (<40-hex revision>)` and
a newline, where the revision is the commit of the tag. The binary name equals
the formula name. Other builds print the version only (`CARGO_PKG_VERSION` in
Rust). There is no name prefix.

### Formula template

The source repository has `packaging/homebrew/formula.rb.in`.

- It begins with a `# Copyright © <year> Michael Shields` line and an Apache-2.0
  notice (`# SPDX-License-Identifier: Apache-2.0`, or the full license header
  where the source repository requires it).
- Its only placeholders are `@@VERSION@@`, `@@REVISION@@`, and
  `@@SOURCE_SHA256@@`.
- It has exactly the lines
  `  url "https://github.com/shields/<name>/archive/refs/tags/v@@VERSION@@.tar.gz"`
  and `  sha256 "@@SOURCE_SHA256@@"` at the top level, one `desc`, one
  `license`, and `homepage "https://msrl.dev/<name>"`.
- It has no `version` line and no bottle fields. The tap inserts the bottle
  block right after `license`, so nothing that `brew style` orders between them
  follows `license`: no `revision`, `version_scheme`, `compatibility_version`,
  `head` URL, `stable` or `livecheck` block, or `no_autobump!`.
- Its test block contains
  `assert_equal "#{version} (@@REVISION@@)", shell_output("#{bin}/<name> --version").strip`.
- It passes `brew style` and `brew audit --strict` once rendered. `desc` does
  not start with an article or the formula name, and is at most 80 characters.

`plan`, `bump`, and `guard` refuse a rendering that breaks the placeholder,
`url`, `sha256`, `version`, bottle, `desc`, `license`, and `homepage` rules. The
header, `brew style`, `brew audit --strict`, `desc` wording, and the `--version`
identity are checked on the pull request by `make lint` and `test-formulae`.

### Tap pull requests

The author is `shields-homebrew-tap[bot]`, the head branch is
`release/<name>-<version>`, and exactly one file changes: `Formula/<name>.rb`,
or `Casks/typefaceoff.rb` for the branch `release/typefaceoff-<version>`. The
pull request is squash-merged.

## Pull request guard

The `Check release PR` job in `guard.yml` runs `release-tools guard`, built from
the **base** commit of the pull request, with a read-only token. It runs only
for pull requests into `main`. It never checks out the pull request head, so a
pull request cannot weaken its own check. A pull request that is neither by the
bot nor from a `release/` branch passes as “not a release PR”. Any other must
satisfy all of these.

- The branch matches `release/<name>-<version>`, with `<name>` a pulled project,
  mute-on-lock, or typefaceoff.
- The only change is `Formula/<name>.rb` (`Casks/typefaceoff.rb` for
  typefaceoff), added or modified.
- A formula equals, byte for byte, what `bump` makes for tag `v<version>` of a
  pulled project (the same code), or the `mute-on-lock.rb` asset of the release
  `v<version>` of mute-on-lock.
- For a pulled project, the tap release `<name>-<version>` is published,
  immutable, and created by `github-actions[bot]`, which only a workflow’s
  `GITHUB_TOKEN` acts as. Its assets are exactly `bottles.json` and one bottle
  per bottle tag, uploaded, with the digests that the manifest names. The
  manifest names the rendered source and every bottle tag in order, with a
  relocatable cellar, and `gh attestation verify` finds an attestation of it
  signed by `bottle.yml` on `refs/heads/main` of the tap on a GitHub-hosted
  runner. The bottle block is made from that manifest.
- The cask must already be on tap `main` and may differ from it only in its
  `version` and `sha256` lines; `tools/test-cask.sh` checks that they name the
  release’s disk image.
- The version (the one `version` line of the cask) is the branch version, and is
  newer than the one on tap `main`.

## `test-formulae`

`make test` runs the unit tests, which use a fake GitHub API served by
`net/http/httptest` (`internal/githubtest`), a fake `brew`, and real `git`
repositories, and the shell tests. `make test-formulae` runs
`release-tools test-formulae` with real Homebrew; CI runs it, and it is not part
of `make test`. It selects the pulled formulae that changed (all of them when
anything outside `Formula/` and `Casks/` changed or `TAP_TEST_ALL=1`; changes to
`Formula/mute-on-lock.rb` and `Casks/` select nothing, as `make test-bottle` and
`make test-cask` own them). A git failure other than a missing base ref fails
the run, and so does a missing base ref when it is needed. On a push to `main`,
CI compares with the head of the last successful push run of `Check` on `main`,
so a formula whose run failed or was cancelled stays selected until a run
passes; it tests all of them when there is no such run or its commit is not an
ancestor, and then checks versions against the commit before the push. For each
formula it:

- refuses a formula without a bottle block;
- checks that the version is not a downgrade from the merge base with
  `TAP_BASE_REF`;
- refuses an existing installation of the formula, like `make test-bottle`;
- runs `brew audit --strict`;
- installs the formula and checks that `brew info` says it was poured from a
  bottle;
- compares `--version` with `<version> (<commit>)`, where the commit is that of
  tag `v<version>` in `shields/<name>`, looked up with `GH_TOKEN`;
- runs `brew test` and uninstalls.

It does not build from source: the `build` jobs of `bottle` built the formula
from source on all three platforms before the release pull request existed. A
change that a person makes to a pulled formula is therefore not built by any
check: it is tested with the bottle that the formula names, so an `install`
method that no longer builds passes. `bump` replaces the whole formula at the
next release.

`Check tap` runs on macOS 27, so it checks that the `arm64_sequoia` bottle pours
on a later macOS. The Linux bottles are poured and tested by the `build` jobs
that make them. On a host that no bottle pours on, such as an Intel Mac,
`make test-formulae` fails: Homebrew builds the formula from source there, and
the failed run leaves it installed.

## Adding a project

1. In the source repository, add `packaging/homebrew/formula.rb.in`, the
   `--version` behavior above, a `tag` job that tags each commit of `main` after
   CI passes, and the tag ruleset below. The formula must build, pass
   `brew test`, and pour on macOS 15 on Apple silicon and on Ubuntu 24.04 on
   arm64 and x86_64: a version gets no bottles, and no pull request, unless all
   three succeed.
2. Add the name to `Pulled` in `internal/release/release.go`.

The formula appears in the tap when the pull request for its first tag merges.

## Owner setup

In this tap:

- Turn on immutable releases. The guard rejects a bottle release that is not
  immutable.
- Create the environment `bottle`, with no secrets, and restrict its deployment
  branches to `main`. Its `publish` job is the only one that can sign an
  attestation of the bottle manifests.
- Create the environment `release`, restrict its deployment branches to `main`,
  and add the secret `TAP_APP_PRIVATE_KEY` to it. The workflow mints a token for
  the App (client ID in `bottle.yml`) limited to this repository, with contents
  and pull requests write.
- Require the checks `Check tap`, `Check tap on Linux (ubuntu-26.04)`,
  `Check tap on Linux (ubuntu-26.04-arm)`, `Check release PR`, and
  `Check workflow security`, and “Require a pull request before merging” (no
  approvals), in ruleset 24866922. Do not make the App a bypass actor: without
  the pull request requirement, a leaked App key could push a commit that passed
  the checks on another branch straight to `main`, which never runs the guard.
- Add a second branch ruleset that restricts updates to every branch except
  `main` and `release/**`, with repository admins and the Renovate app as bypass
  actors. The App then writes only `release/` branches, whose pull requests the
  guard checks. Without it, a leaked App key can push to the branch of another
  open pull request, such as Renovate’s, and auto-merge lands the push. Leave
  `main` out, because merging a pull request updates it.
- Turn off “require branches to be up to date”: the tap has no merge queue, and
  each release pull request touches a different file. The guard job fails on the
  pull request that introduces it, because the base commit lacks the program;
  make it required after it merges.
- Enable “Allow auto-merge” and “Allow squash merging”, and “Automatically
  delete head branches” so that merged `release/` branches go away.
- Confirm that the App has no `workflows` permission. Otherwise it can change
  `guard.yml` and bypass the guard.

In each source repository:

- Add a tag ruleset for `v*` that forbids updates and deletion and, if GitHub
  supports it, restricts creation to GitHub Actions and administrators. The pull
  model trusts the tags: a formula is the template and archive at a tag.
- The `tag` job is the only job with persisted checkout credentials and
  `contents: write`.

## Accepted hazards

- Homebrew builds the bottles with its own `rust`, while source CI uses the
  repository’s pinned toolchain. A bump of `rust-version` past Homebrew’s
  formula fails that version’s bottle builds; versions after Homebrew catches up
  pass.
- A version reaches the tap only with all three bottles. If it fails to build or
  test on one platform, `bump` keeps waiting for its release and `bottle`
  rebuilds it every 30 minutes, until a newer tag builds on all three. Every
  `bottle` run fails meanwhile, which hides a failure of its `bump` job, so
  check that job in each failed run.
- A release reaches the tap up to about 45 minutes after its tag: up to 30
  minutes until `bottle` runs, then its builds and the pull request’s checks.
- `bump` runs only after every `build` and `publish` job of its run, and a
  `bottle` run, scheduled or started by hand, waits for the one in progress. A
  build that hangs until its 60-minute timeout, or waits for a runner, therefore
  delays `bump` for every project, including the retry of a pull request for a
  release that an earlier run published.
- The bottles are no more trustworthy than the source tag: a build runs the
  source’s build scripts, and the attestation proves only that `bottle.yml` on
  `main` published the manifest. One `bottle` run builds every planned project,
  and any job in a run can replace the run’s artifacts, so a build script of one
  project can replace the bottles of another before its `publish` job attests
  them. The bottles of each pulled project are therefore no more trustworthy
  than the sources of all of them.
- A leaked App key can publish a release `<name>-<version>` before `bottle`
  does. The guard rejects it, because the App, not `github-actions[bot]`,
  created it and its manifest is not attested, but that version can then never
  get bottles: GitHub does not let the tag name of a deleted immutable release
  be reused, so only a newer source tag reaches the tap. The names are
  predictable, so the key can also publish releases for future versions and
  block them the same way.
- The source checksum is of GitHub’s generated tag archive. GitHub does not
  guarantee that the archive stays stable. If it changes after the release
  `<name>-<version>` is published, the release’s manifest no longer names the
  source: `bump` fails on every run, the guard rejects the pull request, and
  `bottle` does not rebuild a published release, so the version waits for the
  next tag. If the pull request had already merged, the bottles still pour, but
  building from source fails until the next release.
- `bump` requests auto-merge through GraphQL. GitHub refuses that for a pull
  request that already merges cleanly (no pending required checks), and the run
  fails with GitHub’s message; merge the pull request by hand. The required
  checks keep a fresh release pull request out of that state.
- The guard stops a leaked App key from changing tooling or formulae outside a
  release, provided that the rulesets require pull requests on `main` and
  restrict updates to other branches. The key can still enable auto-merge on an
  open pull request, which then merges its author’s content once the checks
  pass. The guard does not make source repositories untrusted: a compromised
  source repository, or anyone who can create its `v0.` tags, can publish a
  malicious formula.
- GitHub disables scheduled workflows of a public repository after 60 days
  without repository activity. If every project has been quiet that long,
  re-enable `Bottle` in the Actions tab, or a later release is never pulled.

## Recovery

- A failed `plan`, `build`, or `publish` job leaves at most a draft release,
  which the next run for the same version replaces. A bad published bottle
  cannot be replaced, since releases are immutable and bottles have no rebuild
  number: tag a new source version. A release published while immutable releases
  were off fails the guard and is never rebuilt; delete it and its tag, and the
  next run publishes the version again.
- A failed `bump` job leaves at most a branch, a commit, or a pull request
  without auto-merge. Re-run only the `Bump formulae` job, which continues from
  there; “Re-run failed jobs” would also redo the run’s failed builds and every
  `publish` job after them, and a `publish` job fails if its release is already
  published. If the required checks have already passed, GitHub refuses
  auto-merge; merge the pull request by hand.
- `bump` ignores a tag whose date does not exist or is in the future, such as
  `v0.29991231.1`. Once a formula with such a version has merged, deleting the
  tag is not enough, because only newer versions merge: an admin must push a fix
  to `main` around the ruleset.
- A formula that fails the tap checks leaves a red pull request. Fix the
  template and push a new commit; its tag supersedes the old one, and `bump`
  closes the old pull request.
- A `Check release PR` run that fails on a GitHub error is not retried, and
  `bump` does not trigger it again: re-run the failed job. Its message says
  “rejected” even then.
- Closing a release pull request, or turning off its auto-merge, does not hold
  the version back: the next `bump` job opens it again or re-enables auto-merge.
  Disable the `Bottle` workflow and cancel its unfinished runs, or tag a newer
  version, to stop that.
- A Typeface/Off release pull request that changes the cask beyond its `version`
  and `sha256` lines, such as with a new `depends_on`, fails the guard. Make
  that change first in a pull request by a person.
- To stop all pulling and building, disable the `Bottle` workflow and cancel its
  unfinished runs; disabling a workflow does not cancel them.
