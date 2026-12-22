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

# Shields’s Homebrew tap

Homebrew packages for command-line utilities and macOS apps. A scheduled
workflow in this tap notices new release tags of ghist and freshl, builds their
bottles, and opens a pull request for each. The release pipelines of
mute-on-lock and Typeface/Off open their own pull requests. Required checks
verify each changed formula or cask against its source release before GitHub
merges the update.

| Package                                       | Kind                                            |
| --------------------------------------------- | ----------------------------------------------- |
| [mute-on-lock](https://msrl.dev/mute-on-lock) | Bottled for Apple silicon macOS, with a service |
| [ghist](https://msrl.dev/ghist)               | Bottled for macOS 15 and later and Linux        |
| [freshl](https://msrl.dev/freshl)             | Bottled for macOS 15 and later and Linux        |
| Typeface/Off (cask)                           | Notarized disk image                            |

A formula appears in the tap when the pull request for its first release merges.
The ghist and freshl bottles are for Apple silicon with macOS 15 or later and
for Linux on arm64 and x86_64; with a glibc older than 2.39, Homebrew installs
its own to run them. On other Macs Homebrew builds them from source, which
installs its `rust` formula.

```sh
brew install shields/tap/ghist
brew install shields/tap/freshl
brew install shields/tap/mute-on-lock
brew services start shields/tap/mute-on-lock
brew install --cask shields/tap/typefaceoff
```

Run `brew update` and `brew upgrade` to get a release, then
`brew services restart shields/tap/mute-on-lock` to run a new mute-on-lock. Each
source project owns its versioning. Every Homebrew build reports its version and
source revision with `--version`.

For development, install Go (the version in `go.mod`), Bun, and Homebrew, then
run `make ci-setup` and `make lint test`. `make setup`, `make lint` and
`make fmt` depend on `bun-install`, a phony target that runs `bun install` on
every make and changes nothing when the install is current. It installs the Bun
that `package.json` pins for this platform in its `@oven/bun-*` entry, checks
its version, and `make` then runs it. The install runs a Bun from outside
`node_modules` unless the installed build is the pinned version. Before it
installs, make checks that `packageManager` equals this platform's pin; the
frozen lockfile rejects another platform's pin that disagrees with `bun.lock`. A
build whose binary does not run is reported with a message to remove
`node_modules/@oven/BUILD/package.json` and run make again, then
`bun pm cache rm` if that fails, not repaired. The release tooling is the Go
program in `cmd/release-tools`; `make test` runs its tests
(`go test -race ./...`) and the shell tests without installing anything.
`make setup`, `make test-bottle`, `make test-cask`, and `make test-formulae`
register the local repository as `shields/tap` when it is untapped and copy the
checked-out formulae and cask into the tap used by Homebrew. This ensures that
local tests and CI test the working tree. `make test-bottle` qualifies
mute-on-lock and `make test-cask` audits a changed Typeface/Off cask and checks
that it pins the immutable release’s disk image. `make test-formulae` pours and
removes the bottles of the pulled formulae that changed since `origin/main`,
uncommitted changes included, or of all of them when anything outside `Formula/`
and `Casks/` changed or `TAP_TEST_ALL=1`. It needs a host that the bottles pour
on, and `GH_TOKEN` (any GitHub token that can read public repositories) when it
selects a formula. Set `TAP_BASE_REF` to compare with another revision.

How a version reaches the tap, the pull request checks, and the setup that they
need are described in [docs/releases.md](docs/releases.md).

Copyright © 2026 Michael Shields. Licensed under Apache-2.0; see
[LICENSE](LICENSE).
