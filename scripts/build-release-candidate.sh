#!/usr/bin/env bash
# Part of OpenTendril
# SPDX-License-Identifier: Apache-2.0
# Purpose: Build and verify release-shaped candidate assets locally (four
#   cross-platform binary archives with licence notices, Greenhouse image and
#   reusable corresponding-source archive, standalone scripts, top-level
#   licence files, and checksums.txt).
#
# Constraints:
#   Requires a clean committed checkout matching <source-sha> and VERSION.
#   Go cross-builds run offline (GOPROXY=off, -mod=readonly, CGO_ENABLED=0)
#   inside OPENTENDRIL_GO_BUILDER_IMAGE (default golang:1.26.12). Does not
#   tag, push, or publish.
#
# Usage:
#   scripts/build-release-candidate.sh <version> <source-sha> <empty-dist-dir>
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "${script_dir}/.." && pwd)"

if [ "$#" -ne 3 ]; then
  echo "Usage: $0 <version> <source-sha> <empty-dist-directory>" >&2
  exit 2
fi

candidate_version=$1
source_sha=$2
dist_dir=$3
builder_image=${OPENTENDRIL_GO_BUILDER_IMAGE:-golang:1.26.12}
current_sha=$(git -C "$repo_root" rev-parse HEAD)
if [ "$current_sha" != "$source_sha" ]; then
  echo "candidate source SHA ${source_sha} does not match checkout ${current_sha}" >&2
  exit 1
fi
if [ -n "$(git -C "$repo_root" status --porcelain)" ]; then
  echo "candidate builder requires a clean committed checkout" >&2
  exit 1
fi
if [ "$(git -C "$repo_root" show "${source_sha}:VERSION")" != "$(cat "${repo_root}/VERSION")" ]; then
  echo "VERSION differs from the candidate source commit" >&2
  exit 1
