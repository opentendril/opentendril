#!/usr/bin/env bash
# Copyright (c) 2026 Drew Wolrige
# SPDX-License-Identifier: Apache-2.0
# Purpose: Deterministically build (or verify and reuse) the corresponding-source
#   archive for the pinned Greenhouse runtime base image using the trusted
#   committed manifest in ui/greenhouse-source-manifest.json.
#
# Constraints:
#   Requires curl, tar, gzip, python3, and Docker (for fresh builds). Never
#   executes downloaded APKBUILD shell code. Fails closed on any missing file,
#   unexpected file, or SHA-512 mismatch against the committed manifest. Reuses
#   an existing archive whenever sourceKey and all pinned SHA-512 hashes match.
#
# Usage:
#   scripts/build-greenhouse-source-archive.sh <output-tar-gz> [reuse-tar-gz]
#   scripts/build-greenhouse-source-archive.sh --print-key
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "${script_dir}/.." && pwd)"

if [ "${1:-}" = "--print-key" ]; then
  python3 - "$repo_root" <<'PY'
import hashlib, json, pathlib, re, sys

repo = pathlib.Path(sys.argv[1])
dockerfile = (repo / "ui" / "Dockerfile").read_text(encoding="utf-8")
m = re.search(r"^FROM\s+(nginxinc/nginx-unprivileged:\S+@sha256:[0-9a-f]{64})\s*$", dockerfile, re.M)
if not m:
    raise SystemExit("failed to find digest-pinned Greenhouse runtime base image in ui/Dockerfile")
runtime_image = m.group(1)

manifest_bytes = (repo / "ui" / "greenhouse-source-manifest.json").read_bytes()
manifest = json.loads(manifest_bytes.decode("utf-8"))
if manifest.get("runtimeBaseImage") != runtime_image:
    raise SystemExit("ui/greenhouse-source-manifest.json runtimeBaseImage does not match ui/Dockerfile")

h = hashlib.sha256()
h.update(("runtimeBaseImage=" + runtime_image + "\n").encode("utf-8"))
for rel in (
    "LICENSE",
    "NOTICE",
    "ui/THIRD-PARTY-NOTICES.txt",
    "ui/UPSTREAM-OS-LICENSES.txt",
    "ui/CORRESPONDING-SOURCE.txt",
    "ui/greenhouse-source-manifest.json",
):
    data = (repo / rel).read_bytes()
    h.update(f"{rel}={hashlib.sha256(data).hexdigest()}\n".encode("utf-8"))
print(h.hexdigest())
PY
  exit 0
fi

if [ "$#" -lt 1 ] || [ "$#" -gt 2 ]; then
  echo "Usage: $0 <output-tar-gz> [reuse-tar-gz]" >&2
  echo "       $0 --print-key" >&2
  exit 2
fi

output_path=$1
reuse_path=${2:-${OPENTENDRIL_GREENHOUSE_SOURCE_ARCHIVE:-}}
source_key=$("$0" --print-key)

