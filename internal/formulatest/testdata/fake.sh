#!/bin/bash
# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0
#
# Stands in for Homebrew and for the executables it installs. The tests symlink
# it as <root>/bin/brew and as <root>/prefix/<name>/bin/<name>, and keep in
# <root> versions/<name> (what <name> --version prints), fail ("<arg1> <arg2>"
# of the brew call that fails), status (its exit status, default 1), and
# installed (the names that brew list finds).
self=${0##*/}
if [[ $self != brew ]]; then
	[[ ${1-} == --version ]] || exit 2
	cat "${0%/prefix/*}/versions/$self"
	exit
fi
root=${0%/bin/brew}
echo "brew $*" >&2
if [[ "$1 $2" == "$(cat "$root/fail" 2>/dev/null)" ]]; then
	echo "brew: induced failure" >&2
	exit "$(cat "$root/status" 2>/dev/null || echo 1)"
fi
case $1 in
--prefix) echo "$root/prefix/${2##*/}" ;;
list) [[ -f $root/installed ]] && grep -qxF "${3##*/}" "$root/installed" ;;
info) cat "$root/info" 2>/dev/null || echo '{"formulae":[{"installed":[{"poured_from_bottle":true}]}]}' ;;
*) ;;
esac
