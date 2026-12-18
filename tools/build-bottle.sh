#!/usr/bin/env bash
# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

# usage: tools/build-bottle.sh NAME BOTTLE_TAG PLAN_DIR OUT_DIR
#
# Builds the bottle of the pulled formula NAME for BOTTLE_TAG from the formula
# and source identity that release-tools bottle-plan wrote to PLAN_DIR, pours
# it back, and leaves the bottle and its cellar in OUT_DIR for publish-bottles.sh.
set -euo pipefail

die() {
	echo "$*" >&2
	exit 1
}

(($# == 4)) || die "usage: tools/build-bottle.sh NAME BOTTLE_TAG PLAN_DIR OUT_DIR"
name=$1
bottle_tag=$2
plan_dir=$(cd "$3" && pwd -P)
mkdir -p "$4"
out_dir=$(cd "$4" && pwd -P)
cd "$(dirname "$0")/.."

version=$(jq --exit-status --raw-output --arg name "$name" 'select(.name == $name) | .version' "$plan_dir/$name.json")
revision=$(jq --exit-status --raw-output '.revision' "$plan_dir/$name.json")
[[ $revision =~ ^[0-9a-f]{40}$ ]] || die "Invalid revision in $plan_dir/$name.json"
formula=shields/tap/$name

cp "$plan_dir/$name.rb" "Formula/$name.rb"
./tools/setup-tap.sh
if brew list --versions "$formula" >/dev/null 2>&1; then
	die "Bottle building requires a clean installation of $formula"
fi
brew audit --strict --formula "$formula"

check_installed() {
	local identity
	identity=$("$(brew --prefix "$formula")/bin/$name" --version)
	[[ $identity == "$version ($revision)" ]] ||
		die "$name identifies another release: --version printed \"$identity\", want \"$version ($revision)\""
	brew test "$formula"
}

brew install --build-bottle "$formula"
check_installed

work_dir=$(mktemp -d "${TMPDIR:-/tmp}/build-bottle.XXXXXX")
trap 'rm -rf "$work_dir"' EXIT
(cd "$work_dir" && brew bottle --json --no-rebuild "$formula")
bottle_json=$(jq --exit-status --arg formula "$formula" --arg tag "$bottle_tag" '
  if keys != [$formula] then error("unexpected formulae") else .[$formula].bottle end
  | if (.tags | keys) != [$tag] then error("unexpected bottle tags: \(.tags | keys)")
    elif .rebuild != 0 then error("unexpected rebuild \(.rebuild)")
    else {cellar, file: .tags[$tag].filename, local: .tags[$tag].local_filename} end' \
	"$work_dir"/*.bottle.json)
cellar=$(jq --raw-output '.cellar' <<<"$bottle_json")
case $cellar in
any | any_skip_relocation) ;;
*) die "Bottle of $formula for $bottle_tag needs the cellar $cellar, not a relocatable one" ;;
esac
file=$(jq --raw-output '.file' <<<"$bottle_json")
[[ $file == "$name-$version.$bottle_tag.bottle.tar.gz" ]] || die "Unexpected bottle file name: $file"
mv "$work_dir/$(jq --raw-output '.local' <<<"$bottle_json")" "$out_dir/$file"
while IFS= read -r entry; do
	[[ $entry == "$name/" || $entry == "$name/$version/"* ]] || die "Bottle entry outside $name/$version: $entry"
done < <(tar -tzf "$out_dir/$file")

brew uninstall "$formula"
# Uninstalling the formula also withdraws its trust.
brew trust --formula "$formula"
brew install --force-bottle "$out_dir/$file"
check_installed
brew uninstall "$formula"

jq --null-input --arg tag "$bottle_tag" --arg cellar "$cellar" --arg file "$file" \
	'{tag: $tag, cellar: $cellar, file: $file}' >"$out_dir/$bottle_tag.json"
