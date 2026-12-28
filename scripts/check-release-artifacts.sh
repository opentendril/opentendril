#!/usr/bin/env bash
# Copyright (c) 2026 Drew Wolrige
# SPDX-License-Identifier: Apache-2.0
# Purpose: Fail-closed verifier for staged OpenTendril release artefacts
#   (exact 12-asset set, SHA-256 checksums, 5-member platform archives,
#   Greenhouse image integrity/metadata/licences, and corresponding-source
#   archive completeness, sourceKey, and SHA-512 sums).
#
# Usage:
#   scripts/check-release-artifacts.sh <dist-directory> <version> <source-sha>
set -euo pipefail

if [ "$#" -ne 3 ]; then
  echo "Usage: $0 <dist-directory> <version> <source-sha>" >&2
  exit 2
fi

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
python3 - "$1" "$2" "$3" "$repo_root" <<'PY'
import gzip
import hashlib
import json
import pathlib
import re
import sys
import tarfile


def fail(message):
    raise SystemExit("release artifact verification failed: " + message)


dist = pathlib.Path(sys.argv[1])
version = sys.argv[2]
source_sha = sys.argv[3]
if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?", version):
    fail("invalid canonical version")
if not re.fullmatch(r"[0-9a-f]{40}|[0-9a-f]{64}", source_sha):
    fail("source revision must be a full Git object ID")
if not dist.is_dir():
    fail("release staging directory is missing")

platform_archives = [
    "opentendril-linux-amd64.tar.gz",
    "opentendril-linux-arm64.tar.gz",
    "opentendril-darwin-amd64.tar.gz",
    "opentendril-darwin-arm64.tar.gz",
]
greenhouse_name = "opentendril-greenhouse-linux-amd64.tar.gz"
greenhouse_source_name = "opentendril-greenhouse-linux-amd64-source.tar.gz"
notice_names = ["LICENSE", "NOTICE", "THIRD-PARTY-NOTICES.txt"]
checksum_names = ["install.sh", "tendril-upgrade.sh", *notice_names, *platform_archives, greenhouse_name, greenhouse_source_name]
asset_names = ["checksums.txt", *checksum_names]

entries = list(dist.iterdir())
if any(entry.is_symlink() or not entry.is_file() for entry in entries):
    fail("release staging may contain only regular files")
actual_assets = sorted(entry.name for entry in entries)
if actual_assets != sorted(asset_names):
    fail("release asset set differs from the exact expected set: " + ", ".join(actual_assets))
print("PASS exact release staging asset set")

checksum_path = dist / "checksums.txt"
checksum_lines = checksum_path.read_text(encoding="ascii").splitlines()
if len(checksum_lines) != len(checksum_names):
    fail("checksums.txt must contain exactly one entry for each of eleven payload assets")

checksums = {}
for line in checksum_lines:
    match = re.fullmatch(r"([0-9a-f]{64})  ([A-Za-z0-9._-]+)", line)
    if not match:
        fail("checksums.txt contains a malformed SHA-256 line")
    digest, name = match.groups()
    if name not in checksum_names or name in checksums:
        fail("checksums.txt contains an unexpected or duplicate asset entry")
    checksums[name] = digest
if set(checksums) != set(checksum_names):
    fail("checksums.txt does not name exactly the eleven payload assets")

for name in checksum_names:
    hasher = hashlib.sha256()
    with (dist / name).open("rb") as payload:
        for chunk in iter(lambda: payload.read(1024 * 1024), b""):
            hasher.update(chunk)
    digest = hasher.hexdigest()
    if digest != checksums[name]:
        fail("SHA-256 verification failed for " + name)
print("PASS all eleven payload checksums, including scripts, licence notices, platform archives, Greenhouse archive, and corresponding-source archive")

expected_platform_members = sorted(["LICENSE", "NOTICE", "THIRD-PARTY-NOTICES.txt", "tendril", "tendril-mcp"])
for archive_name in platform_archives:
    archive_file = dist / archive_name
    try:
        with tarfile.open(archive_file, mode="r:gz") as pkg:
            members = [m for m in pkg.getmembers() if not m.isdir()]
            names = sorted(m.name.lstrip("./") for m in members)
            if names != expected_platform_members:
                fail(f"{archive_name} contents differ from expected binaries and notices: {names}")
    except (OSError, EOFError, tarfile.TarError) as error:
        fail(f"{archive_name} is malformed: {error}")
print("PASS all four platform archives contain exact binaries and licence notices")

