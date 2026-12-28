#!/usr/bin/env bash
# Copyright (c) 2026 Drew Wolrige
# SPDX-License-Identifier: Apache-2.0
# Purpose: Isolated fixture tests for scripts/check-release-artifacts.sh
#   covering exact release assets, checksums, platform archives, Greenhouse
#   image metadata/licences, and corresponding-source archive verification.
#
# Usage:
#   bash scripts/release-artifact-test.sh
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "${script_dir}/.." && pwd)"
verifier="${script_dir}/check-release-artifacts.sh"
tmp_root="$(mktemp -d "${TMPDIR:-/tmp}/release-artifact-test.XXXXXX")"
dist="${tmp_root}/dist"
version="$(cat "${repo_root}/VERSION")"
source_sha="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
passes=0
failures=0
trap 'rm -rf "${tmp_root}"' EXIT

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
  python3 - "${repo_root}" "${dist}/opentendril-greenhouse-linux-amd64-source.tar.gz" "${mode}" <<'PY'
import hashlib, io, pathlib, re, sys, tarfile, gzip

repo = pathlib.Path(sys.argv[1])
out_path = pathlib.Path(sys.argv[2])
mode = sys.argv[3]

df = (repo / "ui" / "Dockerfile").read_text(encoding="utf-8")
runtime_image = re.search(r"^FROM\s+(nginxinc/nginx-unprivileged:\S+@sha256:[0-9a-f]{64})\s*$", df, re.M).group(1)
kh = hashlib.sha256()
kh.update(("runtimeBaseImage=" + runtime_image + "\n").encode("utf-8"))
for rel in ("LICENSE", "NOTICE", "ui/THIRD-PARTY-NOTICES.txt", "ui/UPSTREAM-OS-LICENSES.txt", "ui/CORRESPONDING-SOURCE.txt"):
    data = (repo / rel).read_bytes()
    kh.update(f"{rel}={hashlib.sha256(data).hexdigest()}\n".encode("utf-8"))
source_key = "0" * 64 if mode == "wrong-key" else kh.hexdigest()

manifest_txt = (repo / "ui" / "CORRESPONDING-SOURCE.txt").read_text(encoding="utf-8")
origins = re.findall(r"^\s+([a-z0-9-]+)\s+\S+\s+main/[a-z0-9-]+\s+[0-9a-f]{40}\s*$", manifest_txt, re.M)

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
}
for o in origins:
    files[f"aports/{o}/APKBUILD"] = f"pkgname={o}\n".encode("utf-8")
if mode == "missing-apkbuild":
    files.pop(f"aports/{origins[0]}/APKBUILD")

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

for smode in wrong-key missing-apkbuild; do
  reset_fixture
  write_source_archive "${smode}"
  write_checksums
  expect_failure "${smode} Greenhouse corresponding-source archive is rejected"
done

echo
if [ "${failures}" -gt 0 ]; then
  echo "${failures} release artifact test(s) failed, ${passes} passed."
  exit 1
fi
echo "All ${passes} release artifact tests passed."