fi
if ! [[ "$candidate_version" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  echo "candidate version must be a stable numeric release version" >&2
  exit 1
fi
if ! [[ "$source_sha" =~ ^[0-9a-f]{40}$|^[0-9a-f]{64}$ ]]; then
  echo "source SHA must be a full lowercase Git object ID" >&2
  exit 1
fi
if [ -n "$(find "$dist_dir" -mindepth 1 -maxdepth 1 -print -quit 2>/dev/null || true)" ]; then
  echo "candidate dist directory must be empty: ${dist_dir}" >&2
  exit 1
fi
mkdir -p "$dist_dir"
dist_dir=$(cd "$dist_dir" && pwd)
if [ -z "$(docker image inspect --format '{{.Id}}' "$builder_image" 2>/dev/null || true)" ]; then
  docker pull "$builder_image"
fi
if docker image inspect "opentendril-greenhouse:${candidate_version}" >/dev/null 2>&1; then
  echo "local Greenhouse tag opentendril-greenhouse:${candidate_version} already exists; refusing to replace it" >&2
  exit 1
fi

module_cache=$(go env GOMODCACHE)
test -d "$module_cache"

docker run --rm \
  --network=none \
  --read-only \
  --tmpfs /tmp:rw,exec,nosuid,nodev,size=4g \
  --mount "type=bind,src=${repo_root},dst=/src,readonly" \
  --mount "type=bind,src=${dist_dir},dst=/out" \
  --mount "type=bind,src=${module_cache},dst=/go/pkg/mod" \
  --workdir /src \
  --env GOPROXY=off \
  --env GOFLAGS=-mod=readonly \
  --env GOMODCACHE=/go/pkg/mod \
  --env GOCACHE=/tmp/go-cache \
  --env GOTMPDIR=/tmp/go-tmp \
  --env GOTOOLCHAIN=local \
  --env CANDIDATE_VERSION="$candidate_version" \
  --entrypoint /bin/sh \
  "$builder_image" -ec '
    mkdir -p /tmp/go-tmp
    stem_tags="grammar_subset grammar_subset_python grammar_subset_javascript grammar_subset_typescript grammar_subset_tsx"
    for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
      os=${target%/*}
      arch=${target#*/}
      staging="/tmp/staging-${os}-${arch}"
      mkdir -p "$staging"
      GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build \
        -tags "$stem_tags" \
        -ldflags="-s -w -X github.com/opentendril/opentendril/internal/buildinfo.Version=${CANDIDATE_VERSION}" \
        -o "${staging}/tendril" ./cmd/stem
      GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build \
        -ldflags="-s -w -X github.com/opentendril/opentendril/internal/buildinfo.Version=${CANDIDATE_VERSION}" \
        -o "${staging}/tendril-mcp" ./cmd/tendril-mcp
      cp LICENSE NOTICE THIRD-PARTY-NOTICES.txt "$staging/"
      tar -C "$staging" -czf "/out/opentendril-${os}-${arch}.tar.gz" LICENSE NOTICE THIRD-PARTY-NOTICES.txt tendril tendril-mcp
    done
  '

cp "${repo_root}/install.sh" "${dist_dir}/install.sh"
cp "${repo_root}/scripts/tendril-upgrade.sh" "${dist_dir}/tendril-upgrade.sh"
cp "${repo_root}/LICENSE" "${dist_dir}/LICENSE"
cp "${repo_root}/NOTICE" "${dist_dir}/NOTICE"
cp "${repo_root}/THIRD-PARTY-NOTICES.txt" "${dist_dir}/THIRD-PARTY-NOTICES.txt"

image="opentendril-greenhouse:${candidate_version}"
greenhouse_archive="${dist_dir}/opentendril-greenhouse-linux-amd64.tar.gz"
buildx_config=$(mktemp -d "${TMPDIR:-/tmp}/opentendril-buildx.XXXXXX")
chmod 0700 "$buildx_config"
trap 'rm -rf "$buildx_config"' EXIT
BUILDX_CONFIG="$buildx_config" docker buildx build \
  --platform linux/amd64 \
  --load \
  --tag "$image" \
  --build-arg "OT_VERSION=${candidate_version}" \
  --build-arg "OT_BUILD_KIND=release" \
  --build-arg "OT_REVISION=${source_sha}" \
  --build-context "root=${repo_root}" \
  --file "${repo_root}/ui/Dockerfile" \
  "${repo_root}/ui"
expected_metadata="linux/amd64|${candidate_version}|${source_sha}|release"
image_metadata=$(docker image inspect --format '{{.Os}}/{{.Architecture}}|{{index .Config.Labels "org.opencontainers.image.version"}}|{{index .Config.Labels "org.opencontainers.image.revision"}}|{{index .Config.Labels "org.opentendril.greenhouse.build-kind"}}' "$image")
if [ "$image_metadata" != "$expected_metadata" ]; then
  echo "built Greenhouse image metadata is incoherent: ${image_metadata}" >&2
  exit 1
fi
docker save "$image" | gzip -n >"$greenhouse_archive"
docker load --input "$greenhouse_archive" >/dev/null
loaded_metadata=$(docker image inspect --format '{{.Os}}/{{.Architecture}}|{{index .Config.Labels "org.opencontainers.image.version"}}|{{index .Config.Labels "org.opencontainers.image.revision"}}|{{index .Config.Labels "org.opentendril.greenhouse.build-kind"}}' "$image")
if [ "$loaded_metadata" != "$expected_metadata" ]; then
  echo "saved Greenhouse archive metadata is incoherent: ${loaded_metadata}" >&2
  exit 1
fi

bash "${script_dir}/build-greenhouse-source-archive.sh" \
  "${dist_dir}/opentendril-greenhouse-linux-amd64-source.tar.gz"

(
  cd "$dist_dir"
  sha256sum \
    opentendril-linux-amd64.tar.gz \
    opentendril-linux-arm64.tar.gz \
    opentendril-darwin-amd64.tar.gz \
    opentendril-darwin-arm64.tar.gz \
    opentendril-greenhouse-linux-amd64.tar.gz \
    opentendril-greenhouse-linux-amd64-source.tar.gz \
    install.sh \
    tendril-upgrade.sh \
    LICENSE \
    NOTICE \
    THIRD-PARTY-NOTICES.txt \
    > checksums.txt
)

bash "${script_dir}/check-release-artifacts.sh" "$dist_dir" "$candidate_version" "$source_sha"
printf 'PASS release-shaped candidate artifacts: version=%s source=%s dist=%s\n' "$candidate_version" "$source_sha" "$dist_dir"
