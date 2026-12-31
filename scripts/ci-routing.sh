#!/usr/bin/env bash
# Part of OpenTendril
# SPDX-License-Identifier: Apache-2.0
# Purpose: Route CI events to changed-path or full native verification.
#
# Pull requests use the path filter on stdin unless full verification is
# explicitly forced. Every other event runs every required native check.
# Output is written in the format expected by GitHub Actions job outputs.
#
# Usage: scripts/ci-routing.sh <event-name> <force-full-verification>
set -euo pipefail

if [ "$#" -ne 2 ]; then
    echo "Usage: $0 <event-name> <force-full-verification>" >&2
    exit 2
fi

event_name="$1"
force_full_verification="$2"

if [ -z "$event_name" ]; then
    echo "CI event name must not be empty." >&2
    exit 2
fi

case "$force_full_verification" in
    ""|false)
        force_full=false
        ;;
    true)
        force_full=true
        ;;
    *)
        echo "force-full-verification must be true, false, or empty." >&2
        exit 2
        ;;
esac

if [ "$event_name" != "pull_request" ] || [ "$force_full" = true ]; then
    printf '%s\n' \
        'sprout-python=true' \
        'stem-go=true' \
        'sprout-typescript=true' \
        'greenhouse-qualification=true'
    exit 0
fi

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
exec bash "${script_dir}/ci-path-filter.sh"
