#!/usr/bin/env bash
# Part of OpenTendril
# SPDX-License-Identifier: Apache-2.0
# Purpose: Verify event-level CI routing, including the full-verification path.
#
# Usage: scripts/ci-routing-test.sh
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
router="${script_dir}/ci-routing.sh"
workflow="${script_dir}/../.github/workflows/ci.yml"

failures=0
expected_full="$(printf '%s\n' \
    'sprout-python=true' \
    'stem-go=true' \
    'sprout-typescript=true' \
    'greenhouse-qualification=true')"

check_full() {
    local description="$1" event_name="$2" force_full="$3"
    local actual

    actual="$(printf '' | bash "$router" "$event_name" "$force_full")"
    if [ "$actual" != "$expected_full" ]; then
        echo "FAIL: ${description}"
        echo "  expected: $(echo "$expected_full" | tr '\n' ' ')"
        echo "  actual:   $(echo "$actual" | tr '\n' ' ')"
        failures=$((failures + 1))
    else
        echo "ok: ${description}"
    fi
}

check_route() {
    local description="$1" event_name="$2" force_full="$3" want="$4"
    shift 4
    local actual

    actual="$(printf '%s\n' "$@" | bash "$router" "$event_name" "$force_full")"
    if [ "$actual" != "$want" ]; then
        echo "FAIL: ${description}"
        echo "  paths:    $*"
        echo "  expected: $(echo "$want" | tr '\n' ' ')"
        echo "  actual:   $(echo "$actual" | tr '\n' ' ')"
        failures=$((failures + 1))
    else
        echo "ok: ${description}"
    fi
}

# These cases exercise the same router used by Detect required native checks;
# checking only ci-path-filter.sh would miss omissions in full verification.
check_full "push runs every required check" push false
check_full "manual dispatch runs every required check" workflow_dispatch ""
check_full "reusable workflow runs every required check by default" workflow_call false
check_full "release-forced reusable workflow runs every required check" workflow_call true
check_full "forced pull-request verification runs every required check" pull_request true

# Ordinary pull requests still use changed-path routing through that router.
go_and_greenhouse="$(printf '%s\n' \
    'sprout-python=false' \
    'stem-go=true' \
    'sprout-typescript=false' \
    'greenhouse-qualification=true')"
no_checks="$(printf '%s\n' \
    'sprout-python=false' \
    'stem-go=false' \
    'sprout-typescript=false' \
    'greenhouse-qualification=false')"
documentation_checks="$(printf '%s\n' \
    'sprout-python=false' \
    'stem-go=false' \
    'sprout-typescript=false' \
    'greenhouse-qualification=true')"
all_checks="$(printf '%s\n' \
    'sprout-python=true' \
    'stem-go=true' \
    'sprout-typescript=true' \
    'greenhouse-qualification=true')"
check_route "ordinary pull request keeps Go and Greenhouse path routing" pull_request false "$go_and_greenhouse" cmd/stem/main.go
check_route "ordinary Greenhouse documentation pull request runs packaged qualification" pull_request false "$documentation_checks" docs/GREENHOUSE.md
check_route "ordinary unknown path remains fail-closed" pull_request false "$all_checks" new-surface/config.yaml

if printf '' | bash "$router" pull_request invalid >/dev/null 2>&1; then
    echo "FAIL: invalid force-full value was accepted"
    failures=$((failures + 1))
else
    echo "ok: invalid force-full value is rejected"
fi

if ! grep -Fq 'bash scripts/ci-routing.sh' "$workflow"; then
    echo "FAIL: CI workflow does not invoke the tested router"
    failures=$((failures + 1))
else
    echo "ok: CI workflow invokes the tested router"
fi

if [ "$failures" -gt 0 ]; then
    echo
    echo "${failures} CI routing test(s) failed."
    exit 1
fi

echo
echo "All CI routing tests passed."