archive_path = dist / greenhouse_name
expected_tag = "opentendril-greenhouse:" + version
try:
    with gzip.open(archive_path, "rb") as compressed:
        with tarfile.open(fileobj=compressed, mode="r:") as archive:
            members = archive.getmembers()
            member_map = {}
            for member in members:
                path = pathlib.PurePosixPath(member.name)
                if path.is_absolute() or ".." in path.parts or not (member.isfile() or member.isdir()):
                    fail("Greenhouse Docker archive contains an unsafe or unsupported member")
                if member.name in member_map:
                    fail("Greenhouse Docker archive contains duplicate members")
                member_map[member.name] = member

            manifest_member = member_map.get("manifest.json")
            if manifest_member is None:
                fail("Greenhouse Docker archive has no manifest.json")
            manifest = json.load(archive.extractfile(manifest_member))
            if not isinstance(manifest, list) or len(manifest) != 1:
                fail("Greenhouse Docker archive must contain exactly one image")
            image = manifest[0]
            if image.get("RepoTags") != [expected_tag]:
                fail("Greenhouse Docker archive tag does not match VERSION")
            config_name = image.get("Config")
            config_member = member_map.get(config_name)
            if config_member is None:
                fail("Greenhouse Docker archive is missing its image config")
            config = json.load(archive.extractfile(config_member))
            if config.get("os") != "linux" or config.get("architecture") != "amd64":
                fail("Greenhouse image is not linux/amd64")
            labels = (config.get("config") or {}).get("Labels") or {}
            if labels.get("org.opencontainers.image.version") != version:
                fail("Greenhouse image version label does not match VERSION")
            if labels.get("org.opencontainers.image.revision") != source_sha:
                fail("Greenhouse image source revision label does not match the bound checkout")
            layers = image.get("Layers")
            if not isinstance(layers, list) or not layers:
                fail("Greenhouse Docker archive has no image layers")
            if any(layer not in member_map for layer in layers):
                fail("Greenhouse Docker archive is missing a referenced image layer")
            required_licenses = {
                "usr/share/licenses/opentendril/LICENSE",
                "usr/share/licenses/opentendril/NOTICE",
                "usr/share/licenses/opentendril/THIRD-PARTY-NOTICES-UI.txt",
                "usr/share/licenses/opentendril/UPSTREAM-OS-LICENSES.txt",
                "usr/share/licenses/opentendril/CORRESPONDING-SOURCE.txt",
                "usr/share/licenses/opentendril/alpine-packages.txt",
            }
            found_licenses = set()
            for layer_name in layers:
                layer_bytes = archive.extractfile(member_map[layer_name]).read()
                with tarfile.open(fileobj=__import__("io").BytesIO(layer_bytes), mode="r:*") as layer_tar:
                    for lm in layer_tar.getmembers():
                        norm = lm.name.lstrip("./")
                        if norm in required_licenses and lm.isfile() and lm.size > 0:
                            found_licenses.add(norm)
            missing_licenses = sorted(required_licenses - found_licenses)
            if missing_licenses:
                fail("Greenhouse image is missing required licence files: " + ", ".join(missing_licenses))
except (OSError, EOFError, tarfile.TarError, json.JSONDecodeError, TypeError, AttributeError) as error:
    fail("Greenhouse Docker archive is malformed: " + str(error))

print("PASS Greenhouse Docker archive integrity and single-image manifest")
print("PASS Greenhouse linux/amd64 tag, VERSION, and source revision metadata")
print("PASS Greenhouse licence, UI notice, corresponding-source, and Alpine package inventory files")

