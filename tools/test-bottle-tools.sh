#!/usr/bin/env bash
# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

# Tests build-bottle.sh and publish-bottles.sh against mock brew, gh, and
# ghist commands. Invoked as one of those names, this script is the mock.
set -euo pipefail

version=0.20261010.1
revision=$(printf 'a%.0s' {1..40})

case ${0##*/} in
brew)
	printf 'brew %s\n' "$*" >>"$MOCK_LOG"
	case $1 in
	list) exit 1 ;;
	--prefix) printf '%s\n' "$MOCK_ROOT/prefix" ;;
	bottle)
		[[ "$*" == "bottle --json --no-rebuild shields/tap/ghist" ]] || exit 64
		mkdir -p ghist/$version
		printf 'ghist\n' >ghist/$version/ghist
		if [[ $MOCK_SCENARIO == outside ]]; then printf 'x\n' >escape; fi
		entries=(ghist)
		if [[ $MOCK_SCENARIO == outside ]]; then entries+=(escape); fi
		tar -czf "ghist--$version.arm64_linux.bottle.tar.gz" "${entries[@]}"
		tag=arm64_linux cellar=any rebuild=0 file=ghist-$version.arm64_linux.bottle.tar.gz
		case $MOCK_SCENARIO in
		tag) tag=arm64_sequoia ;;
		cellar) cellar=/home/linuxbrew/.linuxbrew/Cellar ;;
		rebuild) rebuild=1 ;;
		filename) file=ghist-0.20261010.2.arm64_linux.bottle.tar.gz ;;
		*) ;;
		esac
		jq --null-input --arg tag "$tag" --arg cellar "$cellar" --argjson rebuild "$rebuild" --arg file "$file" \
			--arg local "ghist--$version.arm64_linux.bottle.tar.gz" \
			'{"shields/tap/ghist": {bottle: {cellar: $cellar, rebuild: $rebuild,
			  tags: {($tag): {filename: $file, local_filename: $local, sha256: ("0" * 64)}}}}}' \
			>"ghist--$version.arm64_linux.bottle.json"
		;;
	audit | install | test | uninstall | trust) ;;
	*) exit 64 ;;
	esac
	exit 0
	;;
ghist)
	[[ $1 == --version ]] || exit 64
	if [[ $MOCK_SCENARIO == identity ]]; then
		printf '%s\n' "$version"
	else
		printf '%s (%s)\n' "$version" "$revision"
	fi
	exit 0
	;;
gh)
	printf 'gh %s\n' "$*" >>"$MOCK_LOG"
	case "$1 $2" in
	"api repos/shields/homebrew-tap/releases/tags/ghist-$version")
		case $MOCK_SCENARIO in
		published) printf '{}\n' ;;
		api_error)
			echo "gh: Server Error (HTTP 500)" >&2
			exit 1
			;;
		*)
			echo "gh: Not Found (HTTP 404)" >&2
			exit 1
			;;
		esac
		;;
	"api --paginate") printf '17\n' ;;
	"api --method" | "release create" | "release edit") ;;
	*) exit 64 ;;
	esac
	exit 0
	;;
esac

cd "$(dirname "$0")/.."
test_directory=$(mktemp -d "${TMPDIR:-/tmp}/bottle-tools-test.XXXXXX")
trap 'rm -rf "$test_directory"' EXIT
mkdir -p "$test_directory/bin" "$test_directory/prefix/bin"
cp tools/test-bottle-tools.sh "$test_directory/bin/mock-command"
chmod +x "$test_directory/bin/mock-command"
for command in brew gh; do ln -s mock-command "$test_directory/bin/$command"; done
ln -s "$test_directory/bin/mock-command" "$test_directory/prefix/bin/ghist"
export MOCK_ROOT=$test_directory MOCK_LOG=$test_directory/calls
export PATH=$test_directory/bin:$PATH

# build-bottle.sh runs in a copy of the tap whose setup-tap.sh does nothing.
build_tap() {
	local dir=$test_directory/tap
	rm -rf "$dir"
	mkdir -p "$dir/tools" "$dir/Formula"
	cp tools/build-bottle.sh "$dir/tools/"
	printf '#!/usr/bin/env bash\n' >"$dir/tools/setup-tap.sh"
	chmod +x "$dir/tools/setup-tap.sh"
	printf '%s\n' "$dir"
}

plan=$test_directory/plan
mkdir -p "$plan"
printf 'class Ghist < Formula\nend\n' >"$plan/ghist.rb"
jq --null-input --arg version "$version" --arg revision "$revision" \
	'{name: "ghist", version: $version, revision: $revision, sourceSHA256: ("c" * 64)}' >"$plan/ghist.json"

fail=0
for scenario in valid tag cellar rebuild filename outside identity; do
	export MOCK_SCENARIO=$scenario
	: >"$MOCK_LOG"
	out=$test_directory/out-$scenario
	status=0
	(cd "$(build_tap)" && /bin/bash tools/build-bottle.sh ghist arm64_linux "$plan" "$out") \
		>"$test_directory/output" 2>&1 || status=$?
	if [[ $scenario == valid ]]; then
		if ((status != 0)) ||
			! jq --exit-status --arg file "ghist-$version.arm64_linux.bottle.tar.gz" \
				'. == {tag: "arm64_linux", cellar: "any", file: $file}' "$out/arm64_linux.json" >/dev/null ||
			[[ ! -f $out/ghist-$version.arm64_linux.bottle.tar.gz ]] ||
			! grep -qx "brew install --force-bottle .*/out-valid/ghist-$version.arm64_linux.bottle.tar.gz" "$MOCK_LOG"; then
			echo "build-bottle.sh rejected a valid bottle:" >&2
			cat "$test_directory/output" >&2
			fail=1
		fi
	elif ((status == 0)); then
		echo "build-bottle.sh accepted an invalid bottle: $scenario" >&2
		fail=1
	fi