verify_archive() {
  local archive_file=$1
  python3 - "$repo_root" "$archive_file" "$source_key" <<'PY'
import hashlib, json, pathlib, re, sys, tarfile

repo = pathlib.Path(sys.argv[1])
archive_file = pathlib.Path(sys.argv[2])
expected_key = sys.argv[3]

dockerfile = (repo / "ui" / "Dockerfile").read_text(encoding="utf-8")
m = re.search(r"^FROM\s+(nginxinc/nginx-unprivileged:\S+@sha256:[0-9a-f]{64})\s*$", dockerfile, re.M)
if not m:
    raise SystemExit("missing pinned runtime base image in ui/Dockerfile")
runtime_image = m.group(1)

manifest = json.loads((repo / "ui" / "greenhouse-source-manifest.json").read_text(encoding="utf-8"))
if manifest.get("runtimeBaseImage") != runtime_image:
    raise SystemExit("manifest runtimeBaseImage does not match ui/Dockerfile")

expected_sha512 = {}
for entry in manifest["aports"]:
    for f in entry["files"]:
        expected_sha512[f["path"]] = f["sha512"]
for f in manifest["nginx"]["files"]:
    expected_sha512[f["path"]] = f["sha512"]
for f in manifest["baseImageLicenses"]:
    expected_sha512[f["path"]] = f["sha512"]

repo_bundled = {
    "LICENSE": repo / "LICENSE",
    "NOTICE": repo / "NOTICE",
    "THIRD-PARTY-NOTICES-UI.txt": repo / "ui" / "THIRD-PARTY-NOTICES.txt",
    "UPSTREAM-OS-LICENSES.txt": repo / "ui" / "UPSTREAM-OS-LICENSES.txt",
    "CORRESPONDING-SOURCE.txt": repo / "ui" / "CORRESPONDING-SOURCE.txt",
}
for name, p in repo_bundled.items():
    expected_sha512[name] = hashlib.sha512(p.read_bytes()).hexdigest()

required = set(expected_sha512) | set(manifest["bundledNotices"]) | {"SHA512SUMS"}

with tarfile.open(archive_file, mode="r:gz") as tf:
    members = {}
    for mem in tf.getmembers():
        if mem.isdir():
            continue
        norm = mem.name.lstrip("./")
        if norm.startswith("/") or ".." in pathlib.PurePosixPath(norm).parts or not mem.isfile():
            raise SystemExit(f"unsafe member in source archive: {mem.name}")
        if norm in members:
            raise SystemExit(f"duplicate member in source archive: {norm}")
        members[norm] = mem

    missing = sorted(required - set(members))
    if missing:
        raise SystemExit("source archive missing required members from trusted manifest: " + ", ".join(missing))
    extra = sorted(set(members) - required)
    if extra:
        raise SystemExit("source archive contains unexpected members not in trusted manifest: " + ", ".join(extra))

    actual_digests = {}
    for rel, mem in members.items():
        if rel == "SHA512SUMS":
            continue
        actual_digests[rel] = hashlib.sha512(tf.extractfile(mem).read()).hexdigest()

    for rel, exp_sha in sorted(expected_sha512.items()):
        if actual_digests.get(rel) != exp_sha:
            raise SystemExit(f"trusted manifest SHA-512 mismatch for {rel}")

    smanifest = tf.extractfile(members["SOURCE-MANIFEST.txt"]).read().decode("utf-8")
    kv = {}
    for line in smanifest.splitlines():
        if "=" in line:
            k, v = line.split("=", 1)
            kv[k.strip()] = v.strip()
    if kv.get("sourceKey") != expected_key:
        raise SystemExit(f"sourceKey mismatch: got {kv.get('sourceKey')}, expected {expected_key}")
    if kv.get("runtimeBaseImage") != runtime_image:
        raise SystemExit(f"runtimeBaseImage mismatch: got {kv.get('runtimeBaseImage')}, expected {runtime_image}")

    sums_txt = tf.extractfile(members["SHA512SUMS"]).read().decode("utf-8")
    listed = set()
    for line in sums_txt.splitlines():
        if not line.strip():
            continue
        digest, _, rel = line.partition("  ")
        if len(digest) != 128 or rel not in actual_digests:
            raise SystemExit(f"invalid SHA512SUMS entry: {line}")
        if actual_digests[rel] != digest:
            raise SystemExit(f"SHA512SUMS mismatch for {rel}")
        listed.add(rel)
    if listed != set(actual_digests):
        raise SystemExit("SHA512SUMS does not cover exact archive contents")
PY
}

