#!/usr/bin/env bash
# Part of OpenTendril
# SPDX-License-Identifier: Apache-2.0
# Purpose: Bind Compose Greenhouse bundles to this checkout's build identity.
set -euo pipefail

repo_root="$(cd "$(dirname "$0")/.." && pwd)"
version="$(tr -d '[:space:]' <"$repo_root/VERSION")"
revision="$(git -C "$repo_root" rev-parse --verify HEAD)"
[[ -n "$version" ]] || { echo "canonical VERSION is missing or empty" >&2; exit 1; }
[[ "$revision" =~ ^[0-9a-fA-F]{40,64}$ ]] || { echo "checkout revision is not a full commit ID" >&2; exit 1; }

export OT_VERSION="$version"
export OT_REVISION="$revision"
export OT_BUILD_KIND=development
exec docker compose "$@"