done

bottles=$test_directory/bottles
tags=(arm64_sequoia arm64_linux x86_64_linux)
make_bottles() {
	local tag file
	rm -rf "$bottles"
	for tag in "${tags[@]}"; do
		file=ghist-$version.$tag.bottle.tar.gz
		mkdir -p "$bottles/bottle-ghist-$tag"
		printf '%s\n' "$tag" >"$bottles/bottle-ghist-$tag/$file"
		jq --null-input --arg tag "$tag" --arg file "$file" '{tag: $tag, cellar: "any", file: $file}' \
			>"$bottles/bottle-ghist-$tag/$tag.json"
	done
}
for scenario in valid missing renamed cellar symlink extra_key; do
	make_bottles
	case $scenario in
	missing) rm -r "$bottles/bottle-ghist-x86_64_linux" ;;
	renamed) jq '.file = "ghist.tar.gz"' "$bottles/bottle-ghist-arm64_linux/arm64_linux.json" >"$test_directory/j" &&
		mv "$test_directory/j" "$bottles/bottle-ghist-arm64_linux/arm64_linux.json" ;;
	cellar) jq '.cellar = "/opt/homebrew/Cellar"' "$bottles/bottle-ghist-arm64_sequoia/arm64_sequoia.json" >"$test_directory/j" &&
		mv "$test_directory/j" "$bottles/bottle-ghist-arm64_sequoia/arm64_sequoia.json" ;;
	symlink)
		file=$bottles/bottle-ghist-arm64_linux/ghist-$version.arm64_linux.bottle.tar.gz
		mv "$file" "$test_directory/target"
		ln -s "$test_directory/target" "$file"
		;;
	extra_key) jq '.sha256 = "x"' "$bottles/bottle-ghist-arm64_linux/arm64_linux.json" >"$test_directory/j" &&
		mv "$test_directory/j" "$bottles/bottle-ghist-arm64_linux/arm64_linux.json" ;;
	*) ;;
	esac
	out=$test_directory/release-$scenario
	status=0
	/bin/bash tools/publish-bottles.sh manifest ghist "$plan" "$bottles" "$out" >"$test_directory/output" 2>&1 || status=$?
	if [[ $scenario == valid ]]; then
		expected=$(jq --null-input --arg version "$version" --arg revision "$revision" \
			--arg s1 "$(printf 'arm64_sequoia\n' | sha256sum | cut -d ' ' -f 1)" \
			--arg s2 "$(printf 'arm64_linux\n' | sha256sum | cut -d ' ' -f 1)" \
			--arg s3 "$(printf 'x86_64_linux\n' | sha256sum | cut -d ' ' -f 1)" \
			'{name: "ghist", version: $version, revision: $revision, sourceSHA256: ("c" * 64), bottles: [
			  {tag: "arm64_sequoia", cellar: "any", sha256: $s1},
			  {tag: "arm64_linux", cellar: "any", sha256: $s2},
			  {tag: "x86_64_linux", cellar: "any", sha256: $s3}]}')
		if ((status != 0)) || [[ $(jq --compact-output . "$out/bottles.json") != "$(jq --compact-output . <<<"$expected")" ]] ||
			[[ $(find "$out" -type f | wc -l) -ne 4 ]]; then
			echo "publish-bottles.sh manifest rejected valid bottles:" >&2
			cat "$test_directory/output" >&2
			fail=1
		fi
	elif ((status == 0)); then
		echo "publish-bottles.sh manifest accepted invalid bottles: $scenario" >&2
		fail=1
	fi
done

export GITHUB_REPOSITORY=shields/homebrew-tap
for scenario in valid published api_error; do
	export MOCK_SCENARIO=$scenario
	: >"$MOCK_LOG"
	status=0
	/bin/bash tools/publish-bottles.sh release "$test_directory/release-valid" >"$test_directory/output" 2>&1 || status=$?
	if [[ $scenario == valid ]]; then
		if ((status != 0)) || [[ $(sed 's/ [^ ]*release-valid\// /g' "$MOCK_LOG") != "gh api repos/shields/homebrew-tap/releases/tags/ghist-$version
gh api --paginate repos/shields/homebrew-tap/releases?per_page=100 --jq .[] | select(.draft and .tag_name == \"ghist-$version\") | .id
gh api --method DELETE repos/shields/homebrew-tap/releases/17
gh release create ghist-$version bottles.json ghist-$version.arm64_linux.bottle.tar.gz ghist-$version.arm64_sequoia.bottle.tar.gz ghist-$version.x86_64_linux.bottle.tar.gz --repo shields/homebrew-tap --draft --latest=false --title ghist $version --notes Bottles of ghist $version, built from https://github.com/shields/ghist/tree/v$version
gh release edit ghist-$version --repo shields/homebrew-tap --draft=false --latest=false" ]]; then
			echo "publish-bottles.sh release did not publish:" >&2
			cat "$test_directory/output" "$MOCK_LOG" >&2
			fail=1
		fi
	elif ((status == 0)) || grep -q 'release create' "$MOCK_LOG"; then
		echo "publish-bottles.sh release published despite: $scenario" >&2
		fail=1
	fi
done
exit "$fail"