if [ -n "$reuse_path" ] && [ -f "$reuse_path" ]; then
  if verify_archive "$reuse_path" 2>/dev/null; then
    mkdir -p "$(dirname "$output_path")"
    if [ "$(cd "$(dirname "$reuse_path")" && pwd)/$(basename "$reuse_path")" != "$(cd "$(dirname "$output_path")" && pwd)/$(basename "$output_path")" ]; then
      cp "$reuse_path" "$output_path"
    fi
    echo "REUSED Greenhouse corresponding-source archive (sourceKey=${source_key}): ${output_path}"
    exit 0
  else
    echo "INFO: reusable archive ${reuse_path} did not match trusted manifest (sourceKey=${source_key}); rebuilding." >&2
  fi
fi

work=$(mktemp -d "${TMPDIR:-/tmp}/opentendril-greenhouse-src-archive.XXXXXX")
trap 'rm -rf "$work"' EXIT
stage="${work}/stage"
mkdir -p "${stage}/aports" "${stage}/nginx" "${stage}/licenses"

runtime_image=$(python3 - "$repo_root" <<'PY'
import json, pathlib, re, sys
repo = pathlib.Path(sys.argv[1])
df = (repo / "ui" / "Dockerfile").read_text(encoding="utf-8")
m = re.search(r"^FROM\s+(nginxinc/nginx-unprivileged:\S+@sha256:[0-9a-f]{64})\s*$", df, re.M)
if not m:
    raise SystemExit("missing pinned runtime base image in ui/Dockerfile")
manifest = json.loads((repo / "ui" / "greenhouse-source-manifest.json").read_text(encoding="utf-8"))
if manifest.get("runtimeBaseImage") != m.group(1):
    raise SystemExit("manifest runtimeBaseImage does not match ui/Dockerfile")
print(m.group(1))
PY
)

if ! docker image inspect "$runtime_image" >/dev/null 2>&1; then
  docker pull "$runtime_image" >/dev/null
fi

docker run --rm --entrypoint /bin/sh "$runtime_image" -c '
  awk -F: '\''
    BEGIN { print "package\tversion\torigin\tlicense\turl\tmaintainer" }
    $1 == "P" { p = substr($0, 3) }
    $1 == "V" { v = substr($0, 3) }
    $1 == "o" { o = substr($0, 3) }
    $1 == "L" { l = substr($0, 3) }
    $1 == "U" { u = substr($0, 3) }
    $1 == "m" { m = substr($0, 3) }
    /^$/ { if (p != "") printf "%s\t%s\t%s\t%s\t%s\t%s\n", p, v, o, l, u, m; p = v = o = l = u = m = "" }
    END { if (p != "") printf "%s\t%s\t%s\t%s\t%s\t%s\n", p, v, o, l, u, m }
  '\'' /lib/apk/db/installed
' > "${stage}/alpine-packages.txt"

docker run --rm --entrypoint /bin/sh "$runtime_image" -c 'tar -C /usr/share/licenses -cf - .' \
  | tar -C "${stage}/licenses" -xf -

cp "${repo_root}/LICENSE" "${stage}/LICENSE"
cp "${repo_root}/NOTICE" "${stage}/NOTICE"
cp "${repo_root}/ui/THIRD-PARTY-NOTICES.txt" "${stage}/THIRD-PARTY-NOTICES-UI.txt"
cp "${repo_root}/ui/UPSTREAM-OS-LICENSES.txt" "${stage}/UPSTREAM-OS-LICENSES.txt"
cp "${repo_root}/ui/CORRESPONDING-SOURCE.txt" "${stage}/CORRESPONDING-SOURCE.txt"

python3 - "$repo_root" "$stage" "$runtime_image" "$source_key" <<'PY'
import concurrent.futures, hashlib, json, pathlib, subprocess, sys

repo = pathlib.Path(sys.argv[1])
stage = pathlib.Path(sys.argv[2])
runtime_image = sys.argv[3]
source_key = sys.argv[4]

manifest = json.loads((repo / "ui" / "greenhouse-source-manifest.json").read_text(encoding="utf-8"))
if manifest.get("runtimeBaseImage") != runtime_image:
    raise SystemExit("manifest runtimeBaseImage does not match ui/Dockerfile")

