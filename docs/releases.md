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
itself. The tap’s scheduled `bump` workflow notices a newer tag and opens a pull
request that moves the formula to it. Required checks verify the formula before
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
2. `bump` runs every 30 minutes and on demand (`workflow_dispatch`), one run at
   a time, in the environment `release`, which holds the App key. For each
   project it takes the greatest valid `v0.*` tag (an annotated tag is peeled to
   its commit) and does nothing unless that version is newer than the formula on
   tap `main`.
3. It renders `packaging/homebrew/formula.rb.in` as it is at the tagged commit,
   filling `@@VERSION@@`, `@@REVISION@@` (the commit), and `@@SOURCE_SHA256@@`
   (the checksum of GitHub’s archive of the tag), and validates the result.
4. It closes older open release pull requests for the formula, commits the
   formula to `release/<name>-<version>` (cut from `main` after the closes, so a
   pull request that merged meanwhile fails the run before a branch exists),
   opens the pull request (`Add <name> <version>` or
   `Update <name> to <version>`), and enables squash auto-merge. It does nothing
   if an open pull request already has a newer version, and a rerun finishes
   whatever an earlier run left undone.
5. `Check tap` and `Check release PR` pass, and GitHub merges.

A failure of one project does not stop the others, but the run fails. There are
no retries: the next run, 30 minutes later or by hand, tries again.

`cmd/release-tools` is a Go program on the standard library only, with the
subcommands `bump`, `guard`, and `test-formulae`; each takes its inputs from
environment variables. Its linters come from the separate module `tools/lint`
through `go tool -modfile`. `bump` reads the public source repositories with the
job’s `GITHUB_TOKEN` and writes the tap with the App token in `GH_TOKEN`.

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
- It has no `version` line and no bottle fields.
- Its test block contains
  `assert_equal "#{version} (@@REVISION@@)", shell_output("#{bin}/<name> --version").strip`.
- It passes `brew style` and `brew audit --strict` once rendered. `desc` does
  not start with an article or the formula name, and is at most 80 characters.

`bump` and `guard` refuse a rendering that breaks the placeholder, `url`,
`sha256`, `version`, bottle, `desc`, `license`, and `homepage` rules. The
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
- A formula equals, byte for byte, what `bump` renders for tag `v<version>` of a
  pulled project (the same code), or the `mute-on-lock.rb` asset of the release
  `v<version>` of mute-on-lock. The cask must already be on tap `main` and may
  differ from it only in its `version` and `sha256` lines; `tools/test-cask.sh`
  checks that they name the release’s disk image.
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

- checks that the version is not a downgrade from the merge base with
  `TAP_BASE_REF`;
- refuses an existing installation of the formula, like `make test-bottle`;
- runs `brew audit --strict`;
- installs with `--build-from-source`;
- compares `--version` with `<version> (<commit>)`, where the commit is that of
  tag `v<version>` in `shields/<name>`, looked up with `GH_TOKEN`;
- runs `brew test` and uninstalls.

## Adding a project

1. In the source repository, add `packaging/homebrew/formula.rb.in`, the
   `--version` behavior above, a `tag` job that tags each commit of `main` after
   CI passes, and the tag ruleset below.
2. Add the name to `Pulled` in `internal/release/release.go`.

The formula appears in the tap when the pull request for its first tag merges.

## Owner setup

In this tap:

- Create the environment `release`, restrict its deployment branches to `main`,
  and add the secret `TAP_APP_PRIVATE_KEY` to it. The workflow mints a token for
  the App (client ID in `bump.yml`) limited to this repository, with contents
  and pull requests write.
- Require the checks `Check tap`, `Check release PR`, and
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

- A release reaches the tap up to about 30 minutes after its tag.
- Homebrew builds with its own `rust`, while source CI uses the repository’s
  pinned toolchain. A bump of `rust-version` past Homebrew’s formula fails that
  version’s tap pull request; versions after Homebrew catches up pass.
- The source checksum is of GitHub’s generated tag archive. GitHub does not
  guarantee that the archive stays stable; if it changed, the guard and the
  build fail on the pull request, and `bump` rewrites the open pull request’s
  formula on its next run. If the pull request had already merged, the formula
  stays broken until the next release.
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
  re-enable `Bump` in the Actions tab, or a later release is never pulled.

## Recovery

- A failed `bump` run leaves at most a branch, a commit, or a pull request
  without auto-merge. Rerun it, which continues from there. If the required
  checks have already passed, GitHub refuses auto-merge; merge the pull request
  by hand.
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
  the version back: the next `bump` run opens it again or re-enables auto-merge.
  Disable the `Bump` workflow, or tag a newer version, to stop that.
- A Typeface/Off release pull request that changes the cask beyond its `version`
  and `sha256` lines, such as with a new `depends_on`, fails the guard. Make
  that change first in a pull request by a person.
- To stop all pulling, disable the `Bump` workflow.
