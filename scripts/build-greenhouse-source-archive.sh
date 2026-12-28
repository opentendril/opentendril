#!/usr/bin/env bash
# Copyright (c) 2026 Drew Wolrige
# SPDX-License-Identifier: Apache-2.0
# Purpose: Deterministically build (or verify and reuse) the corresponding-source
#   archive for the pinned Greenhouse runtime base image using the manifest in
#   ui/CORRESPONDING-SOURCE.txt.
#
# Constraints:
#   Requires curl, tar, gzip, python3, and Docker (for fresh builds). Fails
#   closed on any missing file or SHA-512 mismatch. Reuses an existing archive
#   whenever sourceKey matches ui/Dockerfile and the notice/source manifests.
#
# Usage:
#   scripts/build-greenhouse-source-archive.sh <output-tar-gz> [reuse-tar-gz]
#   scripts/build-greenhouse-source-archive.sh --print-key
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "${script_dir}/.." && pwd)"

if [ "${1:-}" = "--print-key" ]; then
  python3 - "$repo_root" <<'PY'
import hashlib, pathlib, re, sys

repo = pathlib.Path(sys.argv[1])
dockerfile = (repo / "ui" / "Dockerfile").read_text(encoding="utf-8")
m = re.search(r"^FROM\s+(nginxinc/nginx-unprivileged:\S+@sha256:[0-9a-f]{64})\s*$", dockerfile, re.M)
if not m:
    raise SystemExit("failed to find digest-pinned Greenhouse runtime base image in ui/Dockerfile")
runtime_image = m.group(1)

