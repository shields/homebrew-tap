#!/bin/bash
# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

set -euo pipefail
cd "$(dirname "$0")/.."
# Homebrew permits copyright and SPDX headers in formula files.
while IFS= read -r -d '' notice_file; do
	case $notice_file in
	.github/workflows/actions.lock | bun.lock | go.sum | tools/lint/go.sum) continue ;;
	esac
	if [[ $notice_file != LICENSE ]] && ! rg -q 'Copyright © (20[0-9]{2}(-|, ))*20[0-9]{2} Michael Shields' "$notice_file"; then
		echo "Missing copyright: $notice_file" >&2
		exit 1
	fi
	if ! rg -q 'Apache License|Apache-2.0' "$notice_file"; then
		echo "Missing license: $notice_file" >&2
		exit 1
	fi
done < <(git ls-files --cached --others --exclude-standard -z)
