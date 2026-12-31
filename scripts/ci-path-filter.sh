#!/usr/bin/env bash
# Decides which native CI jobs a set of changed paths requires.
#
# Reads changed paths on stdin (one per line) and writes the job flags to
# stdout as `name=true|false` lines, ready to append to $GITHUB_OUTPUT.
#
# The routing is FAIL CLOSED: a path that matches no rule below requires
# *every* job. This mirrors the change-scoped local verifier, which widens to
# the whole module whenever it cannot derive a change's scope — uncertainty
# resolves toward more verification, never less. An earlier version of this
# filter had no default case, so an unrecognized path selected no jobs at all
# and the gate reported green having run nothing; the paths it silently
# ignored included every sprout Dockerfile and the whole Stoma.
#
# Documentation is the one allowlisted exception, because it carries no
# executable surface. It is an explicit allowlist rather than a fallthrough
# precisely so that forgetting to classify something is safe.
#
# Usage: scripts/ci-path-filter.sh < changed-paths
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

sprout_python=false
stem_go=false
sprout_typescript=false
greenhouse_qualification=false

while IFS= read -r path; do
    [ -n "$path" ] || continue

    # Note: in a bash `case`, `*` spans `/` — `cmd/*` covers cmd/**.
    case "$path" in
        # Known inert: no executable surface.
        docs/*|*.md|LICENSE)
            if [ -f "${script_dir}/../ui/documentation-manifest.txt" ] &&
                awk -F'|' -v source_path="$path" '$1 == "document" && $4 == source_path { found = 1 } END { exit !found }' \
                    "${script_dir}/../ui/documentation-manifest.txt"; then
                greenhouse_qualification=true
            fi
            ;;

        # The gate's own definition: re-run everything it can gate on.
        .github/workflows/ci.yml|scripts/ci-path-filter.sh|scripts/ci-path-filter-test.sh|scripts/ci-routing.sh|scripts/ci-routing-test.sh|Makefile)
            sprout_python=true
            stem_go=true
            sprout_typescript=true
            greenhouse_qualification=true
            ;;

        # The Python sprout, including its image and packaging: the audit job
        # installs this lock file and scans it.
        sprouts/python/*)
            sprout_python=true
            ;;

        # The TypeScript/Node sprouts.
        sprouts/typescript/*|sprouts/node/*)
            sprout_typescript=true
            ;;

        # The Go kernel. `cmd/*` (not `cmd/stem/*`) so cmd/stoma — the
        # microVM Stoma — is covered rather than silently unbuilt.
        cmd/*|roots/*|go.mod|go.sum)
            stem_go=true
            greenhouse_qualification=true
            ;;

        # Fail closed: an unclassified path has an unknown blast radius.
        *)
            sprout_python=true
            stem_go=true
            sprout_typescript=true
            greenhouse_qualification=true
            ;;
    esac
done

echo "sprout-python=$sprout_python"
echo "stem-go=$stem_go"
echo "sprout-typescript=$sprout_typescript"
echo "greenhouse-qualification=$greenhouse_qualification"
