# Copyright © 2026 Michael Shields
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

SHELL := /bin/bash
.SHELLFLAGS := -euo pipefail -c
SHELL_SCRIPTS := tools/*.sh internal/formulatest/testdata/fake.sh internal/guard/testdata/gh.sh
GO_TOOL := go tool -modfile=tools/lint/go.mod
GO_SOURCES := cmd internal

.PHONY: setup ci-setup setup-tap build lint fmt test run
setup: setup-tap
	bun install --frozen-lockfile
	lefthook install

ci-setup:
	brew install lefthook shellcheck shfmt zizmor ripgrep jq
	git fetch --no-tags origin +refs/heads/main:refs/remotes/origin/main
	$(MAKE) setup

setup-tap:
	./tools/setup-tap.sh

build: lint

lint: actions-lock-verify-local
	./tools/check-notices.sh
	bunx --no-install prettier --check .
	shellcheck --external-sources --source-path=SCRIPTDIR $(SHELL_SCRIPTS)
	shfmt -d $(SHELL_SCRIPTS)
	set -euo pipefail; unformatted="$$($(GO_TOOL) gofumpt -l $(GO_SOURCES))"; \
		if [[ -n $$unformatted ]]; then echo "Needs gofumpt:" >&2; echo "$$unformatted" >&2; exit 1; fi
	go vet ./...
	$(GO_TOOL) golangci-lint run ./...
	./tools/style.sh
	if [[ -d .github/workflows ]]; then zizmor --persona pedantic --strict-collection .; fi

fmt:
	bunx --no-install prettier --write .
	shfmt -w $(SHELL_SCRIPTS)
	$(GO_TOOL) gofumpt -w $(GO_SOURCES)
	./tools/style.sh --fix

test:
	go test -race ./...
	./tools/test-version.sh
	./tools/test-verification.sh
	./tools/test-cask-fixture.sh
	./tools/test-bottle-tools.sh

.PHONY: test-bottle test-cask test-formulae

test-bottle: setup-tap
	./tools/test-bottle.sh

test-cask: setup-tap
	./tools/test-cask.sh

test-formulae: setup-tap
	go run ./cmd/release-tools test-formulae

run: test

.PHONY: actions-lock-install actions-lock actions-lock-verify-local actions-lock-verify

actions-lock-install:
	gh extension install github/gh-actions-lock --pin v0.5.1 --force

actions-lock:
	gh actions-lock --no-interactive

actions-lock-verify-local:
	gh actions-lock --verify-local

actions-lock-verify:
	gh actions-lock --verify