def validate_rel(rel):
    p = pathlib.PurePosixPath(rel)
    if p.is_absolute() or ".." in p.parts:
        raise SystemExit(f"unsafe relative path in manifest: {rel}")
    return rel

def fetch_verified(dest, urls, expected_sha512):
    dest.parent.mkdir(parents=True, exist_ok=True)
    last_err = None
    for u in urls:
        if not u.startswith("https://"):
            raise RuntimeError(f"refusing non-HTTPS source URL: {u}")
        res = subprocess.run(
            ["curl", "--proto", "=https", "--proto-redir", "=https", "-fsSL", "--retry", "3", "--retry-delay", "2", "--max-time", "90", "-o", str(dest), u],
            capture_output=True, text=True
        )
        if res.returncode != 0:
            last_err = f"{u}: {res.stderr.strip() or res.returncode}"
            continue
        actual = hashlib.sha512(dest.read_bytes()).hexdigest()
        if actual != expected_sha512:
            last_err = f"{u}: sha512 mismatch {actual[:16]} != {expected_sha512[:16]}"
            dest.unlink(missing_ok=True)
            continue
        return
    raise RuntimeError(f"failed to fetch {dest.name}: {last_err}")

downloads = []
for entry in manifest["aports"]:
    for f in entry["files"]:
        rel = validate_rel(f["path"])
        downloads.append((stage / rel, f["urls"], f["sha512"]))
for f in manifest["nginx"]["files"]:
    rel = validate_rel(f["path"])
    downloads.append((stage / rel, f["urls"], f["sha512"]))

print(f"Downloading and SHA-512 verifying {len(downloads)} Greenhouse source/build files from trusted manifest (no APKBUILD execution)...")
with concurrent.futures.ThreadPoolExecutor(max_workers=8) as ex:
    futs = [ex.submit(fetch_verified, dest, urls, exp) for dest, urls, exp in downloads]
    for f in concurrent.futures.as_completed(futs):
        f.result()

# Verify extracted base-image license files match the trusted manifest
for lf in manifest["baseImageLicenses"]:
    rel = validate_rel(lf["path"])
    p = stage / rel
    if not p.is_file():
        raise SystemExit(f"missing base-image license file: {rel}")
    actual = hashlib.sha512(p.read_bytes()).hexdigest()
    if actual != lf["sha512"]:
        raise SystemExit(f"base-image license SHA-512 mismatch for {rel}")

(stage / "SOURCE-MANIFEST.txt").write_text(
    f"sourceKey={source_key}\n"
    f"runtimeBaseImage={runtime_image}\n"
    f"originCount={len(manifest['aports'])}\n"
    f"downloadedFileCount={len(downloads)}\n"
    f"nginxCommit={manifest['nginx']['commit']}\n"
    f"pkgOssVersion={manifest['nginx']['pkgOssVersion']}\n"
    f"firstPartyUiSource=https://github.com/opentendril/opentendril (ui/ at release tag)\n",
    encoding="utf-8",
)

sums = []
for p in sorted(stage.rglob("*")):
    if p.is_file():
        rel = p.relative_to(stage).as_posix()
        digest = hashlib.sha512(p.read_bytes()).hexdigest()
        sums.append(f"{digest}  {rel}")
(stage / "SHA512SUMS").write_text("\n".join(sums) + "\n", encoding="utf-8")
PY

mkdir -p "$(dirname "$output_path")"
tmp_out="${work}/archive.tar.gz"
tar -C "$stage" --sort=name --mtime='UTC 1970-01-01' --owner=0 --group=0 --numeric-owner -cf - . \
  | gzip -n > "$tmp_out"
mv "$tmp_out" "$output_path"
verify_archive "$output_path"
echo "BUILT and VERIFIED Greenhouse corresponding-source archive (sourceKey=${source_key}): ${output_path}"
