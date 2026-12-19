#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "${script_dir}/.." && pwd)"

if [ "$#" -ne 3 ]; then
  echo "Usage: $0 <candidate-dist> <version> <source-sha>" >&2
  exit 2
fi

dist_dir=$(cd "$1" && pwd)
candidate_version=$2
source_sha=$3
current_sha=$(git -C "$repo_root" rev-parse HEAD)
if [ "$current_sha" != "$source_sha" ]; then
  echo "candidate source SHA ${source_sha} does not match checkout ${current_sha}" >&2
  exit 1
fi
if [ -n "$(git -C "$repo_root" status --porcelain)" ]; then
  echo "candidate qualification requires the exact clean committed checkout" >&2
  exit 1
fi

committed_version=$(git -C "$repo_root" show "${source_sha}:VERSION")
working_version=$(cat "${repo_root}/VERSION")
if [ "$committed_version" != "$working_version" ]; then
  echo "VERSION has uncommitted drift; candidate qualification requires the committed release baseline" >&2
  exit 1
fi
if [ ! -f "${dist_dir}/install.sh" ] || ! cmp -s "${repo_root}/install.sh" "${dist_dir}/install.sh"; then
  echo "candidate install.sh is not byte-identical to the verified source installer" >&2
  exit 1
fi
if [ ! -f "${dist_dir}/tendril-upgrade.sh" ] || ! cmp -s "${repo_root}/scripts/tendril-upgrade.sh" "${dist_dir}/tendril-upgrade.sh"; then
  echo "candidate tendril-upgrade.sh is not byte-identical to its tracked source" >&2
  exit 1
fi

echo "Verifying exact candidate assets and all production checksums..."
bash "${script_dir}/check-release-artifacts.sh" "$dist_dir" "$candidate_version" "$source_sha"

if [ "$(uname -s)" = Linux ] && [ "$(uname -m)" = x86_64 ]; then
  verify_dir=$(mktemp -d "${TMPDIR:-/tmp}/opentendril-candidate-version.XXXXXX")
  trap 'rm -rf "$verify_dir"' EXIT
  tar -xzf "${dist_dir}/opentendril-linux-amd64.tar.gz" -C "$verify_dir" tendril tendril-mcp
  test "$(env -i PATH=/usr/bin:/bin HOME="$verify_dir" "$verify_dir/tendril" --version)" = "tendril ${candidate_version}"
  test "$(env -i PATH=/usr/bin:/bin HOME="$verify_dir" "$verify_dir/tendril-mcp" --version)" = "tendril-mcp ${candidate_version}"
  echo "PASS Linux amd64 candidate Stem and MCP executable identities"
else
  echo "SKIP executable identity run: this host is not Linux amd64"
fi

echo "Running isolated production installer and upgrade regression harness..."
(cd "$repo_root" && bash "${script_dir}/install-test.sh")

echo "PASS candidate qualification completed without publishing or mutating VERSION (${working_version})"
