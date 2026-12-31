#!/usr/bin/env bash
# Part of OpenTendril
# SPDX-License-Identifier: Apache-2.0
# Purpose: Check that the Compose Greenhouse wrapper supplies exact build identity.
set -euo pipefail

repo_root="$(cd "$(dirname "$0")/.." && pwd)"
test_root="$(mktemp -d)"
trap 'rm -rf "$test_root"' EXIT
mkdir -p "$test_root/bin"
cat >"$test_root/bin/git" <<'GIT'
#!/usr/bin/env bash
[[ "$1" = -C && "$3" = rev-parse && "$4" = --verify && "$5" = HEAD ]] || exit 2
printf '%s
' '0123456789abcdef0123456789abcdef01234567'
GIT
cat >"$test_root/bin/docker" <<'DOCKER'
#!/usr/bin/env bash
[[ "$1" = compose ]] || exit 2
printf '%s
' "$OT_VERSION" "$OT_REVISION" "$OT_BUILD_KIND" "$@" >"$GREENHOUSE_COMPOSE_TEST_OUTPUT"
DOCKER
chmod +x "$test_root/bin/git" "$test_root/bin/docker"
grep -F -- 'OT_BUILD_KIND: ${OT_BUILD_KIND:-development}' "$repo_root/docker-compose.yml" >/dev/null || { echo "Compose does not pass build kind to the Docker build" >&2; exit 1; }
grep -F -- 'ARG OT_BUILD_KIND=development' "$repo_root/ui/Dockerfile" >/dev/null || { echo "Dockerfile does not default to development build identity" >&2; exit 1; }
expected_version="$(tr -d '[:space:]' <"$repo_root/VERSION")"
GREENHOUSE_COMPOSE_TEST_OUTPUT="$test_root/output" PATH="$test_root/bin:$PATH" OT_VERSION=wrong OT_REVISION=wrong   bash "$repo_root/scripts/greenhouse-compose.sh" --profile ui build
actual_version="$(sed -n '1p' "$test_root/output")"
actual_revision="$(sed -n '2p' "$test_root/output")"
[ "$actual_version" = "$expected_version" ] || { echo "wrong Compose build version: $actual_version" >&2; exit 1; }
[ "$actual_revision" = "0123456789abcdef0123456789abcdef01234567" ] || { echo "wrong Compose build revision: $actual_revision" >&2; exit 1; }
[ "$(sed -n '3p' "$test_root/output")" = development ] || { echo "Compose build was not identified as development" >&2; exit 1; }
[ "$(sed -n '4p' "$test_root/output")" = compose ] || exit 1
[ "$(sed -n '5p' "$test_root/output")" = --profile ] || exit 1
[ "$(sed -n '6p' "$test_root/output")" = ui ] || exit 1
[ "$(sed -n '7p' "$test_root/output")" = build ] || exit 1
printf 'Compose Greenhouse development version, revision, and build kind are bound to the checkout.
'