h = hashlib.sha256()
h.update(("runtimeBaseImage=" + runtime_image + "\n").encode("utf-8"))
for rel in (
    "LICENSE",
    "NOTICE",
    "ui/THIRD-PARTY-NOTICES.txt",
    "ui/UPSTREAM-OS-LICENSES.txt",
    "ui/CORRESPONDING-SOURCE.txt",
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
import hashlib, pathlib, re, sys, tarfile

repo = pathlib.Path(sys.argv[1])
archive_file = pathlib.Path(sys.argv[2])
expected_key = sys.argv[3]

dockerfile = (repo / "ui" / "Dockerfile").read_text(encoding="utf-8")
m = re.search(r"^FROM\s+(nginxinc/nginx-unprivileged:\S+@sha256:[0-9a-f]{64})\s*$", dockerfile, re.M)
if not m:
    raise SystemExit("missing pinned runtime base image in ui/Dockerfile")
runtime_image = m.group(1)

manifest_txt = (repo / "ui" / "CORRESPONDING-SOURCE.txt").read_text(encoding="utf-8")
origins = re.findall(r"^\s+([a-z0-9-]+)\s+\S+\s+main/[a-z0-9-]+\s+[0-9a-f]{40}\s*$", manifest_txt, re.M)
if not origins:
    raise SystemExit("no Alpine origin packages parsed from ui/CORRESPONDING-SOURCE.txt")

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

    required = {
        "SOURCE-MANIFEST.txt",
        "SHA512SUMS",
        "LICENSE",
        "NOTICE",
        "THIRD-PARTY-NOTICES-UI.txt",
        "UPSTREAM-OS-LICENSES.txt",
        "CORRESPONDING-SOURCE.txt",
        "alpine-packages.txt",
        "nginx/docker-nginx-unprivileged-LICENSE",
        "nginx/alpine-Dockerfile",
        "nginx/alpine-slim-Dockerfile",
        "nginx/pkg-oss-1.27.5-1.tar.gz",
        "licenses/nginx/COPYRIGHT",
    }
    for o in origins:
        required.add(f"aports/{o}/APKBUILD")
    missing = sorted(required - set(members))
    if missing:
        raise SystemExit("source archive missing required members: " + ", ".join(missing))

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
        if len(digest) != 128 or rel not in members:
            raise SystemExit(f"invalid SHA512SUMS entry: {line}")
        actual = hashlib.sha512(tf.extractfile(members[rel]).read()).hexdigest()
        if actual != digest:
            raise SystemExit(f"SHA-512 verification failed for {rel}")
        listed.add(rel)
    expected_listed = set(members) - {"SHA512SUMS"}
    if listed != expected_listed:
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
    echo "INFO: reusable archive ${reuse_path} did not match sourceKey=${source_key}; rebuilding." >&2
  fi
fi

work=$(mktemp -d "${TMPDIR:-/tmp}/opentendril-greenhouse-src-archive.XXXXXX")
trap 'rm -rf "$work"' EXIT
stage="${work}/stage"
mkdir -p "${stage}/aports" "${stage}/nginx" "${stage}/licenses"

runtime_image=$(python3 - "$repo_root" <<'PY'
import pathlib, re, sys
df = (pathlib.Path(sys.argv[1]) / "ui" / "Dockerfile").read_text(encoding="utf-8")
m = re.search(r"^FROM\s+(nginxinc/nginx-unprivileged:\S+@sha256:[0-9a-f]{64})\s*$", df, re.M)
if not m:
    raise SystemExit("missing pinned runtime base image in ui/Dockerfile")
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
import concurrent.futures, hashlib, pathlib, re, subprocess, sys

repo = pathlib.Path(sys.argv[1])
stage = pathlib.Path(sys.argv[2])
runtime_image = sys.argv[3]
source_key = sys.argv[4]

manifest = (repo / "ui" / "CORRESPONDING-SOURCE.txt").read_text(encoding="utf-8")
pkgs = re.findall(r"^\s+([a-z0-9-]+)\s+(\S+)\s+(main/[a-z0-9-]+)\s+([0-9a-f]{40})\s*$", manifest, re.M)
if len(pkgs) == 0:
    raise SystemExit("no Alpine origin packages parsed from ui/CORRESPONDING-SOURCE.txt")

ng_commit_m = re.search(r"^  Commit:\s+([0-9a-f]{40})\s*$", manifest, re.M)
pkgo_ver_m = re.search(r"https://github\.com/nginx/pkg-oss/archive/([^/\s]+)\.tar\.gz", manifest)
pkgo_sha_m = re.search(r"^    SHA-512:\s+([0-9a-f]{128})\s*$", manifest, re.M)
if not (ng_commit_m and pkgo_ver_m and pkgo_sha_m):
    raise SystemExit("missing pinned NGINX metadata in ui/CORRESPONDING-SOURCE.txt")
ng_commit = ng_commit_m.group(1)
pkgo_ver = pkgo_ver_m.group(1)
pkgo_sha = pkgo_sha_m.group(1)

def fetch_verified(dest, urls, expected_sha512=None):
    dest.parent.mkdir(parents=True, exist_ok=True)
    last_err = None
    for u in urls:
        res = subprocess.run(
            ["curl", "-fsSL", "--retry", "3", "--retry-delay", "2", "--max-time", "90", "-o", str(dest), u],
            capture_output=True, text=True
        )
        if res.returncode != 0:
            last_err = f"{u}: {res.stderr.strip() or res.returncode}"
            continue
        actual = hashlib.sha512(dest.read_bytes()).hexdigest()
        if expected_sha512 and actual != expected_sha512:
            last_err = f"{u}: sha512 mismatch {actual[:16]} != {expected_sha512[:16]}"
            dest.unlink(missing_ok=True)
            continue
        return
    raise RuntimeError(f"failed to fetch {dest.name}: {last_err}")

downloads = []
for origin, ver, apath, commit in pkgs:
    pdir = stage / "aports" / origin
    pdir.mkdir(parents=True, exist_ok=True)
    ab_path = pdir / "APKBUILD"
    fetch_verified(ab_path, [f"https://gitlab.alpinelinux.org/alpine/aports/-/raw/{commit}/{apath}/APKBUILD"])
    eval_script = (
        "pkgname=; _pkgname=; pkgver=; pkgrel=; _ver=; source=; sha512sums=; "
        "builddir=; _srcver=; _ab_srcver=; "
        f". '{ab_path}' 2>/dev/null || true; "
        "printf '===SOURCE===\\n%s\\n===SHA512===\\n%s\\n' \"$source\" \"$sha512sums\""
    )
    out = subprocess.check_output(["sh", "-c", eval_script], text=True)
    _, rest = out.split("===SOURCE===\n", 1)
    src_block, sha_block = rest.split("\n===SHA512===\n", 1)
    sha_map = {}
    for sline in sha_block.splitlines():
        sline = sline.strip()
        if not sline:
            continue
        parts = sline.split(None, 1)
        if len(parts) == 2 and len(parts[0]) == 128:
            sha_map[parts[1].strip()] = parts[0]
    for item in [tok.strip() for tok in src_block.split() if tok.strip()]:
        if "::" in item:
            fname, url = item.split("::", 1)
        elif "://" in item:
            url = item
            fname = url.rsplit("/", 1)[-1]
        else:
            fname = item
            url = f"https://gitlab.alpinelinux.org/alpine/aports/-/raw/{commit}/{apath}/{fname}"
        expected = sha_map.get(fname)
        if not expected:
            raise SystemExit(f"missing sha512sum for {origin}/{fname} in APKBUILD")
        tried = [url]
        if url.startswith("https://ftp.gnu.org/gnu/"):
            tried.append(url.replace("https://ftp.gnu.org/gnu/", "https://ftpmirror.gnu.org/gnu/"))
        if "://" in item:
            tried.append(f"https://dev.alpinelinux.org/archive/{origin}/{fname}")
        downloads.append((pdir / fname, tried, expected))

ng_dir = stage / "nginx"
downloads.extend([
    (ng_dir / "docker-nginx-unprivileged-LICENSE", [f"https://raw.githubusercontent.com/nginx/docker-nginx-unprivileged/{ng_commit}/LICENSE"], None),
    (ng_dir / "alpine-slim-Dockerfile", [f"https://raw.githubusercontent.com/nginx/docker-nginx-unprivileged/{ng_commit}/mainline/alpine-slim/Dockerfile"], None),
    (ng_dir / "alpine-Dockerfile", [f"https://raw.githubusercontent.com/nginx/docker-nginx-unprivileged/{ng_commit}/mainline/alpine/Dockerfile"], None),
    (ng_dir / f"pkg-oss-{pkgo_ver}.tar.gz", [f"https://github.com/nginx/pkg-oss/archive/{pkgo_ver}.tar.gz"], pkgo_sha),
])

print(f"Downloading and SHA-512 verifying {len(downloads)} Greenhouse source/build files across {len(pkgs)} Alpine origin packages + NGINX...")
with concurrent.futures.ThreadPoolExecutor(max_workers=8) as ex:
    futs = [ex.submit(fetch_verified, dest, urls, exp) for dest, urls, exp in downloads]
    for f in concurrent.futures.as_completed(futs):
        f.result()

(stage / "SOURCE-MANIFEST.txt").write_text(
    f"sourceKey={source_key}\n"
    f"runtimeBaseImage={runtime_image}\n"
    f"originCount={len(pkgs)}\n"
    f"downloadedFileCount={len(downloads)}\n"
    f"nginxCommit={ng_commit}\n"
    f"pkgOssVersion={pkgo_ver}\n"
    f"pkgOssSha512={pkgo_sha}\n"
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
