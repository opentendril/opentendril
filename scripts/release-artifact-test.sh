#!/usr/bin/env bash
# Part of OpenTendril
# SPDX-License-Identifier: Apache-2.0
# Purpose: Isolated fixture tests for scripts/check-release-artifacts.sh
#   covering exact release assets, checksums, Create Release files: list,
#   platform archives, Greenhouse image metadata/licences, and
#   corresponding-source archive verification.
#
# Usage:
#   bash scripts/release-artifact-test.sh
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "${script_dir}/.." && pwd)"
tmp_root="$(mktemp -d "${TMPDIR:-/tmp}/release-artifact-test.XXXXXX")"
fixture_repo="${tmp_root}/repo"
verifier="${fixture_repo}/scripts/check-release-artifacts.sh"
dist="${tmp_root}/dist"
version="$(cat "${repo_root}/VERSION")"
source_sha="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
passes=0
failures=0
trap 'rm -rf "${tmp_root}"' EXIT

write_release_workflow() {
  local mode="${1:-valid}"
  python3 - "${fixture_repo}/.github/workflows/release.yml" "${mode}" <<'PY'
import pathlib, sys

out_path = pathlib.Path(sys.argv[1])
mode = sys.argv[2]

assets = [
    "dist/opentendril-linux-amd64.tar.gz",
    "dist/opentendril-linux-arm64.tar.gz",
    "dist/opentendril-darwin-amd64.tar.gz",
    "dist/opentendril-darwin-arm64.tar.gz",
    "dist/opentendril-greenhouse-linux-amd64.tar.gz",
    "dist/opentendril-greenhouse-linux-amd64-source.tar.gz",
    "dist/install.sh",
    "dist/tendril-upgrade.sh",
    "dist/LICENSE",
    "dist/NOTICE",
    "dist/THIRD-PARTY-NOTICES.txt",
    "dist/checksums.txt",
]

if mode == "missing-asset":
    assets.remove("dist/NOTICE")
elif mode == "duplicate-asset":
    assets.append("dist/checksums.txt")
elif mode == "duplicate-replaces-missing":
    assets[assets.index("dist/NOTICE")] = "dist/LICENSE"
elif mode == "unexpected-extra":
    assets.append("dist/unexpected.txt")
elif mode == "unexpected-replaces-missing":
    assets[assets.index("dist/NOTICE")] = "dist/unexpected.txt"
elif mode == "glob-entry":
    assets[assets.index("dist/NOTICE")] = "dist/*"
elif mode == "non-dist-entry":
    assets[assets.index("dist/NOTICE")] = "NOTICE"

files_lines = "\n".join(f"            {a}" for a in assets)
files_block = f"          files: |\n{files_lines}\n"
if mode == "missing-files-block":
    files_block = ""
elif mode == "duplicate-files-key":
    files_block = files_block + f"          files: |\n{files_lines}\n"

# Always include a dist/ argument outside Create Release to reproduce the
# defect where whole-file grep counted build-greenhouse-source-archive.sh's
# output path as a thirteenth publication asset.
create_release_step = (
    "      - name: Create Release\n"
    "        uses: softprops/action-gh-release@v2\n"
    "        with:\n"
    "          fail_on_unmatched_files: true\n"
    f"{files_block}"
    "          body: |\n"
    "            files:\n"
    "            dist/not-a-real-asset\n"
)
if mode == "missing-step":
    create_release_step = ""
elif mode == "duplicate-step":
    create_release_step = create_release_step + create_release_step

workflow = (
    "name: Publish Release\n"
    "jobs:\n"
    "  publish:\n"
    "    steps:\n"
    "      - name: Build platform archives\n"
    "        run: |\n"
    "          bash scripts/build-greenhouse-source-archive.sh \\\n"
    "            dist/opentendril-greenhouse-linux-amd64-source.tar.gz \\\n"
    "            \"${reuse_source_archive}\"\n"
    f"{create_release_step}"
)
out_path.write_text(workflow, encoding="utf-8")
PY
}

