#!/bin/sh
# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0
#
# Stands in for gh in the guard tests. The tests symlink it as <dir>/gh and keep
# its exit status in <dir>/status; it appends its arguments to <dir>/calls.
dir=$(dirname "$0")
printf '%s\n' "$*" >>"$dir/calls"
exit "$(cat "$dir/status")"