repo_root = pathlib.Path(sys.argv[4])
source_archive_path = dist / greenhouse_source_name
try:
    dockerfile_text = (repo_root / "ui" / "Dockerfile").read_text(encoding="utf-8")
    m_img = re.search(r"^FROM\s+(nginxinc/nginx-unprivileged:\S+@sha256:[0-9a-f]{64})\s*$", dockerfile_text, re.M)
    if not m_img:
        fail("ui/Dockerfile is missing digest-pinned runtime base image")
    expected_runtime_image = m_img.group(1)

    manifest_bytes = (repo_root / "ui" / "greenhouse-source-manifest.json").read_bytes()
    trusted_manifest = json.loads(manifest_bytes.decode("utf-8"))
    if trusted_manifest.get("runtimeBaseImage") != expected_runtime_image:
        fail("ui/greenhouse-source-manifest.json runtimeBaseImage does not match ui/Dockerfile")

    key_hasher = hashlib.sha256()
    key_hasher.update(("runtimeBaseImage=" + expected_runtime_image + "\n").encode("utf-8"))
    for rel in (
        "LICENSE",
        "NOTICE",
        "ui/THIRD-PARTY-NOTICES.txt",
        "ui/UPSTREAM-OS-LICENSES.txt",
        "ui/CORRESPONDING-SOURCE.txt",
        "ui/greenhouse-source-manifest.json",
    ):
        data = (repo_root / rel).read_bytes()
        key_hasher.update(f"{rel}={hashlib.sha256(data).hexdigest()}\n".encode("utf-8"))
    expected_source_key = key_hasher.hexdigest()

    expected_sha512 = {}
    for entry in trusted_manifest["aports"]:
        for f in entry["files"]:
            expected_sha512[f["path"]] = f["sha512"]
    for f in trusted_manifest["nginx"]["files"]:
        expected_sha512[f["path"]] = f["sha512"]
    for f in trusted_manifest["baseImageLicenses"]:
        expected_sha512[f["path"]] = f["sha512"]
    for name, rel in (
        ("LICENSE", "LICENSE"),
        ("NOTICE", "NOTICE"),
        ("THIRD-PARTY-NOTICES-UI.txt", "ui/THIRD-PARTY-NOTICES.txt"),
        ("UPSTREAM-OS-LICENSES.txt", "ui/UPSTREAM-OS-LICENSES.txt"),
        ("CORRESPONDING-SOURCE.txt", "ui/CORRESPONDING-SOURCE.txt"),
    ):
        expected_sha512[name] = hashlib.sha512((repo_root / rel).read_bytes()).hexdigest()

    required_src = set(expected_sha512) | set(trusted_manifest["bundledNotices"]) | {"SHA512SUMS"}

    with tarfile.open(source_archive_path, mode="r:gz") as sarch:
        smembers = {}
        for sm in sarch.getmembers():
            if sm.isdir():
                continue
            snorm = sm.name.lstrip("./")
            spath = pathlib.PurePosixPath(snorm)
            if spath.is_absolute() or ".." in spath.parts or not sm.isfile():
                fail("Greenhouse corresponding-source archive contains an unsafe member: " + sm.name)
            if snorm in smembers:
                fail("Greenhouse corresponding-source archive contains duplicate member: " + snorm)
            smembers[snorm] = sm

        missing_src = sorted(required_src - set(smembers))
        if missing_src:
            fail("Greenhouse corresponding-source archive is missing required members from trusted manifest: " + ", ".join(missing_src))
        extra_src = sorted(set(smembers) - required_src)
        if extra_src:
            fail("Greenhouse corresponding-source archive contains unexpected members not in trusted manifest: " + ", ".join(extra_src))

        actual_digests = {}
        for srel, sm in smembers.items():
            if srel == "SHA512SUMS":
                continue
            actual_digests[srel] = hashlib.sha512(sarch.extractfile(sm).read()).hexdigest()

        for srel, exp_sha in sorted(expected_sha512.items()):
            if actual_digests.get(srel) != exp_sha:
                fail("Greenhouse corresponding-source archive trusted manifest SHA-512 mismatch for " + srel)

        smanifest_lines = sarch.extractfile(smembers["SOURCE-MANIFEST.txt"]).read().decode("utf-8").splitlines()
        smanifest = dict(line.split("=", 1) for line in smanifest_lines if "=" in line)
        if smanifest.get("runtimeBaseImage") != expected_runtime_image:
            fail("Greenhouse corresponding-source archive runtimeBaseImage does not match ui/Dockerfile")
        if smanifest.get("sourceKey") != expected_source_key:
            fail("Greenhouse corresponding-source archive sourceKey does not match current manifests")

        ssums_lines = sarch.extractfile(smembers["SHA512SUMS"]).read().decode("utf-8").splitlines()
        listed = set()
        for line in ssums_lines:
            if not line.strip():
                continue
            sdig, _, srel = line.partition("  ")
            if len(sdig) != 128 or srel not in actual_digests:
                fail("Greenhouse corresponding-source archive has invalid SHA512SUMS line")
            if actual_digests[srel] != sdig:
                fail("Greenhouse corresponding-source archive SHA-512 mismatch for " + srel)
            listed.add(srel)
        if listed != set(actual_digests):
            fail("Greenhouse corresponding-source archive SHA512SUMS does not cover exact members")
except (OSError, EOFError, tarfile.TarError, UnicodeDecodeError, json.JSONDecodeError, KeyError) as error:
    fail("Greenhouse corresponding-source archive is malformed: " + str(error))

print("PASS Greenhouse corresponding-source archive trusted-manifest completeness, sourceKey, and SHA-512 verification")
PY