setup_fixture_repo() {
  mkdir -p "${fixture_repo}/scripts" "${fixture_repo}/ui" "${fixture_repo}/.github/workflows"
  cp "${script_dir}/check-release-artifacts.sh" "${verifier}"
  chmod +x "${verifier}"
  write_release_workflow valid
  printf 'FROM nginxinc/nginx-unprivileged:1.27-alpine@sha256:%064d\n' 1 > "${fixture_repo}/ui/Dockerfile"
  printf 'fixture license\n' > "${fixture_repo}/LICENSE"
  printf 'fixture notice\n' > "${fixture_repo}/NOTICE"
  printf 'fixture ui notices\n' > "${fixture_repo}/ui/THIRD-PARTY-NOTICES.txt"
  printf 'fixture upstream licenses\n' > "${fixture_repo}/ui/UPSTREAM-OS-LICENSES.txt"
  printf 'fixture corresponding source\n' > "${fixture_repo}/ui/CORRESPONDING-SOURCE.txt"
  python3 - "${fixture_repo}" <<'PY'
import hashlib, json, pathlib, re

repo = pathlib.Path(__import__("sys").argv[1])
df = (repo / "ui" / "Dockerfile").read_text(encoding="utf-8")
runtime_image = re.search(r"^FROM\s+(nginxinc/nginx-unprivileged:\S+@sha256:[0-9a-f]{64})\s*$", df, re.M).group(1)

def s512(b):
    return hashlib.sha512(b).hexdigest()

manifest = {
    "schemaVersion": 1,
    "runtimeBaseImage": runtime_image,
    "nginx": {
        "commit": "0" * 40,
        "pkgOssVersion": "1.27.5-1",
        "files": [
            {"path": "nginx/docker-nginx-unprivileged-LICENSE", "urls": ["https://example.invalid/LICENSE"], "sha512": s512(b"fixture nginx license\n")},
            {"path": "nginx/alpine-Dockerfile", "urls": ["https://example.invalid/alpine-Dockerfile"], "sha512": s512(b"FROM alpine\n")},
            {"path": "nginx/alpine-slim-Dockerfile", "urls": ["https://example.invalid/alpine-slim-Dockerfile"], "sha512": s512(b"FROM alpine\n")},
            {"path": "nginx/pkg-oss-1.27.5-1.tar.gz", "urls": ["https://example.invalid/pkg-oss.tar.gz"], "sha512": s512(b"fixture pkg-oss\n")},
        ],
    },
    "baseImageLicenses": [
        {"path": "licenses/nginx/COPYRIGHT", "sha512": s512(b"fixture nginx copyright\n")},
    ],
    "aports": [
        {
            "origin": "busybox",
            "version": "1.37.0-r12",
            "aportsPath": "main/busybox",
            "commit": "1" * 40,
            "files": [
                {"path": "aports/busybox/APKBUILD", "urls": ["https://example.invalid/APKBUILD"], "sha512": s512(b"pkgname=busybox\n")},
                {"path": "aports/busybox/busybox-1.37.0.tar.bz2", "urls": ["https://example.invalid/busybox.tar.bz2"], "sha512": s512(b"fixture busybox tarball\n")},
                {"path": "aports/busybox/0001-fix.patch", "urls": ["https://example.invalid/0001-fix.patch"], "sha512": s512(b"fixture patch\n")},
            ],
        },
    ],
    "bundledNotices": [
        "LICENSE",
        "NOTICE",
        "THIRD-PARTY-NOTICES-UI.txt",
        "UPSTREAM-OS-LICENSES.txt",
        "CORRESPONDING-SOURCE.txt",
        "alpine-packages.txt",
        "SOURCE-MANIFEST.txt",
    ],
}
(repo / "ui" / "greenhouse-source-manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
PY
}
setup_fixture_repo

pass() {
  echo "ok: $1"
  passes=$((passes + 1))
}

fail() {
  echo "FAIL: $1"
  failures=$((failures + 1))
}

write_greenhouse_archive() {
  local mode="${1:-valid}"
  python3 - "${dist}/opentendril-greenhouse-linux-amd64.tar.gz" "${version}" "${source_sha}" "${mode}" <<'PY'
import gzip
import io
import json
import sys
import tarfile

path, version, revision, mode = sys.argv[1:]
tag = "opentendril-greenhouse:" + version
labels = {
    "org.opencontainers.image.version": version,
    "org.opencontainers.image.revision": revision,
}
if mode == "wrong-version":
    labels["org.opencontainers.image.version"] = "9.9.9"
if mode == "wrong-revision":
    labels["org.opencontainers.image.revision"] = "b" * 40

config = {
    "architecture": "amd64",
    "os": "linux",
    "config": {"Labels": labels},
    "rootfs": {"type": "layers", "diff_ids": ["sha256:" + "c" * 64]},
}
config_bytes = json.dumps(config, separators=(",", ":")).encode()
layer_buf = io.BytesIO()
with tarfile.open(fileobj=layer_buf, mode="w:") as layer_tar:
    if mode != "missing-license":
        for lname in (
            "usr/share/licenses/opentendril/LICENSE",
            "usr/share/licenses/opentendril/NOTICE",
            "usr/share/licenses/opentendril/THIRD-PARTY-NOTICES-UI.txt",
            "usr/share/licenses/opentendril/UPSTREAM-OS-LICENSES.txt",
            "usr/share/licenses/opentendril/CORRESPONDING-SOURCE.txt",
            "usr/share/licenses/opentendril/alpine-packages.txt",
        ):
            data = f"fixture {lname}\n".encode()
            linfo = tarfile.TarInfo(lname)
            linfo.size = len(data)
            layer_tar.addfile(linfo, io.BytesIO(data))
layer_bytes = layer_buf.getvalue()
manifest = {
    "Config": "image-config.json",
    "RepoTags": [tag],
    "Layers": ["layer/layer.tar"],
}
manifest_bytes = json.dumps([manifest] * (2 if mode == "multiple-images" else 1)).encode()

if mode == "malformed":
    with open(path, "wb") as output:
        output.write(b"not a gzip Docker image archive\n")
    raise SystemExit(0)

with open(path, "wb") as output:
    with gzip.GzipFile(filename="", mode="wb", fileobj=output, mtime=0) as compressed:
        with tarfile.open(fileobj=compressed, mode="w:") as archive:
            for name, content in (
                ("manifest.json", manifest_bytes),
                ("image-config.json", config_bytes),
                ("layer/", b""),
                ("layer/layer.tar", layer_bytes),
            ):
                info = tarfile.TarInfo(name)
                info.size = len(content)
                if name.endswith("/"):
                    info.type = tarfile.DIRTYPE
                archive.addfile(info, io.BytesIO(content))
PY
}

write_source_archive() {
  local mode="${1:-valid}"
  python3 - "${fixture_repo}" "${dist}/opentendril-greenhouse-linux-amd64-source.tar.gz" "${mode}" <<'PY'
import hashlib, io, json, pathlib, re, sys, tarfile, gzip

repo = pathlib.Path(sys.argv[1])
out_path = pathlib.Path(sys.argv[2])
mode = sys.argv[3]

df = (repo / "ui" / "Dockerfile").read_text(encoding="utf-8")
runtime_image = re.search(r"^FROM\s+(nginxinc/nginx-unprivileged:\S+@sha256:[0-9a-f]{64})\s*$", df, re.M).group(1)
kh = hashlib.sha256()
kh.update(("runtimeBaseImage=" + runtime_image + "\n").encode("utf-8"))
for rel in (
    "LICENSE",
    "NOTICE",
    "ui/THIRD-PARTY-NOTICES.txt",
    "ui/UPSTREAM-OS-LICENSES.txt",
    "ui/CORRESPONDING-SOURCE.txt",
    "ui/greenhouse-source-manifest.json",
):
    data = (repo / rel).read_bytes()
    kh.update(f"{rel}={hashlib.sha256(data).hexdigest()}\n".encode("utf-8"))
source_key = "0" * 64 if mode == "wrong-key" else kh.hexdigest()

files = {
    "SOURCE-MANIFEST.txt": f"sourceKey={source_key}\nruntimeBaseImage={runtime_image}\n".encode("utf-8"),
    "LICENSE": b"fixture license\n",
    "NOTICE": b"fixture notice\n",
    "THIRD-PARTY-NOTICES-UI.txt": b"fixture ui notices\n",
    "UPSTREAM-OS-LICENSES.txt": b"fixture upstream licenses\n",
    "CORRESPONDING-SOURCE.txt": b"fixture corresponding source\n",
    "alpine-packages.txt": b"package\tversion\torigin\tlicense\turl\tmaintainer\n",
    "nginx/docker-nginx-unprivileged-LICENSE": b"fixture nginx license\n",
    "nginx/alpine-Dockerfile": b"FROM alpine\n",
    "nginx/alpine-slim-Dockerfile": b"FROM alpine\n",
    "nginx/pkg-oss-1.27.5-1.tar.gz": b"fixture pkg-oss\n",
    "licenses/nginx/COPYRIGHT": b"fixture nginx copyright\n",
    "aports/busybox/APKBUILD": b"pkgname=busybox\n",
    "aports/busybox/busybox-1.37.0.tar.bz2": b"fixture busybox tarball\n",
    "aports/busybox/0001-fix.patch": b"fixture patch\n",
}
if mode == "missing-apkbuild":
    files.pop("aports/busybox/APKBUILD")
elif mode == "missing-tarball":
    files.pop("aports/busybox/busybox-1.37.0.tar.bz2")
elif mode == "missing-patch":
    files.pop("aports/busybox/0001-fix.patch")
elif mode == "tampered-tarball":
    files["aports/busybox/busybox-1.37.0.tar.bz2"] = b"tampered busybox tarball\n"
elif mode == "extra-file":
    files["aports/busybox/unexpected.txt"] = b"unexpected\n"

# Regenerate SHA512SUMS from the archive contents so negative tests prove the
# verifier checks completeness and digests against the committed trusted manifest,
# not merely against the archive's self-reported checksums.
sums = [f"{hashlib.sha512(data).hexdigest()}  {name}" for name, data in sorted(files.items())]
files["SHA512SUMS"] = ("\n".join(sums) + "\n").encode("utf-8")

with open(out_path, "wb") as output:
    with gzip.GzipFile(filename="", mode="wb", fileobj=output, mtime=0) as compressed:
        with tarfile.open(fileobj=compressed, mode="w:") as archive:
            for name, content in sorted(files.items()):
                info = tarfile.TarInfo(name)
                info.size = len(content)
                archive.addfile(info, io.BytesIO(content))
PY
}

write_checksums() {
  (
    cd "${dist}"
    sha256sum \
      install.sh \
      tendril-upgrade.sh \
      LICENSE \
      NOTICE \
      THIRD-PARTY-NOTICES.txt \
      opentendril-linux-amd64.tar.gz \
      opentendril-linux-arm64.tar.gz \
      opentendril-darwin-amd64.tar.gz \
      opentendril-darwin-arm64.tar.gz \
      opentendril-greenhouse-linux-amd64.tar.gz \
      opentendril-greenhouse-linux-amd64-source.tar.gz \
      > checksums.txt
  )
}

reset_fixture() {
  rm -rf "${dist}"
  mkdir -p "${dist}"
  printf 'fixture installer\n' > "${dist}/install.sh"
  printf '#!/bin/sh\nexit 0\n' > "${dist}/tendril-upgrade.sh"
  printf 'fixture license\n' > "${dist}/LICENSE"
  printf 'fixture notice\n' > "${dist}/NOTICE"
  printf 'fixture third-party notices\n' > "${dist}/THIRD-PARTY-NOTICES.txt"
  local staging="${tmp_root}/platform-staging"
  rm -rf "${staging}"
  mkdir -p "${staging}"
  printf 'fixture license\n' > "${staging}/LICENSE"
  printf 'fixture notice\n' > "${staging}/NOTICE"
  printf 'fixture third-party notices\n' > "${staging}/THIRD-PARTY-NOTICES.txt"
  printf 'fixture tendril\n' > "${staging}/tendril"
  printf 'fixture tendril-mcp\n' > "${staging}/tendril-mcp"
  for archive in \
    opentendril-linux-amd64.tar.gz \
    opentendril-linux-arm64.tar.gz \
    opentendril-darwin-amd64.tar.gz \
    opentendril-darwin-arm64.tar.gz
  do
    tar -C "${staging}" -czf "${dist}/${archive}" LICENSE NOTICE THIRD-PARTY-NOTICES.txt tendril tendril-mcp
  done
  write_greenhouse_archive
  write_source_archive
  write_checksums
}

expect_failure() {
  local label="$1"
  if bash "${verifier}" "${dist}" "${version}" "${source_sha}" >/dev/null 2>&1; then
    fail "${label}"
  else
    pass "${label}"
  fi
}

reset_fixture
if bash "${verifier}" "${dist}" "${version}" "${source_sha}" >/dev/null; then
  pass "valid release asset set, checksum, and image metadata are accepted"
else
  fail "valid release asset set, checksum, and image metadata are accepted"
fi

rm "${dist}/opentendril-greenhouse-linux-amd64.tar.gz"
expect_failure "missing Greenhouse artifact is rejected"

reset_fixture
printf 'corruption' >> "${dist}/opentendril-greenhouse-linux-amd64.tar.gz"
expect_failure "checksum-invalid Greenhouse artifact is rejected"

reset_fixture
printf 'unlisted drift\n' > "${dist}/unexpected.txt"
expect_failure "unexpected release asset is rejected"

reset_fixture
tail -n 1 "${dist}/checksums.txt" >> "${dist}/checksums.txt"
expect_failure "duplicate checksum entry is rejected"

for mode in malformed wrong-version wrong-revision multiple-images missing-license; do
  reset_fixture
  write_greenhouse_archive "${mode}"
  write_checksums
  expect_failure "${mode} Greenhouse archive is rejected"
done

reset_fixture
tar -C "${tmp_root}/platform-staging" -czf "${dist}/opentendril-linux-amd64.tar.gz" tendril tendril-mcp
write_checksums
expect_failure "platform archive missing licence notices is rejected"

reset_fixture
rm "${dist}/opentendril-greenhouse-linux-amd64-source.tar.gz"
expect_failure "missing Greenhouse corresponding-source archive is rejected"

for smode in wrong-key missing-apkbuild missing-tarball missing-patch tampered-tarball extra-file; do
  reset_fixture
  write_source_archive "${smode}"
  write_checksums
  expect_failure "${smode} Greenhouse corresponding-source archive is rejected (even with regenerated SHA512SUMS)"
done

reset_fixture
write_release_workflow valid
if bash "${verifier}" "${dist}" "${version}" "${source_sha}" >/dev/null; then
  pass "Create Release files: check ignores dist/ build args outside Create Release and body: prose"
else
  fail "Create Release files: check ignores dist/ build args outside Create Release and body: prose"
fi

for wmode in \
  missing-asset \
  duplicate-asset \
  duplicate-replaces-missing \
  unexpected-extra \
  unexpected-replaces-missing \
  glob-entry \
  non-dist-entry \
  missing-files-block \
  duplicate-files-key \
  missing-step \
  duplicate-step
do
  reset_fixture
  write_release_workflow "${wmode}"
  expect_failure "Create Release files: ${wmode} workflow is rejected"
done
write_release_workflow valid

echo
if [ "${failures}" -gt 0 ]; then
  echo "${failures} release artifact test(s) failed, ${passes} passed."
  exit 1
fi
echo "All ${passes} release artifact tests passed."
