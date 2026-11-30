#!/bin/bash
# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

set -euo pipefail
cd "$(dirname "$0")/.."
repository_root="$(pwd -P)"
if ! compgen -G 'Formula/*.rb' >/dev/null && [[ ! -f Casks/typefaceoff.rb ]]; then
	exit 0
fi
if ! brew tap | rg --quiet --line-regexp 'shields/tap'; then
	brew tap shields/tap "$repository_root"
fi
tap_root="$(brew --repository shields/tap)"
if [[ -f Formula/mute-on-lock.rb ]]; then
	mkdir -p "$tap_root/Formula"
	if [[ "$(cd "$tap_root" && pwd -P)" != "$repository_root" ]]; then
		cp Formula/mute-on-lock.rb "$tap_root/Formula/mute-on-lock.rb"
	fi
	# Non-official formulae require trust: https://docs.brew.sh/Homebrew-Security-and-Supply-Chain
	brew trust --formula shields/tap/mute-on-lock
fi
# Formulae that the tap pulls from tags are qualified by release-tools test-formulae.
for formula in Formula/*.rb; do
	[[ -f $formula && $formula != Formula/mute-on-lock.rb ]] || continue
	name="${formula##*/}"
	name="${name%.rb}"
	if [[ "$(cd "$tap_root" && pwd -P)" != "$repository_root" ]]; then
		mkdir -p "$tap_root/Formula"
		cp "$formula" "$tap_root/$formula"
	fi
	brew trust --formula "shields/tap/$name"
done
if [[ -f Casks/typefaceoff.rb ]]; then
	if [[ "$(cd "$tap_root" && pwd -P)" != "$repository_root" ]]; then
		mkdir -p "$tap_root/Casks"
		cp Casks/typefaceoff.rb "$tap_root/Casks/typefaceoff.rb"
	fi
	brew trust --cask shields/tap/typefaceoff
fi
