#!/usr/bin/env bash
# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

# usage: tools/publish-bottles.sh manifest NAME PLAN_DIR BOTTLES_DIR OUT_DIR
#        tools/publish-bottles.sh release OUT_DIR
#
# manifest collects the bottles that build-bottle.sh left in
# BOTTLES_DIR/bottle-NAME-TAG and writes them to OUT_DIR with bottles.json,
# the manifest that internal/bottle reads. It treats the build output as
# untrusted data: it checks the names and cellars and computes the checksums
# itself. release publishes the files in OUT_DIR as the tap release
# NAME-VERSION, replacing a draft that an earlier run left.
set -euo pipefail

die() {
	echo "$*" >&2
	exit 1
}

# These are the tags of internal/bottle.Tags, in the order that brew bottle writes them.
tags=(arm64_sequoia arm64_linux x86_64_linux)

manifest() {
	local name=$1 plan_dir=$2 bottles_dir=$3 out_dir=$4 identity version tag dir file cellar sum bottles=()
	identity=$(jq --exit-status --arg name "$name" '
	  if keys != ["name", "revision", "sourceSHA256", "version"] or .name != $name
	    or (.revision | test("^[0-9a-f]{40}$") | not) or (.sourceSHA256 | test("^[0-9a-f]{64}$") | not)
	  then error("invalid identity") else . end' "$plan_dir/$name.json")
	version=$(jq --raw-output '.version' <<<"$identity")
	[[ $version =~ ^0\.[0-9]{8}\.[1-9][0-9]*$ ]] || die "Invalid version: $version"
	mkdir -p "$out_dir"
	for tag in "${tags[@]}"; do
		dir=$bottles_dir/bottle-$name-$tag
		file=$name-$version.$tag.bottle.tar.gz
		cellar=$(jq --exit-status --raw-output --arg tag "$tag" --arg file "$file" '
		  if keys != ["cellar", "file", "tag"] or .tag != $tag or .file != $file
		    or (.cellar | IN("any", "any_skip_relocation") | not)
		  then error("invalid bottle description") else .cellar end' "$dir/$tag.json")
		[[ -f $dir/$file && ! -L $dir/$file ]] || die "Missing bottle $dir/$file"
		sum=$(sha256sum "$dir/$file" | cut -d ' ' -f 1)
		cp "$dir/$file" "$out_dir/$file"
		bottles+=("$(jq --null-input --compact-output --arg tag "$tag" --arg cellar "$cellar" --arg sha256 "$sum" \
			'{tag: $tag, cellar: $cellar, sha256: $sha256}')")
	done
	printf '%s\n' "${bottles[@]}" | jq --slurp --argjson identity "$identity" '{
	  name: $identity.name, version: $identity.version, revision: $identity.revision,
	  sourceSHA256: $identity.sourceSHA256, bottles: .}' >"$out_dir/bottles.json"
}

release() {
	local out_dir=$1 name version tag response drafts id
	: "${GITHUB_REPOSITORY:?}"
	name=$(jq --exit-status --raw-output '.name' "$out_dir/bottles.json")
	version=$(jq --exit-status --raw-output '.version' "$out_dir/bottles.json")
	tag=$name-$version
	if response=$(gh api "repos/$GITHUB_REPOSITORY/releases/tags/$tag" 2>&1); then
		die "Release $tag is already published"
	elif [[ $response != *"(HTTP 404)"* ]]; then
		die "$response"
	fi
	drafts=$(gh api --paginate "repos/$GITHUB_REPOSITORY/releases?per_page=100" \
		--jq ".[] | select(.draft and .tag_name == \"$tag\") | .id")
	for id in $drafts; do
		gh api --method DELETE "repos/$GITHUB_REPOSITORY/releases/$id"
	done
	gh release create "$tag" "$out_dir"/* --repo "$GITHUB_REPOSITORY" --draft --latest=false \
		--title "$name $version" \
		--notes "Bottles of $name $version, built from https://github.com/shields/$name/tree/v$version"
	gh release edit "$tag" --repo "$GITHUB_REPOSITORY" --draft=false --latest=false
}

case ${1-} in
manifest)
	(($# == 5)) || die "usage: tools/publish-bottles.sh manifest NAME PLAN_DIR BOTTLES_DIR OUT_DIR"
	manifest "$2" "$3" "$4" "$5"
	;;
release)
	(($# == 2)) || die "usage: tools/publish-bottles.sh release OUT_DIR"
	release "$2"
	;;
*) die "usage: tools/publish-bottles.sh <manifest|release> ..." ;;
esac
