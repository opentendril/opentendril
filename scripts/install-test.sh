#!/usr/bin/env bash
# File: scripts/install-test.sh
# Purpose: Exercise first-party installer contracts against disposable host
# fixtures and command shims rather than the running host installation.
#
# Isolation and scope:
#   Disposable directories and PATH shims stand in for uname, curl, checksum
#   tools, tar, systemd, and install/copy. Tests do not reach GitHub and must
#   not mutate the host account or repository.
#
# Usage:
#   bash scripts/install-test.sh
#
# Revision history:
#   2026-12-25 - Assert interrupted-upgrade recovery protects rollback state
#                with mode 0700 under a permissive umask.
#   2026-12-23 - Cover posture-aware required health, legacy rollback reports,
#                and independently verified interrupted recovery.
#   2026-12-21 - Cover recorded full posture resolution, pre-restart recording,
#                and rollback when readiness validation fails.
#   2026-12-20 - Cover the 18881 fresh-install default, preserved upgrade ports,
#                bounded restart policy, transport readiness, rollback
#                compatibility, and administrator-owned unit configuration.

set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "${script_dir}/.." && pwd)"
installer="${repo_root}/install.sh"
GREENHOUSE_WRAPPER="/usr/local/sbin/opentendril-greenhouse"

if [ ! -f "${installer}" ]; then
  echo "missing ${installer}" >&2
  exit 1
fi

need_host_cmd() {
  local cmd=$1
  if ! type -P "${cmd}" >/dev/null 2>&1; then
    echo "host is missing ${cmd}, required to build installer fixtures" >&2
    exit 1
  fi
}

need_host_cmd tar
need_host_cmd gzip
need_host_cmd sha256sum
need_host_cmd mkdir
need_host_cmd mktemp
need_host_cmd install
need_host_cmd cp
need_host_cmd chmod
need_host_cmd rm
need_host_cmd cat
need_host_cmd tr
need_host_cmd id
need_host_cmd stat
need_host_cmd grep
need_host_cmd touch
need_host_cmd cmp
need_host_cmd diff
need_host_cmd python3

real_home="${HOME}"
host_tendril=""
host_tendril_hash=""
if [ -f "${real_home}/.local/bin/tendril" ]; then
  host_tendril="${real_home}/.local/bin/tendril"
  host_tendril_hash="$(sha256sum "${host_tendril}")"
fi

host_unit_path="/etc/systemd/system/tendril.service"
host_sudoers_path="/etc/sudoers.d/opentendril-p2"
host_unit_before="absent"
host_sudoers_before="absent"
if [ -e "${host_unit_path}" ]; then
  host_unit_before="$(stat -c '%s %Y' "${host_unit_path}" 2>/dev/null || echo present)"
fi
if [ -e "${host_sudoers_path}" ]; then
  host_sudoers_before="$(stat -c '%s %Y' "${host_sudoers_path}" 2>/dev/null || echo present)"
fi
host_tendril_home_before="$(ls -la /home/tendril 2>/dev/null || echo '__missing__')"

tmp_root="$(mktemp -d "${TMPDIR:-/tmp}/install-test.XXXXXX")"
trap 'rm -rf "${tmp_root}"' EXIT

stdout_file=""
stderr_file=""
events_file=""
status=0
failures=0
passes=0

pass() {
  echo "ok: $1"
  passes=$((passes + 1))
}

fail() {
  echo "FAIL: $1"
  if [ "$#" -gt 1 ]; then
    printf '  %s\n' "$2"
  fi
  failures=$((failures + 1))
}

file_hash() {
  local out
  out="$(sha256sum "$1")"
  printf '%s' "${out%% *}"
}

set_fixture_path_owner() {
  local path=$1
  local owner=$2
  local group=$3
  local key
  key=${path//\//%}
  mkdir -p "${ROOT}/meta/owners" "${ROOT}/meta/groups"
  printf '%s\n' "${owner}" >"${ROOT}/meta/owners/${key}"
  printf '%s\n' "${group}" >"${ROOT}/meta/groups/${key}"
}

# --- per-case fixture -------------------------------------------------------

ROOT=""
HOME_DIR=""
TMP_DIR=""
SHIM_DIR=""
FIXTURE_DIR=""
UNAME_S=Linux
UNAME_M=x86_64
WSL_DISTRO=""
PIN_VERSION=""
CHECKSUM_TOOL=sha256sum
FIXTURE_REVISION=0123456789abcdef0123456789abcdef01234567
FIXTURE_IMAGE_VERSION=""
FIXTURE_IMAGE_REVISION=""
FIXTURE_IMAGE_ARCH=amd64
FIXTURE_IMAGE_OS=linux
FIXTURE_IMAGE_TAG=""
FIXTURE_CANONICAL_VERSION=""
FIXTURE_MISSING_GREENHOUSE=0
FIXTURE_BAD_GREENHOUSE_CHECKSUM=0
FIXTURE_CORRUPT_GREENHOUSE=0
FIXTURE_PRESERVE_CHECKSUMS=0
FIXTURE_MISSING_GREENHOUSE_CHECKSUM=0

write_exec() {
  local path=$1
  rm -f "${path}"
  cat >"${path}"
  chmod +x "${path}"
}

setup_shims() {
  local real_tar real_install real_cp real_sha256
  real_tar="$(type -P tar)"
  real_install="$(type -P install)"
  real_cp="$(type -P cp)"
  real_sha256="$(type -P sha256sum)"

  ln -sfn "$(type -P mkdir)" "${SHIM_DIR}/mkdir"
  real_mktemp="$(type -P mktemp)"
  write_exec "${SHIM_DIR}/mktemp" <<EOF
#!/bin/sh
if [ -f "${SHIM_DIR}/hostpath.lib" ]; then
  . "${SHIM_DIR}/hostpath.lib"
fi
case "\$1" in
  /var/tmp/opentendril-upgrade-ready.XXXXXX)
    exec "${real_mktemp}" "${TMP_DIR}/opentendril-upgrade-ready.XXXXXX"
    ;;
  /var/tmp/opentendril-upgrade-helper.XXXXXX)
    exec "${real_mktemp}" "${TMP_DIR}/opentendril-upgrade-helper.XXXXXX"
    ;;
esac
if [ "\$1" = -d ]; then
  case "\$2" in
    /var/lib/opentendril-upgrade/transaction.*)
      exec "${real_mktemp}" -d "\$(hostpath "\$2")"
      ;;
  esac
fi
exec "${real_mktemp}" "\$@"
EOF
  ln -sfn "$(type -P chmod)" "${SHIM_DIR}/chmod"
  ln -sfn "$(type -P rm)" "${SHIM_DIR}/rm"
  ln -sfn "$(type -P cat)" "${SHIM_DIR}/cat"
  ln -sfn "$(type -P tr)" "${SHIM_DIR}/tr"
  ln -sfn "$(type -P env)" "${SHIM_DIR}/env"
  ln -sfn "$(type -P wc)" "${SHIM_DIR}/wc"
  ln -sfn "$(type -P awk)" "${SHIM_DIR}/awk"
  ln -sfn "$(type -P mv)" "${SHIM_DIR}/mv"
  ln -sfn "$(type -P dirname)" "${SHIM_DIR}/dirname"
  ln -sfn "$(type -P id)" "${SHIM_DIR}/id"
  ln -sfn "$(type -P grep)" "${SHIM_DIR}/grep"
  ln -sfn "$(type -P touch)" "${SHIM_DIR}/touch"
  # GNU tar decompresses .gz by execing gzip from PATH.
  ln -sfn "$(type -P gzip)" "${SHIM_DIR}/gzip"

  write_exec "${SHIM_DIR}/uname" <<'EOF'
#!/bin/sh
case "$1" in
  -s) printf '%s\n' "${UNAME_S:-Linux}" ;;
  -m) printf '%s\n' "${UNAME_M:-x86_64}" ;;
  -r) printf '%s\n' "${UNAME_R:-6.8.0-generic}" ;;
  *) printf '%s\n' "${UNAME_S:-Linux}" ;;
esac
EOF

  write_exec "${SHIM_DIR}/curl" <<EOF
#!/bin/sh
out=""
url=""
while [ \$# -gt 0 ]; do
  case "\$1" in
    -o|--output)
      out=\$2
      shift 2
      ;;
    --output=*)
      out=\${1#--output=}
      shift
      ;;
    --proto|--proto-redir|--max-redirs|--connect-timeout|--max-time)
      shift 2
      ;;
    --proto=*|-fsSL|-f|-s|-S|-L|--tlsv1.2)
      shift
      ;;
    -*)
      shift
      ;;
    *)
      url=\$1
      shift
      ;;
  esac
done
printf 'CMD curl %s\n' "\$url" >> "${events_file}"
case "\$url" in
  https://github.com/opentendril/opentendril/releases/*) ;;
  *)
    printf 'curl shim: refusing non-release URL: %s\n' "\$url" >&2
    exit 1
    ;;
esac
base=\${url##*/}
if [ "\$base" = checksums.txt ] && [ -f "${ROOT}/fail-checksums-download" ]; then
  exit 1
fi
case "\$base" in
  *.tar.gz)
    if [ -f "${ROOT}/fail-archive-download" ]; then
      exit 1
    fi
    ;;
esac
src="${FIXTURE_DIR}/\$base"
if [ ! -f "\$src" ]; then
  printf 'curl shim: missing fixture %s\n' "\$src" >&2
  exit 1
fi
if [ -z "\$out" ]; then
  printf 'curl shim: no -o path\n' >&2
  exit 1
fi
"${real_cp}" "\$src" "\$out"
EOF

  write_exec "${SHIM_DIR}/tar" <<EOF
#!/bin/sh
printf 'CMD tar %s\n' "\$*" >> "${events_file}"
exec "${real_tar}" "\$@"
EOF

  write_exec "${SHIM_DIR}/install" <<EOF
#!/bin/sh
printf 'CMD install %s\n' "\$*" >> "${events_file}"
exec "${real_install}" "\$@"
EOF

  write_exec "${SHIM_DIR}/cp" <<EOF
#!/bin/sh
printf 'CMD cp %s\n' "\$*" >> "${events_file}"
exec "${real_cp}" "\$@"
EOF

  if [ "${CHECKSUM_TOOL}" = sha256sum ]; then
    write_exec "${SHIM_DIR}/sha256sum" <<EOF
#!/bin/sh
printf 'CMD sha256sum %s\n' "\$*" >> "${events_file}"
exec "${real_sha256}" "\$@"
EOF
  else
    write_exec "${SHIM_DIR}/shasum" <<EOF
#!/bin/sh
printf 'CMD shasum %s\n' "\$*" >> "${events_file}"
if [ "\$1" = "-a" ] && [ "\$2" = "256" ]; then
  shift 2
  exec "${real_sha256}" "\$@"
fi
exit 1
EOF
  fi
}

write_default_checksums() {
  local hash=$1
  cat >"${FIXTURE_DIR}/checksums.txt" <<EOF
${hash}  opentendril-linux-amd64.tar.gz
${hash}  opentendril-linux-arm64.tar.gz
${hash}  opentendril-darwin-amd64.tar.gz
${hash}  opentendril-darwin-arm64.tar.gz
EOF
}

setup_default_fixtures() {
  local staging="${ROOT}/staging"
  mkdir -p "${staging}"
  cat >"${staging}/tendril" <<'EOF'
#!/bin/sh
if [ "${1:-}" = --version ]; then
  printf 'tendril %s\n' "${FIXTURE_VERSION:-0.3.13}"
  exit 0
fi
if [ "${1:-}" = remote-git-compat ]; then
  probe=${2:-}
  posture=""
  if [ -f "${probe}/deployment-posture" ]; then
    IFS= read -r posture < "${probe}/deployment-posture" || posture=""
  fi
  cr=$(printf '\r')
  posture=${posture%"$cr"}
  if [ "$posture" = remote-git ] && [ "${TENDRIL_DEPLOYMENT_POSTURE:-}" = remote-git ]; then
    printf '%s\n' 'remote-git-compat: execution-denied git-admitted'
    exit 0
  fi
  exit 1
fi
printf 'tendril-payload\n'
EOF
  cat >"${staging}/tendril-mcp" <<'EOF'
#!/bin/sh
if [ "${1:-}" = --version ]; then
  printf 'tendril-mcp %s\n' "${FIXTURE_VERSION:-0.3.13}"
else
  printf 'mcp-payload\n'
fi
EOF
  chmod 0755 "${staging}/tendril" "${staging}/tendril-mcp"
  tar -C "${staging}" -czf "${FIXTURE_DIR}/bundle.tar.gz" tendril tendril-mcp
  local hash
  hash="$(file_hash "${FIXTURE_DIR}/bundle.tar.gz")"
  for name in \
    opentendril-linux-amd64.tar.gz \
    opentendril-linux-arm64.tar.gz \
    opentendril-darwin-amd64.tar.gz \
    opentendril-darwin-arm64.tar.gz
  do
    cp "${FIXTURE_DIR}/bundle.tar.gz" "${FIXTURE_DIR}/${name}"
  done
  write_default_checksums "${hash}"
}

write_historical_tendril_archive() {
  local staging="${ROOT}/staging"
  local name
  cat >"${staging}/tendril" <<'EOF'
#!/bin/sh
if [ "${1:-}" = --version ]; then
  printf 'tendril %s\n' "${FIXTURE_VERSION:-0.3.13}"
  exit 0
fi
printf 'Unknown command\n' >&2
exit 1
EOF
  chmod 0755 "${staging}/tendril"
  tar -C "${staging}" -czf "${FIXTURE_DIR}/bundle.tar.gz" tendril tendril-mcp
  for name in \
    opentendril-linux-amd64.tar.gz \
    opentendril-linux-arm64.tar.gz \
    opentendril-darwin-amd64.tar.gz \
    opentendril-darwin-arm64.tar.gz
  do
    cp "${FIXTURE_DIR}/bundle.tar.gz" "${FIXTURE_DIR}/${name}"
  done
}

setup_governed_release_fixture() {
  local release_version=$1
  local staging="${ROOT}/greenhouse-staging"
  local platform_hash greenhouse_hash installer_hash upgrade_entrypoint_hash expected_image_version expected_image_revision expected_image_tag
  mkdir -p "${staging}"
  expected_image_version=${FIXTURE_IMAGE_VERSION:-${release_version}}
  expected_image_revision=${FIXTURE_IMAGE_REVISION:-${FIXTURE_REVISION}}
  expected_image_tag=${FIXTURE_IMAGE_TAG:-opentendril-greenhouse:${release_version}}
  printf '%s\n' "${release_version}" >"${ROOT}/state/greenhouse-target-version"
  FIXTURE_CANONICAL_VERSION=${FIXTURE_CANONICAL_VERSION:-${release_version}}
  printf '%s\n' "${FIXTURE_IMAGE_OS}" >"${ROOT}/state/greenhouse-image-os"
  printf '%s\n' "${FIXTURE_IMAGE_ARCH}" >"${ROOT}/state/greenhouse-image-arch"
  printf '%s\n' "${expected_image_version}" >"${ROOT}/state/greenhouse-image-version"
  printf '%s\n' "${expected_image_revision}" >"${ROOT}/state/greenhouse-image-revision"
  printf '%s\n' 'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef' >"${ROOT}/state/greenhouse-daemon-image-id"
  printf '%s\n' "${FIXTURE_CANONICAL_VERSION}" >"${FIXTURE_DIR}/VERSION"
  cat >"${staging}/manifest.json" <<EOF
[{"Config":"greenhouse-config.json","RepoTags":["${expected_image_tag}"],"Layers":["greenhouse-layer/layer.tar"]}]
EOF
  cat >"${staging}/greenhouse-config.json" <<EOF
{"architecture":"${FIXTURE_IMAGE_ARCH}","os":"${FIXTURE_IMAGE_OS}","config":{"Labels":{"org.opencontainers.image.version":"${expected_image_version}","org.opencontainers.image.revision":"${expected_image_revision}"}}}
EOF
  mkdir -p "${staging}/greenhouse-layer"
  : >"${staging}/greenhouse-layer/layer.tar"
  tar -C "${staging}" -czf "${FIXTURE_DIR}/opentendril-greenhouse-linux-amd64.tar.gz" manifest.json greenhouse-config.json greenhouse-layer/layer.tar
  if [ "${FIXTURE_CORRUPT_GREENHOUSE}" -eq 1 ]; then
    printf 'not a gzip archive\n' >"${FIXTURE_DIR}/opentendril-greenhouse-linux-amd64.tar.gz"
  fi
  platform_hash="$(file_hash "${FIXTURE_DIR}/opentendril-linux-amd64.tar.gz")"
  greenhouse_hash="$(file_hash "${FIXTURE_DIR}/opentendril-greenhouse-linux-amd64.tar.gz")"
  if [ "${FIXTURE_BAD_GREENHOUSE_CHECKSUM}" -eq 1 ]; then
    greenhouse_hash=0000000000000000000000000000000000000000000000000000000000000000
  fi
  cp "${installer}" "${FIXTURE_DIR}/install.sh"
  installer_hash="$(file_hash "${FIXTURE_DIR}/install.sh")"
  cp "${repo_root}/scripts/tendril-upgrade.sh" "${FIXTURE_DIR}/tendril-upgrade.sh"
  chmod 0755 "${FIXTURE_DIR}/tendril-upgrade.sh"
  upgrade_entrypoint_hash="$(file_hash "${FIXTURE_DIR}/tendril-upgrade.sh")"
  if [ "${FIXTURE_MISSING_GREENHOUSE_CHECKSUM:-0}" -eq 1 ]; then
    cat >"${FIXTURE_DIR}/checksums.txt" <<EOF
${platform_hash}  opentendril-linux-amd64.tar.gz
${platform_hash}  opentendril-linux-arm64.tar.gz
${platform_hash}  opentendril-darwin-amd64.tar.gz
${platform_hash}  opentendril-darwin-arm64.tar.gz
${upgrade_entrypoint_hash}  tendril-upgrade.sh
${installer_hash}  install.sh
EOF
  else
    cat >"${FIXTURE_DIR}/checksums.txt" <<EOF
${platform_hash}  opentendril-linux-amd64.tar.gz
${platform_hash}  opentendril-linux-arm64.tar.gz
${platform_hash}  opentendril-darwin-amd64.tar.gz
${platform_hash}  opentendril-darwin-arm64.tar.gz
${greenhouse_hash}  opentendril-greenhouse-linux-amd64.tar.gz
${upgrade_entrypoint_hash}  tendril-upgrade.sh
${installer_hash}  install.sh
EOF
  fi
  if [ "${FIXTURE_PRESERVE_CHECKSUMS}" -eq 1 ]; then
    cp "${ROOT}/custom-checksums.txt" "${FIXTURE_DIR}/checksums.txt"
  fi
  if [ "${FIXTURE_MISSING_GREENHOUSE}" -eq 1 ]; then
    rm -f "${FIXTURE_DIR}/opentendril-greenhouse-linux-amd64.tar.gz"
  fi
}

new_case() {
  ROOT="$(mktemp -d "${tmp_root}/case.XXXXXX")"
  HOME_DIR="${ROOT}/home"
  TMP_DIR="${ROOT}/tmp"
  SHIM_DIR="${ROOT}/shim"
  FIXTURE_DIR="${ROOT}/fixtures"
  stdout_file="${ROOT}/stdout"
  stderr_file="${ROOT}/stderr"
  events_file="${ROOT}/events"
  mkdir -p "${HOME_DIR}" "${TMP_DIR}" "${SHIM_DIR}" "${FIXTURE_DIR}"
  chmod 0700 "${TMP_DIR}"
  : >"${events_file}"
  printf 'SENTINEL-BASHRC\n' >"${HOME_DIR}/.bashrc"
  UNAME_S=Linux
  UNAME_M=x86_64
  WSL_DISTRO=""
  PIN_VERSION=""
  CHECKSUM_TOOL=sha256sum
  FIXTURE_OLD_VERSION=0.3.12
  FIXTURE_IMAGE_VERSION=""
  FIXTURE_IMAGE_REVISION=""
  FIXTURE_IMAGE_ARCH=amd64
  FIXTURE_IMAGE_OS=linux
  FIXTURE_IMAGE_TAG=""
  FIXTURE_CANONICAL_VERSION=""
  FIXTURE_MISSING_GREENHOUSE=0
  FIXTURE_BAD_GREENHOUSE_CHECKSUM=0
  FIXTURE_CORRUPT_GREENHOUSE=0
  FIXTURE_PRESERVE_CHECKSUMS=0
  FIXTURE_MISSING_GREENHOUSE_CHECKSUM=0
  FIXTURE_HISTORICAL_TENDRIL=0
  setup_default_fixtures
}

run_installer() {
  local stdin_mode=0
  local extra_path=""
  local installer_file="${installer}"
  local cwd="${ROOT}"
  local fixture_version="${PIN_VERSION#v}"
  local scan_arg scan_value
  local scan_args=("$@")
  local scan_index
  for ((scan_index = 0; scan_index < ${#scan_args[@]}; scan_index++)); do
    scan_arg="${scan_args[scan_index]}"
    case "${scan_arg}" in
      --version=*)
        fixture_version="${scan_arg#--version=}"
        ;;
      --version)
        if [ $((scan_index + 1)) -lt ${#scan_args[@]} ]; then
          scan_value="${scan_args[scan_index + 1]}"
          fixture_version="${scan_value#v}"
          scan_index=$((scan_index + 1))
        fi
        ;;
    esac
  done
  if [ -z "${fixture_version}" ]; then
    fixture_version=0.3.13
  fi
  if [ -f "${ROOT}/fail-version" ]; then
    fixture_version=9.9.9
  fi
  while [ $# -gt 0 ]; do
    case "$1" in
      --stdin)
        stdin_mode=1
        shift
        ;;
      --path)
        extra_path=$2
        shift 2
        ;;
      --installer)
        installer_file=$2
        shift 2
        ;;
      --cwd)
        cwd=$2
        shift 2
        ;;
      --)
        shift
        break
        ;;
      *)
        break
        ;;
    esac
  done

  setup_shims

  local env_args=(
    env -i
    HOME="${HOME_DIR}"
    PATH="${SHIM_DIR}${extra_path:+:${extra_path}}"
    TMPDIR="${TMP_DIR}"
    LC_ALL=C
    FIXTURE_VERSION="${fixture_version}"
    UNAME_S="${UNAME_S}"
    UNAME_M="${UNAME_M}"
  )
  if [ -n "${WSL_DISTRO}" ]; then
    env_args+=(WSL_DISTRO_NAME="${WSL_DISTRO}")
  fi
  if [ -n "${PIN_VERSION}" ]; then
    env_args+=(OPENTENDRIL_VERSION="${PIN_VERSION}")
  fi

  set +e
  if [ "${stdin_mode}" -eq 1 ]; then
    (
      cd "${cwd}" || exit 1
      "${env_args[@]}" /bin/sh -s -- "$@" <"${installer_file}"
    ) >"${stdout_file}" 2>"${stderr_file}"
  else
    (
      cd "${cwd}" || exit 1
      "${env_args[@]}" /bin/sh "${installer_file}" "$@"
    ) >"${stdout_file}" 2>"${stderr_file}"
  fi
  status=$?
  set -e
}

dest_path() {
  printf '%s' "${HOME_DIR}/.local/bin/tendril"
}

events_match() {
  grep -Eq "$1" "${events_file}"
}

assert_no_machine_mutation() {
  local name=$1
  if [ -f "${HOME_DIR}/.bashrc" ] && [ "$(cat "${HOME_DIR}/.bashrc")" != "SENTINEL-BASHRC" ]; then
    fail "${name}: mutated .bashrc"
  fi
  if [ -e "${HOME_DIR}/.zshrc" ]; then
    fail "${name}: created .zshrc"
  fi
  if [ -e "${HOME_DIR}/.tendril" ]; then
    fail "${name}: created .tendril"
  fi
  leftover="$(find "${TMP_DIR}" -mindepth 1 -maxdepth 1 -name 'opentendril-install.*' 2>/dev/null || true)"
  if [ -n "${leftover}" ]; then
    fail "${name}: leftover temporary directory: ${leftover}"
  fi
}

assert_success_local() {
  local name=$1
  local archive=$2
  local dest
  dest="$(dest_path)"
  if [ "${status}" -ne 0 ]; then
    fail "${name}" "exit ${status}; stderr=$(tr '\n' ' ' <"${stderr_file}")"
    return
  fi
  if ! events_match "CMD curl https://github.com/opentendril/opentendril/releases/.*/${archive}"; then
    fail "${name}: did not download ${archive}" "events=$(tr '\n' ' ' <"${events_file}")"
    return
  fi
  if events_match 'tendril-mcp'; then
    fail "${name}: events mention tendril-mcp" "events=$(tr '\n' ' ' <"${events_file}")"
    return
  fi
  if ! events_match 'CMD tar .*-xzf .* tendril$'; then
    fail "${name}: tar did not extract only tendril" "events=$(tr '\n' ' ' <"${events_file}")"
    return
  fi
  if [ ! -f "${dest}" ]; then
    fail "${name}: missing ${dest}"
    return
  fi
  if [ -e "${HOME_DIR}/.local/bin/tendril-mcp" ]; then
    fail "${name}: tendril-mcp was installed"
    return
  fi
  if ! "${dest}" --version | grep -Eq '^tendril [0-9]+\.[0-9]+\.[0-9]+$'; then
    fail "${name}: installed bytes are not the tendril member"
    return
  fi
  if ! grep -q "Installed: ${dest}" "${stdout_file}"; then
    fail "${name}: success output missing installed path" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
    return
  fi
  if ! grep -q 'LOCAL / SINGLE-PRINCIPAL' "${stdout_file}"; then
    fail "${name}: success output missing LOCAL / SINGLE-PRINCIPAL"
    return
  fi
  if ! grep -q 'does NOT establish the governed P1-P5 boundary' "${stdout_file}"; then
    fail "${name}: success output missing P1-P5 disclaimer"
    return
  fi
  if ! grep -q 'tendril hardiness' "${stdout_file}"; then
    fail "${name}: success output missing tendril hardiness"
    return
  fi
  if ! grep -q 'tendril init' "${stdout_file}"; then
    fail "${name}: success output missing tendril init"
    return
  fi
  if ! grep -Fq 'https://github.com/opentendril/opentendril/blob/main/docs/GUIDE-INSTALL.md' "${stdout_file}"; then
    fail "${name}: success output missing public GUIDE-INSTALL.md URL" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
    return
  fi
  if ! grep -Fq 'https://github.com/opentendril/opentendril/blob/main/docs/GUIDE-QUICKSTART.md' "${stdout_file}"; then
    fail "${name}: success output missing public GUIDE-QUICKSTART.md URL" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
    return
  fi
  if grep -qi 'this is a governed' "${stdout_file}"; then
    fail "${name}: described local install as governed"
    return
  fi
  assert_no_machine_mutation "${name}"
  pass "${name}"
}

assert_failure_no_extract() {
  local name=$1
  local dest
  dest="$(dest_path)"
  if [ "${status}" -eq 0 ]; then
    fail "${name}: expected failure" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
    return
  fi
  if events_match '^CMD tar '; then
    fail "${name}: tar was invoked after failure" "events=$(tr '\n' ' ' <"${events_file}")"
    return
  fi
  if events_match '^CMD install '; then
    fail "${name}: install was invoked after failure" "events=$(tr '\n' ' ' <"${events_file}")"
    return
  fi
  if events_match '^CMD cp '; then
    fail "${name}: cp was invoked after failure" "events=$(tr '\n' ' ' <"${events_file}")"
    return
  fi
  if [ -e "${dest}" ]; then
    fail "${name}: destination was created: ${dest}"
    return
  fi
  if [ -e "${HOME_DIR}/.local/bin/tendril-mcp" ]; then
    fail "${name}: tendril-mcp was installed"
    return
  fi
  assert_no_machine_mutation "${name}"
  pass "${name}"
}

sha_before_tar() {
  local name=$1
  local sha_line tar_line
  sha_line="$(grep -n -E '^CMD (sha256sum|shasum) ' "${events_file}" | head -n1 | cut -d: -f1 || true)"
  tar_line="$(grep -n -E '^CMD tar ' "${events_file}" | head -n1 | cut -d: -f1 || true)"
  install_line="$(grep -n -E '^CMD (install|cp) ' "${events_file}" | head -n1 | cut -d: -f1 || true)"
  if [ -z "${sha_line}" ] || [ -z "${tar_line}" ] || [ -z "${install_line}" ]; then
    fail "${name}: missing sha/tar/install events" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if [ "${sha_line}" -ge "${tar_line}" ]; then
    fail "${name}: verification did not occur before tar" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if [ "${sha_line}" -ge "${install_line}" ] || [ "${tar_line}" -ge "${install_line}" ]; then
    fail "${name}: verification/extract did not occur before install/copy" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  pass "${name}"
  return 0
}

# --- cases ------------------------------------------------------------------

new_case
run_installer
if sha_before_tar "linux amd64 verifies before tar and install"; then
  assert_success_local "linux amd64 selects opentendril-linux-amd64.tar.gz" "opentendril-linux-amd64.tar.gz"
fi
if [ "${status}" -eq 0 ] && [ "$(dest_path)" = "${HOME_DIR}/.local/bin/tendril" ]; then
  pass "destination defaults to ~/.local/bin/tendril"
else
  fail "destination defaults to ~/.local/bin/tendril" "dest=$(dest_path) status=${status}"
fi
if [ "${status}" -eq 0 ] && grep -F "export PATH=\"${HOME_DIR}/.local/bin:\$PATH\"" "${stdout_file}" >/dev/null; then
  pass "PATH-missing diagnostic is actionable"
else
  fail "PATH-missing diagnostic is actionable" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
fi
if [ "${status}" -eq 0 ] && [ ! -e "${HOME_DIR}/.local/bin/tendril-mcp" ]; then
  pass "tendril-mcp is never installed"
else
  fail "tendril-mcp is never installed"
fi
if [ "${status}" -eq 0 ] && "$(dest_path)" --version | grep -Eq '^tendril [0-9]+\.[0-9]+\.[0-9]+$'; then
  pass "success installs only tendril"
else
  fail "success installs only tendril"
fi

new_case
UNAME_S=Linux
UNAME_M=aarch64
run_installer
assert_success_local "linux arm64 selects opentendril-linux-arm64.tar.gz" "opentendril-linux-arm64.tar.gz"

new_case
UNAME_S=Darwin
UNAME_M=x86_64
run_installer
assert_success_local "darwin amd64 selects opentendril-darwin-amd64.tar.gz" "opentendril-darwin-amd64.tar.gz"

new_case
UNAME_S=Darwin
UNAME_M=arm64
run_installer
assert_success_local "darwin arm64 selects opentendril-darwin-arm64.tar.gz" "opentendril-darwin-arm64.tar.gz"

new_case
UNAME_S=Linux
UNAME_M=x86_64
WSL_DISTRO=Ubuntu
run_installer
assert_success_local "WSL classifies as Linux local" "opentendril-linux-amd64.tar.gz"
if grep -q 'WSL follows the Linux LOCAL path' "${stdout_file}"; then
  pass "WSL message names the Linux LOCAL path"
else
  fail "WSL message names the Linux LOCAL path" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
fi

new_case
UNAME_S=FreeBSD
UNAME_M=amd64
run_installer
assert_failure_no_extract "unsupported OS fails"
if grep -q 'unsupported operating system: FreeBSD' "${stderr_file}"; then
  pass "unsupported OS names the rejected system"
else
  fail "unsupported OS names the rejected system" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi
if events_match '^CMD curl '; then
  fail "unsupported OS must not download"
fi

new_case
UNAME_S=Linux
UNAME_M=ppc64le
run_installer
assert_failure_no_extract "unsupported architecture fails"
if grep -q 'unsupported architecture: ppc64le' "${stderr_file}"; then
  pass "unsupported architecture names the rejected arch"
else
  fail "unsupported architecture names the rejected arch" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi
if events_match '^CMD curl '; then
  fail "unsupported architecture must not download"
fi

new_case
hash="$(file_hash "${FIXTURE_DIR}/bundle.tar.gz")"
cat >"${FIXTURE_DIR}/checksums.txt" <<EOF
${hash}  opentendril-linux-arm64.tar.gz
${hash}  opentendril-darwin-amd64.tar.gz
${hash}  opentendril-darwin-arm64.tar.gz
EOF
run_installer
assert_failure_no_extract "missing checksum entry fails"
if grep -q 'no entry for opentendril-linux-amd64.tar.gz' "${stderr_file}"; then
  pass "missing checksum names the archive"
else
  fail "missing checksum names the archive" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_case
hash="$(file_hash "${FIXTURE_DIR}/bundle.tar.gz")"
cat >"${FIXTURE_DIR}/checksums.txt" <<EOF
${hash}  opentendril-linux-amd64.tar.gz
${hash}  opentendril-linux-amd64.tar.gz
${hash}  opentendril-linux-arm64.tar.gz
EOF
run_installer
assert_failure_no_extract "duplicate checksum entry fails"
if grep -q '2 entries for opentendril-linux-amd64.tar.gz' "${stderr_file}"; then
  pass "duplicate checksum names the count"
else
  fail "duplicate checksum names the count" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_case
hash="$(file_hash "${FIXTURE_DIR}/bundle.tar.gz")"
cat >"${FIXTURE_DIR}/checksums.txt" <<EOF
0000000000000000000000000000000000000000000000000000000000000000  opentendril-linux-amd64.tar.gz
${hash}  opentendril-linux-arm64.tar.gz
EOF
run_installer
assert_failure_no_extract "checksum mismatch/corrupt archive fails"
if grep -q 'SHA-256 mismatch' "${stderr_file}"; then
  pass "checksum mismatch is fail-closed"
else
  fail "checksum mismatch is fail-closed" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_case
hash="$(file_hash "${FIXTURE_DIR}/bundle.tar.gz")"
write_default_checksums "${hash}"
printf '\0' >>"${FIXTURE_DIR}/opentendril-linux-amd64.tar.gz"
run_installer
assert_failure_no_extract "corrupted archive fails before tar and install"
if [ ! -e "$(dest_path)" ]; then
  pass "corrupted archive created no tendril destination"
else
  fail "corrupted archive created no tendril destination"
fi

new_case
: >"${ROOT}/fail-archive-download"
run_installer
assert_failure_no_extract "failed archive download fails"
if events_match 'CMD curl .*/checksums.txt'; then
  pass "failed archive download still fetched checksums first"
else
  fail "failed archive download still fetched checksums first" "events=$(tr '\n' ' ' <"${events_file}")"
fi

new_case
: >"${ROOT}/fail-checksums-download"
run_installer
assert_failure_no_extract "failed checksum download fails"
if events_match 'CMD curl .*/opentendril-linux-amd64.tar.gz'; then
  fail "failed checksum download must not fetch the archive"
fi

new_case
run_installer --version v0.3.0
if [ "${status}" -eq 0 ] && events_match 'CMD curl https://github.com/opentendril/opentendril/releases/download/v0.3.0/opentendril-linux-amd64.tar.gz'; then
  if events_match '/releases/latest/'; then
    fail "explicit version pin selects that release rather than latest" "events=$(tr '\n' ' ' <"${events_file}")"
  else
    pass "explicit version pin selects that release rather than latest"
  fi
else
  fail "explicit version pin selects that release rather than latest" "status=${status} events=$(tr '\n' ' ' <"${events_file}") stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_case
touch "${ROOT}/fail-version"
run_installer --version v0.3.0
if [ "${status}" -ne 0 ] && grep -q "reports 'tendril 9.9.9', expected 'tendril 0.3.0'" "${stderr_file}"; then
  if [ -e "$(dest_path)" ]; then
    fail "mismatched staged binary version is not installed"
  else
    pass "mismatched staged binary version fails closed"
  fi
else
  fail "mismatched staged binary version fails closed" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_case
PIN_VERSION=0.3.1
run_installer
if [ "${status}" -eq 0 ] && events_match 'CMD curl https://github.com/opentendril/opentendril/releases/download/v0.3.1/checksums.txt'; then
  pass "OPENTENDRIL_VERSION pins the release tag"
else
  fail "OPENTENDRIL_VERSION pins the release tag" "status=${status} events=$(tr '\n' ' ' <"${events_file}")"
fi

new_case
PIN_VERSION=v9.9.9
run_installer --version v0.3.0
if [ "${status}" -eq 0 ] && events_match '/releases/download/v0.3.0/'; then
  if events_match '/releases/download/v9.9.9/'; then
    fail "CLI --version overrides OPENTENDRIL_VERSION"
  else
    pass "CLI --version overrides OPENTENDRIL_VERSION"
  fi
else
  fail "CLI --version overrides OPENTENDRIL_VERSION" "status=${status} events=$(tr '\n' ' ' <"${events_file}")"
fi

new_case
run_installer
if [ "${status}" -eq 0 ] && events_match '/releases/latest/download/opentendril-linux-amd64.tar.gz'; then
  pass "unpinned install uses latest GitHub Release"
else
  fail "unpinned install uses latest GitHub Release" "status=${status} events=$(tr '\n' ' ' <"${events_file}")"
fi

new_case
decoy="${ROOT}/decoy"
mkdir -p "${decoy}"
printf 'exit 99\n' >"${decoy}/install.sh"
chmod +x "${decoy}/install.sh"
copied="${ROOT}/not-the-installer-name"
cp "${installer}" "${copied}"
run_installer --stdin --cwd "${decoy}" --installer "${copied}"
if [ "${status}" -eq 0 ] && [ -f "$(dest_path)" ]; then
  if grep -q 'LOCAL / SINGLE-PRINCIPAL' "${stdout_file}"; then
    pass "stdin execution semantics do not depend on installer filename"
  else
    fail "stdin execution semantics do not depend on installer filename" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
  fi
else
  fail "stdin execution semantics do not depend on installer filename" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_case
CHECKSUM_TOOL=shasum
UNAME_S=Darwin
UNAME_M=arm64
run_installer
if [ "${status}" -eq 0 ] && events_match '^CMD shasum '; then
  if events_match '^CMD sha256sum '; then
    fail "darwin checksum uses shasum when sha256sum is absent"
  else
    assert_success_local "darwin checksum uses shasum -a 256" "opentendril-darwin-arm64.tar.gz"
  fi
else
  fail "darwin checksum uses shasum when sha256sum is absent" "status=${status} events=$(tr '\n' ' ' <"${events_file}") stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_case
run_installer --path "${HOME_DIR}/.local/bin"
if [ "${status}" -eq 0 ] && ! grep -q 'is not on PATH' "${stdout_file}"; then
  pass "PATH-present omits the missing-PATH diagnostic"
else
  fail "PATH-present omits the missing-PATH diagnostic" "status=${status} stdout=$(tr '\n' ' ' <"${stdout_file}")"
fi

new_case
run_installer --governed
assert_failure_no_extract "--governed requires root"
if grep -q 'requires root' "${stderr_file}"; then
  pass "--governed without root names the uid 0 requirement"
else
  fail "--governed without root names the uid 0 requirement" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi
if events_match '^CMD (apt-get |adduser |usermod |loginctl |systemctl )'; then
  fail "--governed without root must not mutate the host" "events=$(tr '\n' ' ' <"${events_file}")"
fi

new_case
run_installer --governed --governed-upgrade --pollinator-user alice
assert_failure_no_extract "--governed and --governed-upgrade are mutually exclusive"
if grep -q 'mutually exclusive' "${stderr_file}"; then
  pass "--governed and --governed-upgrade are mutually exclusive"
else
  fail "--governed and --governed-upgrade are mutually exclusive" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

# --- governed helpers -------------------------------------------------------

HOSTFS=""
GOVERNED_SUDO_USER=""

write_os_release() {
  local id=$1
  local version=$2
  local version_codename=${3-}
  local ubuntu_spec=${4-__unset__}

  # Two arguments keep existing fixtures on the release map: 24.04 is noble
  # and 26.04 is resolute, written to both codename fields. A third argument
  # sets both fields to that codename. "none" omits a field. A fourth
  # argument sets UBUNTU_CODENAME independently so a mismatch can be exact.
  if [ "$#" -lt 3 ]; then
    case "${id}:${version}" in
      ubuntu:24.04) version_codename=noble ;;
      ubuntu:26.04) version_codename=resolute ;;
      *) version_codename= ;;
    esac
    ubuntu_spec=${version_codename}
  elif [ "${version_codename}" = none ]; then
    version_codename=
    if [ "${ubuntu_spec}" = __unset__ ]; then
      ubuntu_spec=none
    fi
  elif [ "${ubuntu_spec}" = __unset__ ]; then
    ubuntu_spec=${version_codename}
  fi

  local ubuntu_codename=
  if [ "${ubuntu_spec}" != none ]; then
    ubuntu_codename=${ubuntu_spec}
  fi

  mkdir -p "${HOSTFS}/etc"
  {
    printf 'PRETTY_NAME="%s %s"\n' "${id}" "${version}"
    printf 'NAME="%s"\n' "${id}"
    printf 'ID=%s\n' "${id}"
    printf 'VERSION_ID="%s"\n' "${version}"
    if [ -n "${version_codename}" ]; then
      printf 'VERSION_CODENAME=%s\n' "${version_codename}"
    fi
    if [ -n "${ubuntu_codename}" ]; then
      printf 'UBUNTU_CODENAME=%s\n' "${ubuntu_codename}"
    fi
  } >"${HOSTFS}/etc/os-release"
}

assert_docker_suite() {
  local name=$1
  local suite=$2
  local sources="${HOSTFS}/etc/apt/sources.list.d/docker.sources"
  if [ -f "${sources}" ] \
    && [ "$(grep -c '^Suites:' "${sources}")" -eq 1 ] \
    && grep -q "^Suites: ${suite}$" "${sources}"; then
    pass "${name}"
    return 0
  fi
  fail "${name}" "sources=$(tr '\n' ' ' <"${sources}" 2>/dev/null || echo missing)"
  return 1
}

setup_governed_host() {
  HOSTFS="${ROOT}/hostfs"
  mkdir -p \
    "${HOSTFS}/etc/apt/keyrings" \
    "${HOSTFS}/etc/apt/sources.list.d" \
    "${HOSTFS}/usr/local/sbin" \
    "${HOSTFS}/etc/systemd/system" \
    "${HOSTFS}/etc/sudoers.d" \
    "${HOSTFS}/home/alice" \
    "${HOSTFS}/root" \
    "${HOSTFS}/run/user" \
    "${HOSTFS}/var/lib" \
    "${HOSTFS}/proc/sys/kernel" \
    "${HOSTFS}/sys/module/nf_tables" \
    "${HOSTFS}/lib/modules/6.8.0-generic" \
    "${ROOT}/state/pkg" \
    "${ROOT}/state/active" \
    "${ROOT}/state/enabled" \
    "${ROOT}/state/masked" \
    "${ROOT}/meta/owners"
  chmod 0755 "${HOSTFS}/usr" "${HOSTFS}/usr/local" "${HOSTFS}/usr/local/sbin"
  chmod 0755 "${HOSTFS}/var" "${HOSTFS}/var/lib" "${HOSTFS}/run"
  printf '0\n' >"${ROOT}/euid"
  printf '6.8.0-generic\n' >"${HOSTFS}/proc/sys/kernel/osrelease"
  printf 'nf_tables 217088 0 - Live 0x0000000000000000\n' >"${HOSTFS}/proc/modules"
  : >"${HOSTFS}/lib/modules/6.8.0-generic/modules.builtin"
  write_os_release ubuntu 24.04
  cat >"${HOSTFS}/etc/passwd" <<'EOF'
root:x:0:0:root:/root:/bin/bash
alice:x:1000:1000:Alice:/home/alice:/bin/bash
EOF
  cat >"${HOSTFS}/etc/shadow" <<'EOF'
root:*:19600:0:99999:7:::
alice:!:19600:0:99999:7:::
EOF
  cat >"${HOSTFS}/etc/group" <<'EOF'
root:x:0:
alice:x:1000:
EOF
  rm -f "${HOSTFS}/etc/sudoers"
  cat >"${HOSTFS}/etc/sudoers" <<'EOF'
Defaults env_reset
root ALL=(ALL:ALL) ALL
#includedir /etc/sudoers.d
EOF
  chmod 0440 "${HOSTFS}/etc/sudoers"
  cat >"${HOSTFS}/etc/subuid" <<'EOF'
alice:100000:65536
EOF
  cat >"${HOSTFS}/etc/subgid" <<'EOF'
alice:100000:65536
EOF
  mkdir -p "${ROOT}/meta/owners"
  printf 'alice\n' >"${ROOT}/meta/owners/%home%alice"
  printf 'dummy-docker-gpg\n' >"${FIXTURE_DIR}/docker-gpg"
  cat >"${ROOT}/state/sudo-l" <<'EOF'
User alice may run the following commands on this host:
    (ALL : ALL) ALL
EOF
  GOVERNED_SUDO_USER=""
}

new_governed_case() {
  new_case
  setup_governed_host
}

setup_governed_shims() {
  local real_stat real_mkdir real_chmod real_rm real_cat real_install real_cp real_touch real_cmp real_ls real_mv real_python real_sleep real_readlink
  setup_shims
  real_stat="$(type -P stat)"
  real_mkdir="$(type -P mkdir)"
  real_chmod="$(type -P chmod)"
  real_rm="$(type -P rm)"
  real_cat="$(type -P cat)"
  real_install="$(type -P install)"
  real_cp="$(type -P cp)"
  real_touch="$(type -P touch)"
  real_cmp="$(type -P cmp)"
  real_ls="$(type -P ls)"
  real_mv="$(type -P mv)"
  real_python="$(type -P python3)"
  real_sleep="$(type -P sleep)"
  real_readlink="$(type -P readlink)"
  ln -sf "$(type -P mkfifo)" "${SHIM_DIR}/mkfifo"
  ln -sf "$(type -P true)" "${SHIM_DIR}/true"
  ln -sf "$(type -P false)" "${SHIM_DIR}/false"

  cat >"${SHIM_DIR}/hostpath.lib" <<EOF
ROOT="${ROOT}"
HOSTFS="${HOSTFS}"
EVENTS="${events_file}"
hostpath() {
  p=\$1
  case "\$p" in
    /usr/*|/etc/*|/home/*|/run/*|/var/*|/proc/sys/kernel/osrelease|/proc/modules|/sys/module/*|/lib/modules/*)
      printf '%s%s' "${HOSTFS}" "\$p"
      ;;
    *)
      printf '%s' "\$p"
      ;;
  esac
}
owner_key() {
  printf '%s' "\$1" | tr '/' '%'
}
set_owner() {
  p=\$1
  u=\$2
  ${real_mkdir} -p "${ROOT}/meta/owners"
  printf '%s\\n' "\$u" > "${ROOT}/meta/owners/\$(owner_key "\$p")"
}
get_owner() {
  p=\$1
  f="${ROOT}/meta/owners/\$(owner_key "\$p")"
  if [ -f "\$f" ]; then
    ${real_cat} "\$f"
  else
    printf 'root\\n'
  fi
}
set_group() {
  p=\$1
  g=\$2
  ${real_mkdir} -p "${ROOT}/meta/groups"
  printf '%s\\n' "\$g" > "${ROOT}/meta/groups/\$(owner_key "\$p")"
}
get_group() {
  p=\$1
  f="${ROOT}/meta/groups/\$(owner_key "\$p")"
  if [ -f "\$f" ]; then
    ${real_cat} "\$f"
  else
    get_owner "\$p"
  fi
}
logcmd() {
  printf 'CMD %s\\n' "\$*" >> "${events_file}"
}
EOF
  chmod 0644 "${SHIM_DIR}/hostpath.lib"

  write_exec "${SHIM_DIR}/uname" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
case "\$1" in
  -s) printf '%s\\n' "${UNAME_S:-Linux}" ;;
  -m) printf '%s\\n' "${UNAME_M:-x86_64}" ;;
  -r) ${real_cat} "${HOSTFS}/proc/sys/kernel/osrelease" ;;
  *) printf '%s\\n' "${UNAME_S:-Linux}" ;;
esac
EOF

  write_exec "${SHIM_DIR}/id" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd id "\$*"
uid_only=0
groups=0
gid_name=0
user=""
for a in "\$@"; do
  case "\$a" in
    -u) uid_only=1 ;;
    -Gn) groups=1 ;;
    -gn) gid_name=1 ;;
    -G) groups=1 ;;
    -g) gid_name=1 ;;
    -n) ;;
    -*) ;;
    *) user=\$a ;;
  esac
done
if [ "\$uid_only" -eq 1 ]; then
  if [ -z "\$user" ]; then
    ${real_cat} "${ROOT}/euid"
    exit 0
  fi
  line=\$(grep "^\$user:" "${HOSTFS}/etc/passwd") || exit 1
  IFS=: read -r _n _x uid _rest <<LINE
\$line
LINE
  printf '%s\\n' "\$uid"
  exit 0
fi
if [ "\$groups" -eq 1 ]; then
  if [ -f "${ROOT}/state/groups-\$user" ]; then
    ${real_cat} "${ROOT}/state/groups-\$user"
    exit 0
  fi
  printf '%s\\n' "\$user"
  exit 0
fi
if [ "\$gid_name" -eq 1 ]; then
  printf '%s\\n' "\$user"
  exit 0
fi
exit 0
EOF

  write_exec "${SHIM_DIR}/getent" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd getent "\$*"
db=\$1
key=\$2
case "\$db" in
  passwd)
    grep "^\$key:" "${HOSTFS}/etc/passwd" && exit 0
    exit 2
    ;;
  shadow)
    grep "^\$key:" "${HOSTFS}/etc/shadow" && exit 0
    exit 2
    ;;
  *)
    exit 1
    ;;
esac
EOF

  write_exec "${SHIM_DIR}/cmp" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd cmp "\$*"
if [ "\$1" = -s ] && [ "\$3" = /proc/1234/exe ]; then
  left=\$(hostpath "\$2")
  if [ -f "${ROOT}/state/wrong-running-executable" ]; then
    exec ${real_cmp} -s "\$left" "${ROOT}/wrong-tendril"
  fi
  exec ${real_cmp} -s "\$left" "\$(hostpath /home/tendril/.local/bin/tendril)"
fi
args=""
for a in "\$@"; do
  case "\$a" in
    -) args="\$args -" ;;
    -*) args="\$args \$a" ;;
    *) args="\$args \$(hostpath "\$a")" ;;
  esac
done
# shellcheck disable=SC2086
exec ${real_cmp} \$args
EOF

  write_exec "${SHIM_DIR}/ls" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd ls "\$*"
args=""
for a in "\$@"; do
  case "\$a" in
    -*) args="\$args \$a" ;;
    *) args="\$args \$(hostpath "\$a")" ;;
  esac
done
# shellcheck disable=SC2086
exec ${real_ls} \$args
EOF
  write_exec "${SHIM_DIR}/cat" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
if [ \$# -eq 0 ]; then
  exec ${real_cat}
fi
logcmd cat "\$*"
for a in "\$@"; do
  ${real_cat} "\$(hostpath "\$a")" || exit 1
done
EOF

  write_exec "${SHIM_DIR}/stat" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd stat "\$*"
fmt=""
if [ "\$1" = "-c" ]; then
  fmt=\$2
  shift 2
fi
path=\$1
rpath=\$(hostpath "\$path")
if [ -n "\$fmt" ]; then
  case "\$fmt" in
    %U:%G)
      printf '%s:%s\n' "\$(get_owner "\$path")" "\$(get_group "\$path")"
      ;;
    %U:%G:%a)
      printf '%s:%s:%s\n' "\$(get_owner "\$path")" "\$(get_group "\$path")" "\$(${real_stat} -c '%a' "\$rpath")"
      ;;
    %F)
      if [ -d "\$rpath" ]; then
        printf 'directory\\n'
      elif [ -f "\$rpath" ]; then
        printf 'regular file\\n'
      elif [ -S "\$rpath" ]; then
        printf 'socket\\n'
      else
        exec ${real_stat} -c '%F' "\$rpath"
      fi
      ;;
    %U)
      get_owner "\$path"
      ;;
    %G)
      get_group "\$path"
      ;;
    %a)
      ${real_stat} -c '%a' "\$rpath"
      ;;
    *)
      exec ${real_stat} -c "\$fmt" "\$rpath"
      ;;
  esac
  exit 0
fi
exec ${real_stat} "\$rpath"
EOF

  write_exec "${SHIM_DIR}/mkdir" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd mkdir "\$*"
args=""
for a in "\$@"; do
  case "\$a" in
    -*) args="\$args \$a" ;;
    *) args="\$args \$(hostpath "\$a")" ;;
  esac
done
# shellcheck disable=SC2086
exec ${real_mkdir} \$args
EOF

  write_exec "${SHIM_DIR}/chmod" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd chmod "\$*"
mode=""
targets=""
for a in "\$@"; do
  case "\$a" in
    -*) ;;
    *)
      if [ -z "\$mode" ]; then
        mode=\$a
      else
        targets="\$targets \$(hostpath "\$a")"
      fi
      ;;
  esac
done
# shellcheck disable=SC2086
exec ${real_chmod} "\$mode" \$targets
EOF

  write_exec "${SHIM_DIR}/rm" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd rm "\$*"
args=""
for a in "\$@"; do
  case "\$a" in
    -*) args="\$args \$a" ;;
    *) args="\$args \$(hostpath "\$a")" ;;
  esac
done
# shellcheck disable=SC2086
exec ${real_rm} \$args
EOF

  write_exec "${SHIM_DIR}/cp" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
INSTALLER_SOURCE="${installer}"
logcmd cp "\$*"
first_file=""
for a in "\$@"; do
  case "\$a" in
    -*) ;;
    *)
      if [ -z "\$first_file" ]; then
        first_file=\$a
      fi
      ;;
  esac
done
if [ -f "${ROOT}/state/fail-rollback-cp" ]; then
  case "\$first_file" in
    */rollback/*)
      printf 'cp shim: simulated rollback copy failure\\n' >&2
      exit 1
      ;;
  esac
fi
args=""
for a in "\$@"; do
  case "\$a" in
    -*) args="\$args \$a" ;;
    *)
      if [ "\$a" = "\$INSTALLER_SOURCE" ]; then
        args="\$args \$a"
      else
        args="\$args \$(hostpath "\$a")"
      fi
      ;;
  esac
done
# shellcheck disable=SC2086
exec ${real_cp} \$args
EOF

  write_exec "${SHIM_DIR}/install" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd install "\$*"
directory=0
mode=0755
owner=""
group=""
while [ \$# -gt 0 ]; do
  case "\$1" in
    -d) directory=1; shift ;;
    -m) mode=\$2; shift 2 ;;
    -o) owner=\$2; shift 2 ;;
    -g) group=\$2; shift 2 ;;
    -*) shift ;;
    *) break ;;
  esac
done
if [ "\$directory" -eq 1 ]; then
  for dest in "\$@"; do
    rdest=\$(hostpath "\$dest")
    ${real_mkdir} -p "\$rdest"
    ${real_chmod} "\$mode" "\$rdest" || true
    if [ -n "\$owner" ]; then
      set_owner "\$dest" "\$owner"
    fi
    if [ -n "\$group" ]; then
      set_group "\$dest" "\$group"
    fi
  done
  exit 0
fi
if [ \$# -lt 2 ]; then
  exit 1
fi
src=\$1
dest=\$2
if [ -f "${ROOT}/state/fail-install-unit" ] && [ "\$dest" = "/usr/local/lib/systemd/system/tendril.service" ]; then
  printf 'install shim: simulated unit install failure\\n' >&2
  exit 1
fi
if [ -f "${ROOT}/state/fail-install-tendril" ] && [ "\$dest" = "/home/tendril/.local/bin/tendril" ]; then
  printf 'install shim: simulated Stem binary install failure\\n' >&2
  exit 1
fi
if [ -f "${ROOT}/state/fail-install-mcp" ]; then
  case "\$dest" in
    */tendril-mcp)
      printf 'install shim: simulated MCP install failure\\n' >&2
      exit 1
      ;;
  esac
fi
if [ -f "${ROOT}/state/wrong-installed-executable" ] && [ "\$dest" = "/home/tendril/.local/bin/tendril" ]; then
  src="${ROOT}/wrong-tendril"
fi
rdest=\$(hostpath "\$dest")
parent=\${rdest%/*}
${real_mkdir} -p "\$parent"
${real_install} -m "\$mode" "\$src" "\$rdest"
if [ -n "\$owner" ]; then
  set_owner "\$dest" "\$owner"
fi
if [ -n "\$group" ]; then
  set_group "\$dest" "\$group"
fi
exit 0
EOF

  write_exec "${SHIM_DIR}/curl" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
socket_mode=0
for arg in "\$@"; do
  if [ "\$arg" = --unix-socket ]; then socket_mode=1; fi
done
if [ "\$socket_mode" -eq 1 ]; then
  url=""
  out=""
  body=""
  while [ \$# -gt 0 ]; do
    case "\$1" in
      --unix-socket|-o|--output|--data|--data-binary|--request|-X|--header|-H|--write-out|-w|--connect-timeout|--max-time|--proto)
        option=\$1
        case "\$option" in -o|--output) out=\$2 ;; --data|--data-binary) body=\$2 ;; esac
        shift 2
        ;;
      --output=*) out=\${1#--output=}; shift ;;
      --proto=*|-s|-S|--silent|--show-error|--fail) shift ;;
      *) case "\$1" in -* ) shift ;; *) url=\$1; shift ;; esac ;;
    esac
  done
  case "\$url" in
    http://localhost/v1/lifecycle/work-admission)
      action=open
      case "\$body" in *'"close"'*) action=close ;; esac
      printf 'CMD work-admission %s\n' "\$action" >> "${events_file}"
      owner_token=\${body#*'"ownerToken":"'}
      owner_token=\${owner_token%%'"'*}
      case "\$owner_token" in
        ''|*[!0-9a-f]* )
          response='{"error":"invalid owner token","state":"open","activeWork":0}'
          status_code=400
          if [ -n "\$out" ]; then printf '%s' "\$response" > "\$out"; fi
          printf '%s' "\$status_code"
          exit 0
          ;;
      esac
      if [ "\${#owner_token}" -ne 64 ]; then
        response='{"error":"invalid owner token","state":"open","activeWork":0}'
        status_code=400
        if [ -n "\$out" ]; then printf '%s' "\$response" > "\$out"; fi
        printf '%s' "\$status_code"
        exit 0
      fi
      if [ "\$action" = close ] && [ -f "${ROOT}/state/active-work" ]; then
        response='{"error":"active work prevents upgrade","state":"open","activeWork":1}'
        status_code=409
      elif [ "\$action" = close ] && [ -f "${ROOT}/state/work-admission-owner" ]; then
        response='{"error":"Stem work admission is already closed","state":"closed","activeWork":0}'
        status_code=409
      else
        if [ "\$action" = close ]; then
          : > "${ROOT}/state/work-admission-closed"
          printf '%s\n' "\$owner_token" > "${ROOT}/state/work-admission-owner"
          response='{"state":"closed","activeWork":0}'
          status_code=200
        else
          if [ -f "${ROOT}/state/work-admission-owner" ] && [ "\$(cat "${ROOT}/state/work-admission-owner")" = "\$owner_token" ]; then
            rm -f "${ROOT}/state/work-admission-closed" "${ROOT}/state/work-admission-owner"
            response='{"state":"open","activeWork":0}'
            status_code=200
          else
            if [ -f "${ROOT}/state/work-admission-owner" ]; then
              response='{"error":"Stem work admission is owned by another maintenance operation","state":"closed","activeWork":0}'
            else
              response='{"error":"Stem work admission is not closed by this operation","state":"open","activeWork":0}'
            fi
            status_code=409
          fi
        fi
      fi
      if [ -n "\$out" ]; then printf '%s' "\$response" > "\$out"; fi
      printf '%s' "\$status_code"
      exit 0
      ;;
    *)
      printf 'CMD curl Stem-readiness %s\n' "\$url" >> "${events_file}"
      runtime_version=\$(${HOSTFS}/home/tendril/.local/bin/tendril --version 2>/dev/null || true)
      if [ "\$url" = http://localhost/ready ]; then
        case "\$runtime_version" in
          'tendril 0.5.4')
            [ -n "\$out" ] && printf '%s' 'not found' > "\$out"
            printf '404'
            exit 0
            ;;
          'tendril 0.5.5')
            if [ -f "${ROOT}/state/readiness-supported-failed" ]; then
              [ -n "\$out" ] && printf '%s' '{"coreLive":true,"transportAvailability":{"localHttp":"unavailable","localUnix":"available","remoteHttps":"disabled"},"ready":false}' > "\$out"
              printf '503'
              exit 0
            fi
            ;;
        esac
        if [ -f "${ROOT}/state/fail-readiness-transfer" ] && [ "\$runtime_version" != "tendril ${FIXTURE_OLD_VERSION}" ]; then
          [ -n "\$out" ] && printf '%s' '{"coreLive":true,"transportAvailability":{"localHttp":"available","localUnix":"available","remoteHttps":"available"},"ready":true}' > "\$out"
          printf '200'
          printf 'CURL transfer failed with exit 28\n' >> "${events_file}"
          exit 28
        fi
      fi
      if [ -f "${ROOT}/fail-readiness" ]; then
        [ -n "\$out" ] && printf '%s' '{"coreLive":false,"transportAvailability":{"localHttp":"unavailable","localUnix":"available","remoteHttps":"disabled"},"ready":false}' > "\$out"
        printf '503'
        exit 1
      fi
      if [ "\$url" = http://localhost/health ]; then
        health_posture=full
        if [ -f "${HOSTFS}/home/tendril/.tendril/deployment-posture" ]; then
          health_posture=\$(cat "${HOSTFS}/home/tendril/.tendril/deployment-posture")
        fi
        runtime_version=\$(${HOSTFS}/home/tendril/.local/bin/tendril --version 2>/dev/null || true)
        if [ -f "${ROOT}/state/fail-health-transfer" ] && [ "\$runtime_version" != "tendril ${FIXTURE_OLD_VERSION}" ]; then
          [ -n "\$out" ] && printf '%s' "{\"overall\":true,\"deploymentPosture\":\"\$health_posture\",\"requiredHealthy\":true,\"results\":{\"docker-daemon\":{\"healthy\":true},\"api-key\":{\"healthy\":true},\"disk-space\":{\"healthy\":true},\"memory\":{\"healthy\":true},\"workspace\":{\"healthy\":true}}}" > "\$out"
          printf '200'
          printf 'CURL transfer failed with exit 28\n' >> "${events_file}"
          exit 28
        fi
        
        if [ "\$runtime_version" = "tendril ${FIXTURE_OLD_VERSION}" ]; then
          if [ -f "${ROOT}/state/health-legacy-optional-unavailable" ] && [ "\$health_posture" = remote-git ]; then
            [ -n "\$out" ] && printf '%s' '{"overall":false,"results":{"docker-daemon":{"healthy":false},"api-key":{"healthy":false},"disk-space":{"healthy":true},"memory":{"healthy":true},"workspace":{"healthy":true}}}' > "\$out"
            printf '503'
          else
            [ -n "\$out" ] && printf '%s' '{"overall":true,"results":{"docker-daemon":{"healthy":true},"api-key":{"healthy":true},"disk-space":{"healthy":true},"memory":{"healthy":true},"workspace":{"healthy":true}}}' > "\$out"
            printf '200'
          fi
          exit 0
        fi
        if [ -f "${ROOT}/state/health-malformed" ]; then
          [ -n "\$out" ] && printf '%s' 'not-json' > "\$out"
          printf '200'
        elif [ -f "${ROOT}/state/health-incomplete" ]; then
          [ -n "\$out" ] && printf '%s' '{"overall":true,"deploymentPosture":"remote-git","requiredHealthy":true,"results":{"docker-daemon":{"healthy":true},"api-key":{"healthy":true},"disk-space":{"healthy":true},"memory":{"healthy":true}}}' > "\$out"
          printf '200'
        elif [ -f "${ROOT}/state/health-contradictory" ]; then
          [ -n "\$out" ] && printf '%s' '{"overall":true,"deploymentPosture":"remote-git","requiredHealthy":false,"results":{"docker-daemon":{"healthy":true},"api-key":{"healthy":true},"disk-space":{"healthy":false},"memory":{"healthy":true},"workspace":{"healthy":true}}}' > "\$out"
          printf '503'
        elif [ -f "${ROOT}/state/health-wrong-posture" ]; then
          [ -n "\$out" ] && printf '%s' '{"overall":true,"deploymentPosture":"full","requiredHealthy":true,"results":{"docker-daemon":{"healthy":true},"api-key":{"healthy":true},"disk-space":{"healthy":true},"memory":{"healthy":true},"workspace":{"healthy":true}}}' > "\$out"
          printf '200'
        elif [ -f "${ROOT}/state/health-candidate-fail" ]; then
          [ -n "\$out" ] && printf '%s' "{\"overall\":false,\"deploymentPosture\":\"\$health_posture\",\"requiredHealthy\":false,\"results\":{\"docker-daemon\":{\"healthy\":true},\"api-key\":{\"healthy\":true},\"disk-space\":{\"healthy\":false},\"memory\":{\"healthy\":true},\"workspace\":{\"healthy\":true}}}" > "\$out"
          printf '503'
        elif [ -f "${ROOT}/state/health-optional-unavailable" ]; then
          _required=true
          [ "\$health_posture" = remote-git ] || _required=false
          [ -n "\$out" ] && printf '%s' "{\"overall\":false,\"deploymentPosture\":\"\$health_posture\",\"requiredHealthy\":\$_required,\"results\":{\"docker-daemon\":{\"healthy\":false},\"api-key\":{\"healthy\":false},\"disk-space\":{\"healthy\":true},\"memory\":{\"healthy\":true},\"workspace\":{\"healthy\":true}}}" > "\$out"
          printf '503'
        elif [ -f "${ROOT}/state/health-mandatory-unavailable" ]; then
          [ -n "\$out" ] && printf '%s' "{\"overall\":false,\"deploymentPosture\":\"\$health_posture\",\"requiredHealthy\":false,\"results\":{\"docker-daemon\":{\"healthy\":true},\"api-key\":{\"healthy\":true},\"disk-space\":{\"healthy\":false},\"memory\":{\"healthy\":true},\"workspace\":{\"healthy\":true}}}" > "\$out"
          printf '503'
        else
          [ -n "\$out" ] && printf '%s' "{\"overall\":true,\"deploymentPosture\":\"\$health_posture\",\"requiredHealthy\":true,\"results\":{\"docker-daemon\":{\"healthy\":true},\"api-key\":{\"healthy\":true},\"disk-space\":{\"healthy\":true},\"memory\":{\"healthy\":true},\"workspace\":{\"healthy\":true}}}" > "\$out"
          printf '200'
        fi
        exit 0
      fi
      if [ -f "${ROOT}/state/required-ingress-unavailable" ] && [ "\$url" = http://localhost/ready ]; then
        [ -n "\$out" ] && printf '%s' '{"coreLive":true,"transportAvailability":{"localHttp":"unavailable","localUnix":"available","remoteHttps":"disabled"},"ready":false}' > "\$out"
        printf '200'
        exit 0
      fi
      if [ -f "${ROOT}/state/remote-https-unavailable" ] && [ "\$url" = http://localhost/ready ]; then
        if [ "\$(cat "${HOSTFS}/home/tendril/.tendril/deployment-posture" 2>/dev/null || true)" = remote-git ]; then
          [ -n "\$out" ] && printf '%s' '{"coreLive":true,"transportAvailability":{"localHttp":"available","localUnix":"available","remoteHttps":"unavailable"},"ready":false}' > "\$out"
        else
          [ -n "\$out" ] && printf '%s' '{"coreLive":true,"transportAvailability":{"localHttp":"available","localUnix":"available","remoteHttps":"unavailable"},"ready":true}' > "\$out"
        fi
        printf '200'
        exit 0
      fi
      [ -n "\$out" ] && printf '%s' '{"coreLive":true,"transportAvailability":{"localHttp":"available","localUnix":"available","remoteHttps":"available"},"ready":true}' > "\$out"
      printf '200'
      exit 0
      ;;
  esac
fi
out=""
url=""
while [ \$# -gt 0 ]; do
  case "\$1" in
    -o|--output)
      out=\$2
      shift 2
      ;;
    --output=*)
      out=\${1#--output=}
      shift
      ;;
    --proto)
      shift 2
      ;;
    --proto=*|-fsSL|-f|-s|-S|-L|--tlsv1.2)
      shift
      ;;
    -*)
      shift
      ;;
    *)
      url=\$1
      shift
      ;;
  esac
done
printf 'CMD curl %s\\n' "\$url" >> "${events_file}"
case "\$url" in
  http://127.0.0.1:*/health)
    printf '200'
    exit 0
    ;;
  https://github.com/opentendril/opentendril/releases/*) ;;
  https://raw.githubusercontent.com/opentendril/opentendril/*/VERSION) ;;
  https://download.docker.com/linux/ubuntu/gpg) ;;
  *)
    printf 'curl shim: refusing URL: %s\\n' "\$url" >&2
    exit 1
    ;;
esac
if [ "\$url" = "https://download.docker.com/linux/ubuntu/gpg" ]; then
  src="${FIXTURE_DIR}/docker-gpg"
elif [ "\${url#https://raw.githubusercontent.com/opentendril/opentendril/}" != "\$url" ]; then
  src="${FIXTURE_DIR}/VERSION"
else
  base=\${url##*/}
  if [ "\$base" = checksums.txt ] && [ -f "${ROOT}/fail-checksums-download" ]; then
    exit 1
  fi
  case "\$base" in
    *.tar.gz)
      if [ -f "${ROOT}/fail-archive-download" ]; then
        exit 1
      fi
      ;;
  esac
  src="${FIXTURE_DIR}/\$base"
fi
if [ ! -f "\$src" ]; then
  printf 'curl shim: missing fixture %s\\n' "\$src" >&2
  exit 1
fi
if [ -z "\$out" ]; then
  printf 'curl shim: no -o path\\n' >&2
  exit 1
fi
${real_cp} "\$src" "\$out"
EOF

  write_exec "${SHIM_DIR}/git" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd git "\$*"
if [ "\$1" != ls-remote ] || [ "\$2" != "https://github.com/opentendril/opentendril.git" ]; then
  printf 'git shim: refused unexpected source-revision query\\n' >&2
  exit 1
fi
tag_ref=\$3
peeled_ref=\$4
printf '%s %s\\n' '${FIXTURE_REVISION}' "\$tag_ref"
printf '%s %s\\n' '${FIXTURE_REVISION}' "\$peeled_ref"
EOF

  write_exec "${SHIM_DIR}/python3" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd python3 "\$*"
if [ "\$2" = /run/opentendril-upgrade.lock ]; then
  set -- "\$1" "${HOSTFS}/run/opentendril-upgrade.lock" "\$3"
fi
exec "${real_python}" "\$@"
EOF

  write_exec "${SHIM_DIR}/mv" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd mv "\$*"
args=""
source_path=""
target_path=""
for a in "\$@"; do
  case "\$a" in
    -*) args="\$args \$a" ;;
    *)
      args="\$args \$(hostpath "\$a")"
      if [ -z "\$source_path" ]; then
        source_path=\$a
      else
        target_path=\$a
      fi
      ;;
  esac
done
# shellcheck disable=SC2086
if ${real_mv} \$args; then
  if [ -n "\$source_path" ] && [ -n "\$target_path" ]; then
    owner=\$(get_owner "\$source_path")
    group=\$(get_group "\$source_path")
    set_owner "\$target_path" "\$owner"
    set_group "\$target_path" "\$group"
  fi
  if [ -f "${ROOT}/state/fail-wrapper-mv-after" ] \
    && [ "\$target_path" = "/usr/local/sbin/opentendril-greenhouse" ]; then
    ${real_rm} -f "${ROOT}/state/fail-wrapper-mv-after"
    printf 'mv shim: simulated failure after replacing Greenhouse wrapper\\n' >&2
    exit 1
  fi
else
  exit \$?
fi
EOF

  write_exec "${SHIM_DIR}/dpkg" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd dpkg "\$*"
if [ "\$1" = "--print-architecture" ]; then
  printf 'amd64\\n'
  exit 0
fi
exit 0
EOF

  write_exec "${SHIM_DIR}/dpkg-query" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd dpkg-query "\$*"
pkg=""
while [ \$# -gt 0 ]; do
  case "\$1" in
    -W|--show) shift ;;
    -f|--showformat) shift 2 ;;
    -f*) shift ;;
    *) pkg=\$1; shift ;;
  esac
done
if [ -n "\$pkg" ] && [ -f "${ROOT}/state/pkg/\$pkg" ]; then
  printf 'install ok installed\\n'
  exit 0
fi
exit 1
EOF

  write_exec "${SHIM_DIR}/apt-get" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd apt-get "\$*"
apt_call_number=0
if [ -f "${ROOT}/state/apt-call-count" ]; then
  apt_call_number=\$(${real_cat} "${ROOT}/state/apt-call-count")
fi
apt_call_number=\$((apt_call_number + 1))
printf '%s\n' "\$apt_call_number" >"${ROOT}/state/apt-call-count"
apt_lock=0
apt_lock_message=canonical
if [ -f "${ROOT}/state/apt-lock-alternate" ] && [ "\$apt_call_number" -eq 1 ]; then
  apt_lock=1
  apt_lock_message=alternate
fi
if [ -f "${ROOT}/state/apt-lock-docker-drift" ] && [ "\$1" = install ]; then
  case " \$* " in
    *" docker-ce docker-ce-cli containerd.io docker-ce-rootless-extras "*)
      if [ ! -f "${ROOT}/state/apt-lock-docker-drift-injected" ]; then
        ${real_touch} "${ROOT}/state/apt-lock-docker-drift-waiting"
        apt_lock=1
      fi
      ;;
  esac
fi
if [ -f "${ROOT}/state/apt-lock-always" ]; then
  apt_lock=1
elif [ -f "${ROOT}/state/apt-lock-calls" ]; then
  lock_calls=\$(${real_cat} "${ROOT}/state/apt-lock-calls")
  case " \$lock_calls " in
    *" \$apt_call_number "*) apt_lock=1 ;;
  esac
fi
if [ "\$apt_lock" -eq 1 ]; then
  if [ "\$apt_lock_message" = alternate ]; then
    printf 'E: Unable to lock the administration directory (/var/lib/dpkg/), is another process using it?\n' >&2
  else
    case "\$1" in
      update)
        printf 'E: Could not get lock /var/lib/apt/lists/lock. It is held by process 1234 (apt-get)\n' >&2
        ;;
      install)
        printf 'E: Could not get lock /var/lib/dpkg/lock-frontend. It is held by process 1234 (apt-get)\n' >&2
        ;;
    esac
  fi
  exit 100
fi
if [ -f "${ROOT}/state/apt-fail" ]; then
  printf 'E: Failed to fetch package indexes from the configured mirrors\n' >&2
  exit 1
fi
if [ -f "${ROOT}/state/apt-lock-open-fail" ]; then
  printf 'E: Could not get lock /var/lib/apt/lists/lock: Permission denied\n' >&2
  exit 100
fi
if [ "\$1" = update ]; then
  exit 0
fi
if [ "\$1" = install ]; then
  shift
  ${real_mkdir} -p "${ROOT}/state/pkg"
  for p in "\$@"; do
    case "\$p" in
      -*) ;;
      *) ${real_touch} "${ROOT}/state/pkg/\$p" ;;
    esac
  done
  exit 0
fi
if [ "\$1" = remove ]; then
  printf 'apt-get remove is forbidden in governed tests\\n' >&2
  exit 1
fi
exit 0
EOF

  write_exec "${SHIM_DIR}/sleep" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd sleep "\$*"
if [ "\$1" = 0.1 ]; then
  exec "${real_sleep}" "\$@"
fi
if [ -f "${ROOT}/state/apt-lock-docker-drift-waiting" ] \
  && [ ! -f "${ROOT}/state/apt-lock-docker-drift-injected" ]; then
  ${real_mkdir} -p "${ROOT}/state/pkg"
  ${real_touch} "${ROOT}/state/pkg/docker.io"
  ${real_touch} "${ROOT}/state/apt-lock-docker-drift-injected"
fi
exit 0
EOF

  write_exec "${SHIM_DIR}/systemctl" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd systemctl "\$*"
user_mode=0
now=0
action=""
units=""
property=""
value_mode=0
while [ \$# -gt 0 ]; do
  case "\$1" in
    --user) user_mode=1; shift ;;
    --now) now=1; shift ;;
    --quiet|-q) shift ;;
    is-active|is-enabled|mask|unmask|disable|enable|start|stop|daemon-reload|show)
      action=\$1
      shift
      ;;
    --property=*)
      property=\${1#--property=}
      shift
      ;;
    --value)
      value_mode=1
      shift
      ;;
    *)
      units="\$units \$1"
      shift
      ;;
  esac
done
norm() {
  u=\$1
  case "\$u" in
    *.service|*.socket) printf '%s\\n' "\$u" ;;
    docker) printf 'docker.service\\n' ;;
    *) printf '%s.service\\n' "\$u" ;;
  esac
}
set -- \$units
case "\$action" in
  is-active)
    u=\$(norm "\$1")
    if [ "\$user_mode" -eq 0 ] && [ -f "${ROOT}/state/active/\$u" ]; then
      printf 'active\\n'
      exit 0
    fi
    printf 'inactive\\n'
    exit 3
    ;;
  is-enabled)
    u=\$(norm "\$1")
    if [ "\$user_mode" -eq 0 ] && [ -f "${ROOT}/state/masked/\$u" ]; then
      printf 'masked\\n'
      exit 1
    fi
    if [ "\$user_mode" -eq 0 ] && [ -f "${ROOT}/state/enabled/\$u" ]; then
      printf 'enabled\\n'
      exit 0
    fi
    printf 'disabled\\n'
    exit 1
    ;;
  mask)
    if [ -f "${ROOT}/state/mask-fail" ]; then
      printf 'Failed to mask unit\\n' >&2
      exit 1
    fi
    for u in "\$@"; do
      n=\$(norm "\$u")
      ${real_touch} "${ROOT}/state/masked/\$n"
      ${real_rm} -f "${ROOT}/state/active/\$n" "${ROOT}/state/enabled/\$n"
    done
    exit 0
    ;;
  unmask)
    for u in "\$@"; do
      n=\$(norm "\$u")
      ${real_rm} -f "${ROOT}/state/masked/\$n"
    done
    exit 0
    ;;
  disable)
    for u in "\$@"; do
      n=\$(norm "\$u")
      ${real_rm} -f "${ROOT}/state/enabled/\$n"
      if [ "\$now" -eq 1 ]; then
        ${real_rm} -f "${ROOT}/state/active/\$n"
      fi
    done
    exit 0
    ;;
  enable)
    if [ "\$user_mode" -eq 1 ]; then
      ${real_touch} "${ROOT}/state/user-docker-enabled"
      exit 0
    fi
    for u in "\$@"; do
      n=\$(norm "\$u")
      ${real_touch} "${ROOT}/state/enabled/\$n"
      if [ "\$now" -eq 1 ]; then
        ${real_touch} "${ROOT}/state/active/\$n"
      fi
    done
    exit 0
    ;;
  start)
    if [ "\$user_mode" -eq 1 ]; then
      ${real_touch} "${ROOT}/state/user-docker-started"
      exit 0
    fi
    for u in "\$@"; do
      n=\$(norm "\$u")
      if [ "\$n" = tendril.service ]; then
        if [ -f "${ROOT}/state/fail-start-tendril-once" ]; then
          ${real_rm} -f "${ROOT}/state/fail-start-tendril-once"
          printf 'Failed to start tendril.service\\n' >&2
          exit 1
        fi
        if [ -f "${ROOT}/state/fail-start-tendril" ]; then
          printf 'Failed to start tendril.service\\n' >&2
          exit 1
        fi
      fi
      ${real_touch} "${ROOT}/state/active/\$n"
    done
    exit 0
    ;;
  stop)
    for u in "\$@"; do
      n=\$(norm "\$u")
      ${real_rm} -f "${ROOT}/state/active/\$n"
    done
    exit 0
    ;;
  daemon-reload)
    if [ -f "${ROOT}/state/fail-daemon-reload-once" ]; then
      ${real_rm} -f "${ROOT}/state/fail-daemon-reload-once"
      printf 'Failed to reload daemon\\n' >&2
      exit 1
    fi
    if [ ! -f "${HOSTFS}/etc/systemd/system/tendril.service" ]; then
      ${real_rm} -f "${ROOT}/state/systemctl-show-tendril.service"
    fi
    ${real_touch} "${ROOT}/state/daemon-reload"
    exit 0
    ;;
  show)
    u=\$(norm "\$1")
    if [ "\$u" = tendril.service ] && [ "\$property" = MainPID ] && [ "\$value_mode" -eq 1 ]; then
      printf '1234\\n'
      exit 0
    fi
    if [ -f "${ROOT}/state/systemctl-show-\$u" ]; then
      ${real_cat} "${ROOT}/state/systemctl-show-\$u"
      exit 0
    fi
    etc="${HOSTFS}/etc/systemd/system/\$u"
    vendor="${HOSTFS}/usr/local/lib/systemd/system/\$u"
    if [ -f "\$etc" ]; then
      base="\$etc"
    elif [ -f "\$vendor" ]; then
      base="\$vendor"
    else
      exit 1
    fi
    keydir="${ROOT}/state/showparse-\$u"
    ${real_rm} -rf "\$keydir"
    ${real_mkdir} -p "\$keydir"
    parse_unit() {
      while IFS= read -r line || [ -n "\$line" ]; do
        case "\$line" in
          \[*) ;;
          \#*) ;;
          '') ;;
          *=*)
            k=\${line%%=*}
            v=\${line#*=}
            case "\$k" in
              Environment)
                printf '%s\\n' "\$v" >> "\$keydir/Environment.list"
                ;;
              ReadWritePaths)
                printf '%s\\n' "\$v" >> "\$keydir/ReadWritePaths.list"
                ;;
              *)
                printf '%s\\n' "\$v" > "\$keydir/\$k"
                ;;
            esac
            ;;
        esac
      done < "\$1"
    }
    parse_unit "\$base"
    dropdir="${HOSTFS}/etc/systemd/system/\${u}.d"
    if [ -d "\$dropdir" ]; then
      for f in "\$dropdir"/*.conf; do
        if [ -f "\$f" ]; then
          parse_unit "\$f"
        fi
      done
    fi
    for k in User Group WorkingDirectory StateDirectory StateDirectoryMode NoNewPrivileges PrivateTmp ProtectSystem ProtectKernelTunables ProtectControlGroups RestrictSUIDSGID; do
      if [ -f "\$keydir/\$k" ]; then
        printf '%s=%s\\n' "\$k" "\$(${real_cat} "\$keydir/\$k")"
      fi
    done
    if [ -f "\$keydir/ExecStart" ]; then
      es=\$(${real_cat} "\$keydir/ExecStart")
      case "\$es" in
        \{*)
          printf 'ExecStart=%s\\n' "\$es"
          ;;
        *)
          path=\${es%% *}
          printf 'ExecStart={ path=%s ; argv[]=%s ; ignore_errors=no ; start_time=[n/a] ; stop_time=[n/a] ; pid=0 ; code=(null) ; status=0/0 }\\n' "\$path" "\$es"
          ;;
      esac
    fi
    if [ -f "\$keydir/Environment.list" ]; then
      while IFS= read -r ev || [ -n "\$ev" ]; do
        [ -n "\$ev" ] || continue
        printf 'Environment=%s\\n' "\$ev"
      done < "\$keydir/Environment.list"
    fi
    if [ -f "\$keydir/ReadWritePaths.list" ]; then
      rwp=""
      while IFS= read -r p || [ -n "\$p" ]; do
        [ -n "\$p" ] || continue
        if [ -z "\$rwp" ]; then
          rwp=\$p
        else
          rwp="\$rwp \$p"
        fi
      done < "\$keydir/ReadWritePaths.list"
      printf 'ReadWritePaths=%s\\n' "\$rwp"
    fi
    exit 0
    ;;
esac
exit 0
EOF

  write_exec "${SHIM_DIR}/adduser" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd adduser "\$*"
user=""
for a in "\$@"; do
  case "\$a" in
    -*) ;;
    *) user=\$a ;;
  esac
done
if [ -z "\$user" ]; then
  exit 1
fi
if grep -q "^\$user:" "${HOSTFS}/etc/passwd"; then
  exit 1
fi
printf '%s:x:2001:2001:OpenTendril Stem:/home/%s:/bin/bash\\n' "\$user" "\$user" >> "${HOSTFS}/etc/passwd"
printf '%s:!:19600:0:99999:7:::\\n' "\$user" >> "${HOSTFS}/etc/shadow"
printf '%s:x:2001:\\n' "\$user" >> "${HOSTFS}/etc/group"
${real_mkdir} -p "${HOSTFS}/home/\$user"
set_owner "/home/\$user" "\$user"
if [ ! -f "${ROOT}/state/adduser-no-subid" ]; then
  printf '%s:165536:65536\\n' "\$user" >> "${HOSTFS}/etc/subuid"
  printf '%s:165536:65536\\n' "\$user" >> "${HOSTFS}/etc/subgid"
fi
exit 0
EOF

  write_exec "${SHIM_DIR}/usermod" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd usermod "\$*"
user=""
for a in "\$@"; do
  case "\$a" in
    --add-subuids|--add-subgids) shift ;;
    -*) ;;
    *) user=\$a ;;
  esac
done
if [ -z "\$user" ]; then
  user=\${$#}
fi
if ! grep -q "^\$user:" "${HOSTFS}/etc/subuid"; then
  printf '%s:165536:65536\\n' "\$user" >> "${HOSTFS}/etc/subuid"
fi
if ! grep -q "^\$user:" "${HOSTFS}/etc/subgid"; then
  printf '%s:165536:65536\\n' "\$user" >> "${HOSTFS}/etc/subgid"
fi
exit 0
EOF

  write_exec "${SHIM_DIR}/loginctl" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd loginctl "\$*"
if [ "\$1" = enable-linger ]; then
  ${real_touch} "${ROOT}/state/linger-\$2"
fi
exit 0
EOF

  write_exec "${SHIM_DIR}/docker" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd docker "\$*"
printf 'DOCKER_ENV host=%s context=%s transport=%s socket=%s image=%s opts=%s\\n' \
  "\${DOCKER_HOST:-}" "\${DOCKER_CONTEXT:-}" "\${STEM_TRANSPORT:-}" "\${STEM_SOCKET:-}" "\${IMAGE:-}" "\${DOCKER_OPTS:-}" >>"${events_file}"
host="\${DOCKER_HOST:-}"
case "\${1:-}" in
  --host) host=\$2; shift 2 ;;
  --host=*) host=\${1#--host=}; shift ;;
esac
if [ "\$host" != unix:///run/user/2001/docker.sock ]; then
  if [ -f "${ROOT}/state/docker-info" ]; then
    ${real_cat} "${ROOT}/state/docker-info"
    exit 0
  fi
  if [ "\${1:-}" = info ] && [ -f "${ROOT}/state/docker-rootless-ready" ] && [ ! -f "${ROOT}/state/docker-info-fail" ]; then
    printf '[name=seccomp,name=rootless,name=cgroupns]\\n'
    exit 0
  fi
  exit 1
fi
case "\${1:-}" in
  info)
    if [ -f "${ROOT}/state/docker-tendril-info-fail" ]; then exit 1; fi
    if [ -f "${ROOT}/state/docker-tendril-info" ]; then
      ${real_cat} "${ROOT}/state/docker-tendril-info"
      exit 0
    fi
    if [ -f "${ROOT}/state/docker-rootless-ready" ]; then
      printf '[name=seccomp,name=rootless,name=cgroupns]\\n'
      exit 0
    fi
    exit 1
    ;;
  load)
    if [ -f "${ROOT}/state/docker-load-fail" ]; then
      printf 'docker shim: simulated image load failure\\n' >&2
      exit 1
    fi
    if [ ! -s /dev/stdin ]; then
      printf 'docker shim: verified Greenhouse archive was not streamed to image load\\n' >&2
      exit 1
    fi
    : >"${ROOT}/state/greenhouse-image-loaded"
    : >"${ROOT}/state/greenhouse-tag-present"
    ${real_cat} "${ROOT}/state/greenhouse-daemon-image-id" >"${ROOT}/state/greenhouse-tag-image-id"
    printf 'Loaded image\\n'
    exit 0
    ;;
  image)
    tag_version=$(${real_cat} "${ROOT}/state/greenhouse-image-version" 2>/dev/null || printf '0.3.13')
    target_tag="opentendril-greenhouse:\$tag_version"
    case "\${2:-}" in
      ls)
        [ -f "${ROOT}/state/greenhouse-tag-present" ] || exit 0
        printf '%s\\n' "\$target_tag"
        exit 0
        ;;
      tag)
        [ "\${4:-}" = "\$target_tag" ] || exit 1
        printf '%s\\n' "\${3:-}" >"${ROOT}/state/greenhouse-tag-image-id"
        : >"${ROOT}/state/greenhouse-tag-present"
        exit 0
        ;;
      rm)
        [ "\${3:-}" = "\$target_tag" ] || exit 1
        rm -f "${ROOT}/state/greenhouse-tag-present" "${ROOT}/state/greenhouse-tag-image-id"
        exit 0
        ;;
      inspect) ;;
      *) exit 1 ;;
    esac
    format=""
    format_next=0
    for arg in "\$@"; do
      if [ "\$format_next" = 1 ]; then format=\$arg; format_next=0; continue; fi
      if [ "\$arg" = --format ]; then format_next=1; fi
    done
    if [ "\$format" = '{{.Repository}}:{{.Tag}}' ]; then
      [ -f "${ROOT}/state/greenhouse-tag-present" ] || exit 0
      printf '%s\\n' "\$target_tag"
      exit 0
    fi
    if [ "\$format" = '{{.Id}}' ]; then
      [ -f "${ROOT}/state/greenhouse-tag-present" ] || exit 1
      ${real_cat} "${ROOT}/state/greenhouse-tag-image-id"
      exit 0
    fi
    [ -f "${ROOT}/state/greenhouse-image-loaded" ] || exit 1
    case "\$format" in
      *'{{.Id}}|{{.Os}}/'*)
        image_id=\$(${real_cat} "${ROOT}/state/greenhouse-daemon-image-id" 2>/dev/null || printf 'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef')
        image_os=\$(${real_cat} "${ROOT}/state/greenhouse-image-os" 2>/dev/null || printf 'linux')
        image_arch=\$(${real_cat} "${ROOT}/state/greenhouse-image-arch" 2>/dev/null || printf 'amd64')
        image_version=\$(${real_cat} "${ROOT}/state/greenhouse-image-version" 2>/dev/null || printf '0.3.13')
        image_revision=\$(${real_cat} "${ROOT}/state/greenhouse-image-revision")
        printf '%s' "\$image_id|\$image_os/\$image_arch|\$image_version|\$image_revision"
        ;;
      *'{{.Id}}'*) ${real_cat} "${ROOT}/state/greenhouse-daemon-image-id" 2>/dev/null || printf 'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef' ;;
      *)
        image_os=\$(${real_cat} "${ROOT}/state/greenhouse-image-os" 2>/dev/null || printf 'linux')
        image_arch=\$(${real_cat} "${ROOT}/state/greenhouse-image-arch" 2>/dev/null || printf 'amd64')
        image_version=\$(${real_cat} "${ROOT}/state/greenhouse-image-version" 2>/dev/null || printf '0.3.13')
        image_revision=\$(${real_cat} "${ROOT}/state/greenhouse-image-revision")
        printf '%s|%s|%s\\n' "\${image_os}/\${image_arch}" "\$image_version" "\$image_revision"
        ;;
    esac
    exit 0
    ;;
  container)
    subcommand=\${2:-}
    name=\${3:-}
    case "\$subcommand" in
      ls)
        if [ -f "${ROOT}/state/greenhouse-container" ]; then
          printf 'opentendril-greenhouse\\n'
        fi
        exit 0
        ;;
      inspect)
        [ -f "${ROOT}/state/greenhouse-container" ] || exit 1
        format=""
        format_next=0
        for arg in "\$@"; do
          if [ "\$format_next" = 1 ]; then format=\$arg; format_next=0; continue; fi
          if [ "\$arg" = --format ]; then format_next=1; fi
        done
        IFS='|' read -r container_image container_state container_health container_ref <"${ROOT}/state/greenhouse-container"
        if [ "\$format" = '{{.Image}}' ]; then
          printf '%s\\n' "\$container_image"
        else
          printf '%s|%s|%s\\n' "\$container_state" "\$container_health" "\$container_ref"
        fi
        exit 0
        ;;
      rm)
        rm -f "${ROOT}/state/greenhouse-container"
        exit 0
        ;;
      start|restart)
        [ "\$name" = opentendril-greenhouse ] || exit 1
        [ -f "${ROOT}/state/greenhouse-container" ] || exit 1
        IFS='|' read -r container_image container_state container_health container_ref <"${ROOT}/state/greenhouse-container"
        printf '%s|running|healthy|%s\\n' "\$container_image" "\$container_ref" >"${ROOT}/state/greenhouse-container"
        exit 0
        ;;
      stop)
        [ "\$name" = opentendril-greenhouse ] || exit 1
        [ -f "${ROOT}/state/greenhouse-container" ] || exit 1
        IFS='|' read -r container_image container_state container_health container_ref <"${ROOT}/state/greenhouse-container"
        printf '%s|exited|%s|%s\\n' "\$container_image" "\$container_health" "\$container_ref" >"${ROOT}/state/greenhouse-container"
        exit 0
        ;;
    esac
    exit 1
    ;;
  run)
    case "\$*" in
      *'--pull=never'*'--name opentendril-greenhouse'*'--restart unless-stopped'*'--publish 127.0.0.1:4173:8080'*'--read-only'*'--cap-drop ALL'*'--security-opt no-new-privileges:true'*'--mount type=bind,source=/var/lib/opentendril-transport,target=/var/lib/opentendril-transport,readonly'*'--env STEM_TRANSPORT=unix'*'--env STEM_SOCKET=/var/lib/opentendril-transport/stem.sock'*'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'*) ;;
      *) printf 'docker shim: fixed Greenhouse run contract missing\\n' >&2; exit 1 ;;
    esac
    run_count=0
    if [ -f "${ROOT}/state/greenhouse-run-count" ]; then run_count=\$(${real_cat} "${ROOT}/state/greenhouse-run-count"); fi
    run_count=\$((run_count + 1))
    printf '%s\\n' "\$run_count" >"${ROOT}/state/greenhouse-run-count"
    image_id=\$(${real_cat} "${ROOT}/state/greenhouse-daemon-image-id" 2>/dev/null || printf 'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef')
    printf '%s|running|healthy|%s' "\$image_id" "\$image_id" >"${ROOT}/state/greenhouse-container"
    printf 'container-id\\n'
    exit 0
    ;;
esac
exit 1
EOF

  write_exec "${SHIM_DIR}/iptables" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd iptables "\$*"
if [ "\$1" = --version ]; then
  if [ -f "${ROOT}/state/iptables-version" ]; then
    ${real_cat} "${ROOT}/state/iptables-version"
    exit 0
  fi
  printf 'iptables v1.8.10 (nf_tables)\\n'
  exit 0
fi
exit 0
EOF

  write_exec "${SHIM_DIR}/modprobe" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd modprobe "\$*"
mod=\$1
if [ -z "\$mod" ]; then
  exit 1
fi
if [ -f "${ROOT}/state/modprobe-fail" ]; then
  printf 'modprobe: FATAL: Module %s not found.\\n' "\$mod" >&2
  exit 1
fi
if [ -f "${ROOT}/state/modprobe-unverified" ]; then
  exit 0
fi
mods=\$(hostpath /proc/modules)
${real_mkdir} -p "\$(dirname "\$mods")"
if [ ! -f "\$mods" ]; then
  : >"\$mods"
fi
if ! grep -q "^\$mod " "\$mods" 2>/dev/null; then
  printf '%s 0 0 - Live 0x0\\n' "\$mod" >>"\$mods"
fi
${real_mkdir} -p "\$(hostpath /sys/module/\$mod)"
exit 0
EOF

  write_exec "${SHIM_DIR}/dockerd-rootless-setuptool.sh" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd dockerd-rootless-setuptool.sh "\$*"
for a in "\$@"; do
  case "\$a" in
    --skip-iptables)
      printf 'test forbidden: --skip-iptables\\n' >&2
      exit 1
      ;;
  esac
done
if [ -f "${ROOT}/state/docker-setup-fail" ]; then
  exit 1
fi
if [ "\$1" = install ]; then
  ${real_mkdir} -p "${HOSTFS}/run/user/2001"
  ${real_touch} "${ROOT}/state/docker-rootless-ready"
  exit 0
fi
exit 0
EOF

  write_exec "${SHIM_DIR}/sudo" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd sudo "\$*"
user=""
nonint=0
list=0
kill_ts=0
while [ \$# -gt 0 ]; do
  case "\$1" in
    -u) user=\$2; shift 2 ;;
    -U) shift 2 ;;
    -H|-n)
      if [ "\$1" = -n ]; then
        nonint=1
      fi
      shift
      ;;
    -l) list=1; shift ;;
    -ll)
      list=1
      shift
      ;;
    -v)
      ${real_touch} "${ROOT}/state/sudo-v-\${user:-self}"
      shift
      ;;
    -K|-k) kill_ts=1; shift ;;
    --) shift; break ;;
    *=*) export "\$1"; shift ;;
    -*) shift ;;
    *) break ;;
  esac
done
if [ "\$kill_ts" -eq 1 ]; then
  ${real_touch} "${ROOT}/state/sudo-k-\${user:-self}"
  exit 0
fi
if [ "\$list" -eq 1 ]; then
  if [ -f "${ROOT}/state/sudo-l-fail" ]; then
    printf 'sudo: unable to initialize policy plugin\\n' >&2
    exit 1
  fi
  ${real_cat} "${ROOT}/state/sudo-l"
  exit 0
fi
if [ "\$nonint" -eq 1 ] && [ "\$user" = tendril ]; then
  if [ -f "${ROOT}/state/passwordless-tendril" ]; then
    exec "\$@"
  fi
  printf 'sudo: a password is required\\n' >&2
  exit 1
fi
if [ \$# -eq 0 ]; then
  exit 0
fi
exec "\$@"
EOF

  write_exec "${SHIM_DIR}/visudo" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd visudo "\$*"
if [ "\$1" = -c ] && [ "\$2" = -f ]; then
  if [ ! -f "\$3" ]; then
    exit 1
  fi
  grep timestamp_timeout "\$3" >/dev/null || exit 1
  exit 0
fi
if [ "\$1" = -c ]; then
  if [ -f "${ROOT}/state/visudo-c-fail" ]; then
    printf 'visudo: parse error in /etc/sudoers near line 1\\n' >&2
    exit 1
  fi
  exit 0
fi
exit 0
EOF

  write_exec "${SHIM_DIR}/runuser" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd runuser "\$*"
probe_path=""
for arg in "\$@"; do
  case "\$arg" in /run/opentendril-version-probe.*/tendril) probe_path=\$arg ;; esac
done
if [ -n "\$probe_path" ]; then
  exec "\$(hostpath "\$probe_path")" --version
fi
case " \$* " in
  *"tendril-mcp diagnose "*)
    if [ -f "${ROOT}/state/fail-pollinator-diagnose" ]; then
      printf 'runuser shim: simulated Pollinator MCP diagnostic failure\\n' >&2
      exit 1
    fi
    exit 0
    ;;
  *"/home/tendril/.local/bin/tendril --version"*|*"/proc/1234/exe --version"*)
    exec "${HOSTFS}/home/tendril/.local/bin/tendril" --version
    ;;
esac
printf 'runuser shim: unexpected invocation\\n' >&2
exit 1
EOF

  write_exec "${SHIM_DIR}/readlink" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd readlink "\$*"
if [ "\$1" = -e ] && [ "\$2" = /proc/1234/exe ]; then
  printf '/home/tendril/.local/bin/tendril\\n'
  exit 0
fi
exec "${real_readlink}" "\$@"
EOF
}

capture_sudo_policy_snapshot() {
  local destination=$1
  local policy_path meta_kind meta_file
  local entries=()

  rm -rf "${destination}"
  mkdir -p "${destination}/meta-owners" "${destination}/meta-groups"
  : >"${destination}/presence"
  for policy_path in etc/sudoers etc/sudoers.d etc/sudoers-rs; do
    if [ -e "${HOSTFS}/${policy_path}" ] || [ -L "${HOSTFS}/${policy_path}" ]; then
      entries+=("${policy_path}")
      printf 'present %s\n' "${policy_path}" >>"${destination}/presence"
    else
      printf 'absent %s\n' "${policy_path}" >>"${destination}/presence"
    fi
  done
  if [ "${#entries[@]}" -gt 0 ]; then
    tar -cf "${destination}/host.tar" -C "${HOSTFS}" "${entries[@]}"
  else
    tar -cf "${destination}/host.tar" -T /dev/null
  fi

  for meta_kind in owners groups; do
    for meta_file in "${ROOT}/meta/${meta_kind}/%etc%sudoers"*; do
      if [ -e "${meta_file}" ]; then
        cp -a "${meta_file}" "${destination}/meta-${meta_kind}/"
      fi
    done
  done
}

assert_sudo_policy_untouched() {
  local name=$1
  local after="${ROOT}/sudo-policy-after"
  capture_sudo_policy_snapshot "${after}"
  if ! cmp -s "${ROOT}/sudo-policy-before/host.tar" "${after}/host.tar" \
    || ! cmp -s "${ROOT}/sudo-policy-before/presence" "${after}/presence" \
    || ! diff -qr "${ROOT}/sudo-policy-before/meta-owners" "${after}/meta-owners" >/dev/null \
    || ! diff -qr "${ROOT}/sudo-policy-before/meta-groups" "${after}/meta-groups" >/dev/null; then
    fail "${name}: sudo policy bytes, metadata, or path presence changed"
    return 1
  fi
  pass "${name}: sudo policy was untouched"
}

assert_no_sudo_policy_mutation() {
  local name=$1
  if grep -Eqi 'sudoers|visudo' "${events_file}"; then
    fail "${name}: installer accessed or validated a sudoers policy" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if ! assert_sudo_policy_untouched "${name}"; then
    return 1
  fi
  return 0
}

run_governed_installer() {
  : >"${events_file}"
  capture_sudo_policy_snapshot "${ROOT}/sudo-policy-before"
  setup_governed_shims
  local fixture_version="${PIN_VERSION#v}"
  local scan_arg scan_value scan_index
  local scan_args=("$@")
  for ((scan_index = 0; scan_index < ${#scan_args[@]}; scan_index++)); do
    scan_arg="${scan_args[scan_index]}"
    case "${scan_arg}" in
      --version=*)
        fixture_version="${scan_arg#--version=}"
        ;;
      --version)
        if [ $((scan_index + 1)) -lt ${#scan_args[@]} ]; then
          scan_value="${scan_args[scan_index + 1]}"
          fixture_version="${scan_value#v}"
          scan_index=$((scan_index + 1))
        fi
        ;;
    esac
  done
  if [ -z "${fixture_version}" ]; then
    fixture_version=0.3.13
  fi
  if [ -f "${ROOT}/fail-version" ]; then
    fixture_version=9.9.9
  fi
  setup_governed_release_fixture "${fixture_version}"
  local env_args=(
    env -i
    HOME="${HOSTFS}/root"
    PATH="${SHIM_DIR}"
    TMPDIR="${TMP_DIR}"
    LC_ALL=C
    FIXTURE_VERSION="${fixture_version}"
    UNAME_S="${UNAME_S}"
    UNAME_M="${UNAME_M}"
  )
  if [ -n "${WSL_DISTRO}" ]; then
    env_args+=(WSL_DISTRO_NAME="${WSL_DISTRO}")
  fi
  if [ -n "${PIN_VERSION}" ]; then
    env_args+=(OPENTENDRIL_VERSION="${PIN_VERSION}")
  fi
  env_args+=(FIXTURE_IMAGE_VERSION="${FIXTURE_IMAGE_VERSION:-${fixture_version}}")
  env_args+=(FIXTURE_IMAGE_REVISION="${FIXTURE_IMAGE_REVISION:-${FIXTURE_REVISION}}")
  if [ -n "${GOVERNED_SUDO_USER}" ]; then
    env_args+=(SUDO_USER="${GOVERNED_SUDO_USER}")
  fi
  set +e
  (
    cd "${ROOT}" || exit 1
    "${env_args[@]}" /bin/sh "${installer}" --governed "$@"
  ) >"${stdout_file}" 2>"${stderr_file}"
  status=$?
  set -e
}

run_governed_upgrade_installer() {
  : >"${events_file}"
  capture_sudo_policy_snapshot "${ROOT}/sudo-policy-before"
  setup_governed_shims
  local fixture_version="${PIN_VERSION#v}"
  local scan_arg scan_value scan_index
  local scan_args=("$@")
  for ((scan_index = 0; scan_index < ${#scan_args[@]}; scan_index++)); do
    scan_arg="${scan_args[scan_index]}"
    case "${scan_arg}" in
      --version=*)
        fixture_version="${scan_arg#--version=}"
        ;;
      --version)
        if [ $((scan_index + 1)) -lt ${#scan_args[@]} ]; then
          scan_value="${scan_args[scan_index + 1]}"
          fixture_version="${scan_value#v}"
          scan_index=$((scan_index + 1))
        fi
        ;;
    esac
  done
  if [ -z "${fixture_version}" ]; then
    fixture_version=0.3.13
  fi
  if [ -f "${ROOT}/fail-version" ]; then
    fixture_version=9.9.9
  fi
  setup_governed_release_fixture "${fixture_version}"
  local env_args=(
    env -i
    HOME="${HOSTFS}/root"
    PATH="${SHIM_DIR}"
    TMPDIR="${TMP_DIR}"
    LC_ALL=C
    FIXTURE_VERSION="${fixture_version}"
    UNAME_S="${UNAME_S}"
    UNAME_M="${UNAME_M}"
  )
  if [ -n "${WSL_DISTRO}" ]; then
    env_args+=(WSL_DISTRO_NAME="${WSL_DISTRO}")
  fi
  if [ -n "${PIN_VERSION}" ]; then
    env_args+=(OPENTENDRIL_VERSION="${PIN_VERSION}")
  fi
  env_args+=(FIXTURE_IMAGE_VERSION="${FIXTURE_IMAGE_VERSION:-${fixture_version}}")
  env_args+=(FIXTURE_IMAGE_REVISION="${FIXTURE_IMAGE_REVISION:-${FIXTURE_REVISION}}")
  if [ -n "${GOVERNED_SUDO_USER}" ]; then
    env_args+=(SUDO_USER="${GOVERNED_SUDO_USER}")
  fi
  set +e
  (
    cd "${ROOT}" || exit 1
    "${env_args[@]}" /bin/sh "${installer}" --governed-upgrade "$@"
  ) >"${stdout_file}" 2>"${stderr_file}"
  status=$?
  set -e
}

run_posture_installer() {
  local mode_flag=$1
  shift
  : >"${events_file}"
  capture_sudo_policy_snapshot "${ROOT}/sudo-policy-before"
  setup_governed_shims
  local fixture_version="${PIN_VERSION#v}"
  local scan_arg scan_value scan_index
  local scan_args=("$@")
  for ((scan_index = 0; scan_index < ${#scan_args[@]}; scan_index++)); do
    scan_arg="${scan_args[scan_index]}"
    case "${scan_arg}" in
      --version=*)
        fixture_version="${scan_arg#--version=}"
        ;;
      --version)
        if [ $((scan_index + 1)) -lt ${#scan_args[@]} ]; then
          scan_value="${scan_args[scan_index + 1]}"
          fixture_version="${scan_value#v}"
          scan_index=$((scan_index + 1))
        fi
        ;;
    esac
  done
  if [ -z "${fixture_version}" ]; then
    fixture_version=0.3.13
  fi
  if [ -f "${ROOT}/fail-version" ]; then
    fixture_version=9.9.9
  fi
  if [ "${FIXTURE_HISTORICAL_TENDRIL}" -eq 1 ]; then
    write_historical_tendril_archive
  fi
  setup_governed_release_fixture "${fixture_version}"
  local env_args=(
    env -i
    HOME="${HOSTFS}/root"
    PATH="${SHIM_DIR}"
    TMPDIR="${TMP_DIR}"
    LC_ALL=C
    FIXTURE_VERSION="${fixture_version}"
    UNAME_S="${UNAME_S}"
    UNAME_M="${UNAME_M}"
  )
  if [ -n "${WSL_DISTRO}" ]; then
    env_args+=(WSL_DISTRO_NAME="${WSL_DISTRO}")
  fi
  if [ -n "${PIN_VERSION}" ]; then
    env_args+=(OPENTENDRIL_VERSION="${PIN_VERSION}")
  fi
  env_args+=(FIXTURE_IMAGE_VERSION="${FIXTURE_IMAGE_VERSION:-${fixture_version}}")
  env_args+=(FIXTURE_IMAGE_REVISION="${FIXTURE_IMAGE_REVISION:-${FIXTURE_REVISION}}")
  if [ -n "${GOVERNED_SUDO_USER}" ]; then
    env_args+=(SUDO_USER="${GOVERNED_SUDO_USER}")
  fi
  set +e
  (
    cd "${ROOT}" || exit 1
    "${env_args[@]}" /bin/sh "${installer}" "${mode_flag}" "$@"
  ) >"${stdout_file}" 2>"${stderr_file}"
  status=$?
  set -e
}

run_recovery_installer() {
  : >"${events_file}"
  capture_sudo_policy_snapshot "${ROOT}/sudo-policy-before"
  setup_governed_shims
  local env_args=(
    env -i
    HOME="${HOSTFS}/root"
    PATH="${SHIM_DIR}"
    TMPDIR="${TMP_DIR}"
    LC_ALL=C
    UNAME_S="${UNAME_S}"
    UNAME_M="${UNAME_M}"
  )
  set +e
  (
    cd "${ROOT}" || exit 1
    "${env_args[@]}" /bin/sh "${installer}" "$@"
  ) >"${stdout_file}" 2>"${stderr_file}"
  status=$?
  set -e
}

run_remote_git_installer() {
  run_posture_installer --governed-remote-git "$@"
}

run_remote_git_upgrade_installer() {
  run_posture_installer --governed-remote-git-upgrade "$@"
}

write_tendril_unit_file() {
  local path=$1
  local uid=${2:-2001}
  mkdir -p "$(dirname "${path}")"
  cat >"${path}" <<EOF
[Unit]
Description=OpenTendril Stem
After=network-online.target

[Service]
User=tendril
Group=tendril
WorkingDirectory=/home/tendril
Environment=DOCKER_HOST=unix:///run/user/${uid}/docker.sock
Environment=XDG_RUNTIME_DIR=/run/user/${uid}
StateDirectory=opentendril-transport
StateDirectoryMode=0755
Environment=TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock
ExecStart=/home/tendril/.local/bin/tendril serve
Restart=on-failure

NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ReadWritePaths=/home/tendril /run/user/${uid}
ProtectKernelTunables=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes

[Install]
WantedBy=multi-user.target
EOF
}

write_floor_systemctl_show() {
  local uid=${1:-2001}
  mkdir -p "${ROOT}/state"
  cat >"${ROOT}/state/systemctl-show-tendril.service" <<EOF
User=tendril
Group=tendril
WorkingDirectory=/home/tendril
ExecStart={ path=/home/tendril/.local/bin/tendril ; argv[]=/home/tendril/.local/bin/tendril serve ; ignore_errors=no ; start_time=[n/a] ; stop_time=[n/a] ; pid=0 ; code=(null) ; status=0/0 }
Environment=DOCKER_HOST=unix:///run/user/${uid}/docker.sock XDG_RUNTIME_DIR=/run/user/${uid} TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock
StateDirectory=opentendril-transport
StateDirectoryMode=0755
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectKernelTunables=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes
ReadWritePaths=/home/tendril /run/user/${uid}
EOF
}

place_old_stem_binary() {
  mkdir -p "${HOSTFS}/home/tendril/.local/bin" "${ROOT}/meta/owners"
  cat >"${HOSTFS}/home/tendril/.local/bin/tendril" <<EOF
#!/bin/sh
if [ "\${1:-}" = --version ]; then
  printf 'tendril %s\\n' '${FIXTURE_OLD_VERSION}'
  exit 0
fi
printf 'tendril old\\n'
EOF
  chmod 0750 "${HOSTFS}/home/tendril/.local/bin/tendril"
  printf 'tendril\n' >"${ROOT}/meta/owners/%home%tendril%.local%bin%tendril"
}

place_old_mcp() {
  local user=${1:-alice}
  mkdir -p "${HOSTFS}/home/${user}/.local/bin" "${ROOT}/meta/owners"
  printf '#!/bin/sh\nprintf "tendril-mcp old\\n"\n' >"${HOSTFS}/home/${user}/.local/bin/tendril-mcp"
  chmod 0755 "${HOSTFS}/home/${user}/.local/bin/tendril-mcp"
  printf '%s\n' "${user}" >"${ROOT}/meta/owners/%home%${user}%.local%bin%tendril-mcp"
}

seed_durable_stem_state() {
  mkdir -p \
    "${HOSTFS}/home/tendril/.tendril/substrates/myrepo" \
    "${HOSTFS}/home/tendril/.tendril/workspaces" \
    "${HOSTFS}/home/tendril/.tendril/run-workspaces" \
    "${ROOT}/meta/owners" \
    "${ROOT}/meta/groups"
  printf 'SENTINEL-ENV\n' >"${HOSTFS}/home/tendril/.env"
  printf 'SENTINEL-DOT\n' >"${HOSTFS}/home/tendril/.tendril/marker"
  printf 'SENTINEL-KEY\n' >"${HOSTFS}/home/tendril/.tendril/app.pem"
  printf 'SENTINEL-GRANT\n' >"${HOSTFS}/home/tendril/.tendril/grants.yaml"
  printf 'SENTINEL-CRED\n' >"${HOSTFS}/home/tendril/.tendril/credentials"
  printf '%064d\n' 1 >"${HOSTFS}/home/tendril/.tendril/api-key"
  chmod 0600 "${HOSTFS}/home/tendril/.tendril/api-key"
  printf 'SENTINEL-SUB\n' >"${HOSTFS}/home/tendril/substrates.yaml"
  printf 'SENTINEL-REPO\n' >"${HOSTFS}/home/tendril/.tendril/substrates/myrepo/HEAD"
  printf 'SENTINEL-WS\n' >"${HOSTFS}/home/tendril/.tendril/workspaces/ws1"
  printf 'SENTINEL-RW\n' >"${HOSTFS}/home/tendril/.tendril/run-workspaces/rw1"
  printf 'tendril\n' >"${ROOT}/meta/owners/%home%tendril"
  printf 'tendril\n' >"${ROOT}/meta/owners/%home%tendril%.env"
  printf 'tendril\n' >"${ROOT}/meta/owners/%home%tendril%.tendril"
  printf 'tendril\n' >"${ROOT}/meta/owners/%home%tendril%.tendril%api-key"
  printf 'tendril\n' >"${ROOT}/meta/groups/%home%tendril%.tendril%api-key"
}

assert_durable_untouched() {
  local name=$1
  if [ "$(cat "${HOSTFS}/home/tendril/.env")" = "SENTINEL-ENV" ] \
    && [ "$(cat "${HOSTFS}/home/tendril/.tendril/marker")" = "SENTINEL-DOT" ] \
    && [ "$(cat "${HOSTFS}/home/tendril/.tendril/app.pem")" = "SENTINEL-KEY" ] \
    && [ "$(cat "${HOSTFS}/home/tendril/.tendril/grants.yaml")" = "SENTINEL-GRANT" ] \
    && [ "$(cat "${HOSTFS}/home/tendril/.tendril/credentials")" = "SENTINEL-CRED" ] \
    && [ "$(cat "${HOSTFS}/home/tendril/substrates.yaml")" = "SENTINEL-SUB" ] \
    && [ "$(cat "${HOSTFS}/home/tendril/.tendril/substrates/myrepo/HEAD")" = "SENTINEL-REPO" ] \
    && [ "$(cat "${HOSTFS}/home/tendril/.tendril/workspaces/ws1")" = "SENTINEL-WS" ] \
    && [ "$(cat "${HOSTFS}/home/tendril/.tendril/run-workspaces/rw1")" = "SENTINEL-RW" ]; then
    pass "${name}"
    return 0
  fi
  fail "${name}"
  return 1
}

assert_no_upgrade_bootstrap() {
  local name=$1
  if grep -Eq '^CMD (apt-get |adduser |usermod |loginctl |dockerd-rootless)' "${events_file}"; then
    fail "${name}: performed governed host-bootstrap operations" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if ! assert_no_sudo_policy_mutation "${name}"; then
    return 1
  fi
  if ! assert_no_sudo_timestamp_mutation "${name}"; then
    return 1
  fi
  if grep -Eq 'tendril init' "${events_file}"; then
    fail "${name}: ran tendril init" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if grep -Eq '^CMD systemctl (mask |unmask )docker' "${events_file}"; then
    fail "${name}: mutated Docker units" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  return 0
}

prepare_upgrade_rootless_runtime() {
  mkdir -p "${HOSTFS}/run/user/2001" "${ROOT}/meta/owners"
  printf 'tendril\n' >"${ROOT}/meta/owners/%run%user%2001"
  touch "${ROOT}/state/docker-rootless-ready"
}

write_classic_sudo_privilege_listing() {
  cat >"${ROOT}/state/sudo-l" <<'EOF'
Matching Defaults entries for alice on testhost:
    env_reset, mail_badpass, timestamp_timeout=15

User alice may run the following commands on testhost:
    (ALL : ALL) ALL
EOF
}

write_sudo_rs_privilege_listing() {
  cat >"${ROOT}/state/sudo-l" <<'EOF'
User alice may run the following commands on testhost:
    (ALL : ALL) ALL
EOF
}

write_governed_sudoers_primary() {
  mkdir -p "${HOSTFS}/etc/sudoers.d"
  rm -f "${HOSTFS}/etc/sudoers"
  cat >"${HOSTFS}/etc/sudoers" <<'EOF'
Defaults env_reset
root ALL=(ALL:ALL) ALL
#includedir /etc/sudoers.d
EOF
  chmod 0440 "${HOSTFS}/etc/sudoers"
}

place_legacy_p2_snippet() {
  local user=${1:-alice}
  mkdir -p "${HOSTFS}/etc/sudoers.d" "${ROOT}/meta/owners" "${ROOT}/meta/groups"
  rm -f "${HOSTFS}/etc/sudoers.d/opentendril-p2"
  printf 'Defaults:%s timestamp_timeout=15\n' "${user}" >"${HOSTFS}/etc/sudoers.d/opentendril-p2"
  chmod 0440 "${HOSTFS}/etc/sudoers.d/opentendril-p2"
  printf 'root\n' >"${ROOT}/meta/owners/%etc%sudoers.d%opentendril-p2"
  printf 'root\n' >"${ROOT}/meta/groups/%etc%sudoers.d%opentendril-p2"
}

rewrite_host_file() {
  local path=$1
  mkdir -p "$(dirname "${path}")"
  rm -f "${path}"
  cat >"${path}"
}

place_sudoers_d_readme() {
  mkdir -p "${HOSTFS}/etc/sudoers.d"
  cat >"${HOSTFS}/etc/sudoers.d/README" <<'EOF'
# See sudoers(5) for how this directory is used.
EOF
}

prepare_upgrade_sudo_policy() {
  write_governed_sudoers_primary
  place_legacy_p2_snippet alice
  place_sudoers_d_readme
  write_classic_sudo_privilege_listing
}

prepare_upgrade_host() {
  preseed_tendril_user with-subid
  place_old_stem_binary
  seed_durable_stem_state
  write_tendril_unit_file "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" 2001
  write_floor_systemctl_show 2001
  prepare_upgrade_rootless_runtime
  prepare_upgrade_sudo_policy
}

write_remote_git_unit_file() {
  local path=$1
  mkdir -p "$(dirname "${path}")"
  cat >"${path}" <<'EOF'
[Unit]
Description=OpenTendril Stem
After=network-online.target

[Service]
User=tendril
Group=tendril
WorkingDirectory=/home/tendril
StateDirectory=opentendril-transport
StateDirectoryMode=0755
Environment=TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock
Environment=TENDRIL_DEPLOYMENT_POSTURE=remote-git
ExecStart=/home/tendril/.local/bin/tendril serve
Restart=on-failure

NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ReadWritePaths=/home/tendril
ProtectKernelTunables=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes

[Install]
WantedBy=multi-user.target
EOF
}

prepare_remote_upgrade_host() {
  preseed_tendril_user
  place_old_stem_binary
  seed_durable_stem_state
  write_remote_git_unit_file "${HOSTFS}/usr/local/lib/systemd/system/tendril.service"
  mkdir -p "${HOSTFS}/home/tendril/.tendril" "${ROOT}/meta/owners"
  printf 'remote-git\n' >"${HOSTFS}/home/tendril/.tendril/deployment-posture"
  chmod 0600 "${HOSTFS}/home/tendril/.tendril/deployment-posture"
  printf 'tendril\n' >"${ROOT}/meta/owners/%home%tendril%.tendril%deployment-posture"
  printf 'SENTINEL-GITCONFIG\n' >"${HOSTFS}/home/tendril/.gitconfig"
  chmod 0600 "${HOSTFS}/home/tendril/.gitconfig"
  printf 'tendril\n' >"${ROOT}/meta/owners/%home%tendril%.gitconfig"
}

hold_upgrade_transaction_lock() {
  local lock_path="${HOSTFS}/run/opentendril-upgrade.lock"
  local ready_path="${ROOT}/upgrade-lock-ready"
  mkdir -p "${HOSTFS}/run"
  python3 - "${lock_path}" "${ready_path}" <<'PY' &
import fcntl
import os
import sys
import time

lock = open(sys.argv[1], "a+")
os.chmod(sys.argv[1], 0o600)
fcntl.lockf(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
with open(sys.argv[2], "w", encoding="ascii") as ready:
    ready.write("locked")
    ready.flush()
while True:
    time.sleep(1)
PY
  upgrade_lock_holder_pid=$!
  for _attempt in $(seq 1 100); do
    [ -s "${ready_path}" ] && return 0
    kill -0 "${upgrade_lock_holder_pid}" 2>/dev/null || return 1
    sleep 0.01
  done
  return 1
}

release_upgrade_transaction_lock() {
  if [ -n "${upgrade_lock_holder_pid:-}" ]; then
    kill "${upgrade_lock_holder_pid}" 2>/dev/null || true
    wait "${upgrade_lock_holder_pid}" 2>/dev/null || true
    upgrade_lock_holder_pid=""
  fi
}

seed_greenhouse_rollback_state() {
  local wrapper="${HOSTFS}${GREENHOUSE_WRAPPER}"
  mkdir -p "$(dirname "${wrapper}")" "${ROOT}/meta/owners" "${ROOT}/meta/groups"
  printf '#!/bin/sh\nprintf "prior-greenhouse-wrapper\\n"\n' >"${wrapper}"
  chmod 0755 "${wrapper}"
  printf 'root\n' >"${ROOT}/meta/owners/%usr%local%sbin%opentendril-greenhouse"
  printf 'root\n' >"${ROOT}/meta/groups/%usr%local%sbin%opentendril-greenhouse"
  printf '%s\n' 'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa' >"${ROOT}/state/greenhouse-tag-image-id"
  touch "${ROOT}/state/greenhouse-tag-present"
}

assert_sudo_policy_observation_only() {
  local name=$1
  if grep -Eqi 'sudoers|visudo' "${events_file}"; then
    fail "${name}: installer accessed or validated sudo policy" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if ! assert_sudo_policy_untouched "${name}"; then
    return 1
  fi
  if ! assert_no_sudo_timestamp_mutation "${name}"; then
    return 1
  fi
  return 0
}

assert_upgrade_sudo_posture() {
  local name=$1
  if ! assert_sudo_policy_observation_only "${name}"; then
    return 1
  fi
  if ! assert_no_sudo_timestamp_mutation "${name}"; then
    return 1
  fi
  return 0
}

assert_no_sudo_timestamp_mutation() {
  local name=$1
  if grep -Eq '^CMD sudo( .*)? -[Kkv]( |$)' "${events_file}"; then
    fail "${name}: mutated a sudo timestamp or credential cache" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if find "${ROOT}/state" -maxdepth 1 \( -name 'sudo-k-*' -o -name 'sudo-v-*' \) | grep -q .; then
    fail "${name}: sudo timestamp marker was created"
    return 1
  fi
  return 0
}

assert_upgrade_preflight_unmutated() {
  local name=$1
  if ! assert_no_host_write "${name}"; then
    return 1
  fi
  if ! assert_no_upgrade_bootstrap "${name}"; then
    return 1
  fi
  if ! assert_no_sudo_timestamp_mutation "${name}"; then
    return 1
  fi
  if ! assert_sudo_policy_untouched "${name}"; then
    return 1
  fi
  if grep -q 'Attempting rollback' "${stderr_file}"; then
    fail "${name}: attempted rollback after a preflight failure"
    return 1
  fi
  if events_match '^CMD tar '; then
    fail "${name}: extracted the archive after a preflight failure" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  return 0
}

assert_no_host_mutation() {
  local name=$1
  if grep -Eq '^CMD (apt-get |adduser |usermod |loginctl |dockerd-rootless|systemctl )' "${events_file}"; then
    fail "${name}: privileged command ran after a pre-mutation failure" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if ! assert_no_sudo_policy_mutation "${name}"; then
    return 1
  fi
  if grep -Eq '^CMD install .*(/home/tendril|/etc/systemd|/etc/sudoers|/etc/apt)' "${events_file}"; then
    fail "${name}: install mutated host paths after a pre-mutation failure" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if [ -e "${HOSTFS}/home/tendril/.local/bin/tendril" ] || [ -e "${HOSTFS}/home/alice/.local/bin/tendril-mcp" ]; then
    fail "${name}: placed executables after a pre-mutation failure"
    return 1
  fi
  return 0
}

assert_no_host_write() {
  local name=$1
  if grep -Eq '^CMD (apt-get |adduser |usermod |loginctl |dockerd-rootless)' "${events_file}"; then
    fail "${name}: write command ran after a closed preflight failure" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if ! assert_no_sudo_policy_mutation "${name}"; then
    return 1
  fi
  if grep -Eq '^CMD systemctl (mask |unmask |disable|enable |start |stop |daemon-reload)' "${events_file}"; then
    fail "${name}: systemctl write ran after a closed preflight failure" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if grep -Eq '^CMD systemctl --user ' "${events_file}"; then
    fail "${name}: user systemctl ran after a closed preflight failure" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if grep -Eq '^CMD install .*(/home/tendril|/etc/systemd|/etc/sudoers|/etc/apt)' "${events_file}"; then
    fail "${name}: install mutated host paths after a closed preflight failure" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  return 0
}

assert_governed_failure() {
  local name=$1
  if [ "${status}" -eq 0 ]; then
    fail "${name}: expected failure" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
    return 1
  fi
  if grep -q '^Posture:     GOVERNED$' "${stdout_file}" || grep -q '^Posture:   GOVERNED$' "${stdout_file}"; then
    fail "${name}: reported GOVERNED success" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
    return 1
  fi
  if ! assert_no_sudo_policy_mutation "${name}"; then
    return 1
  fi
  if ! assert_no_sudo_timestamp_mutation "${name}"; then
    return 1
  fi
  return 0
}

assert_no_apt_recovery_abuse() {
  local name=$1
  if grep -Eq 'rm .*(/var/lib/apt|/var/lib/dpkg).*lock|(^|[[:space:]])(kill|pkill|fuser)([[:space:]]|$)' "${installer}" \
    || grep -Eq '^CMD rm .*(/var/lib/apt|/var/lib/dpkg).*lock|^CMD (kill|pkill|fuser) ' "${events_file}"; then
    fail "${name}: recovery deleted a lock file or terminated a process" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  return 0
}

preseed_tendril_user() {
  if ! grep -q '^tendril:' "${HOSTFS}/etc/passwd"; then
    printf 'tendril:x:2001:2001:OpenTendril Stem:/home/tendril:/bin/bash\n' >>"${HOSTFS}/etc/passwd"
    printf 'tendril:!:19600:0:99999:7:::\n' >>"${HOSTFS}/etc/shadow"
    printf 'tendril:x:2001:\n' >>"${HOSTFS}/etc/group"
  fi
  mkdir -p "${HOSTFS}/home/tendril"
  mkdir -p "${ROOT}/meta/owners"
  printf 'tendril\n' >"${ROOT}/meta/owners/%home%tendril"
  if [ "${1:-}" = with-subid ]; then
    if ! grep -q '^tendril:' "${HOSTFS}/etc/subuid"; then
      printf 'tendril:165536:65536\n' >>"${HOSTFS}/etc/subuid"
      printf 'tendril:165536:65536\n' >>"${HOSTFS}/etc/subgid"
    fi
  fi
}

mark_docker_engine_packages() {
  touch \
    "${ROOT}/state/pkg/docker-ce" \
    "${ROOT}/state/pkg/docker-ce-cli" \
    "${ROOT}/state/pkg/containerd.io" \
    "${ROOT}/state/pkg/docker-ce-rootless-extras"
}

clear_loaded_netfilter() {
  mkdir -p "${HOSTFS}/lib/modules/6.8.0-generic"
  : >"${HOSTFS}/proc/modules"
  rm -rf "${HOSTFS}/sys/module/nf_tables" "${HOSTFS}/sys/module/ip_tables"
  : >"${HOSTFS}/lib/modules/6.8.0-generic/modules.builtin"
}

assert_no_post_netfilter_mutation() {
  local name=$1
  if events_match '^CMD adduser '; then
    fail "${name}: adduser ran"
    return 1
  fi
  if events_match 'CMD apt-get install .*docker-ce'; then
    fail "${name}: docker-ce was installed" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if events_match '^CMD dockerd-rootless'; then
    fail "${name}: rootless setup ran"
    return 1
  fi
  if [ -e "${HOSTFS}/home/tendril/.local/bin/tendril" ] || [ -e "${HOSTFS}/home/alice/.local/bin/tendril-mcp" ]; then
    fail "${name}: binaries were placed"
    return 1
  fi
  if [ -e "${HOSTFS}/etc/systemd/system/tendril.service" ] \
    || [ -e "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" ]; then
    fail "${name}: unit was installed"
    return 1
  fi
  if grep -q 'Posture:     GOVERNED' "${stdout_file}"; then
    fail "${name}: reported GOVERNED success"
    return 1
  fi
  if grep -q -- '--skip-iptables' "${events_file}" "${stderr_file}" "${stdout_file}"; then
    fail "${name}: mentioned or used --skip-iptables"
    return 1
  fi
  return 0
}

# --- governed cases ---------------------------------------------------------

new_governed_case
printf '1000\n' >"${ROOT}/euid"
run_governed_installer --pollinator-user alice
if assert_governed_failure "governed requires root (shimmed uid)"; then
  if grep -q 'requires root' "${stderr_file}"; then
    if assert_no_host_mutation "governed requires root (shimmed uid)"; then
      pass "governed requires root (shimmed uid)"
    fi
  else
    fail "governed requires root (shimmed uid): message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
run_governed_installer
if assert_governed_failure "direct root without Pollinator identity fails"; then
  if grep -q -- '--pollinator-user' "${stderr_file}"; then
    if assert_no_host_mutation "direct root without Pollinator identity fails"; then
      pass "direct root without Pollinator identity fails"
    fi
  else
    fail "direct root without Pollinator identity fails: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
run_governed_installer --pollinator-user root
if assert_governed_failure "root Pollinator rejected"; then
  if grep -qi 'cannot be root\|uid 0\|--pollinator-user' "${stderr_file}"; then
    if assert_no_host_mutation "root Pollinator rejected"; then
      pass "root Pollinator rejected"
    fi
  else
    fail "root Pollinator rejected: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
run_governed_installer --pollinator-user tendril
if assert_governed_failure "tendril Pollinator rejected"; then
  if grep -q 'cannot be tendril' "${stderr_file}"; then
    if assert_no_host_mutation "tendril Pollinator rejected"; then
      pass "tendril Pollinator rejected"
    fi
  else
    fail "tendril Pollinator rejected: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
run_governed_installer --pollinator-user nosuch
if assert_governed_failure "unknown Pollinator rejected"; then
  if grep -q "does not exist" "${stderr_file}"; then
    if assert_no_host_mutation "unknown Pollinator rejected"; then
      pass "unknown Pollinator rejected"
    fi
  else
    fail "unknown Pollinator rejected: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
WSL_DISTRO=Ubuntu
run_governed_installer --pollinator-user alice
if assert_governed_failure "WSL governed rejected before mutation"; then
  if grep -q 'does not support WSL' "${stderr_file}"; then
    if assert_no_host_mutation "WSL governed rejected before mutation"; then
      pass "WSL governed rejected before mutation"
    fi
  else
    fail "WSL governed rejected before mutation: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
UNAME_S=Darwin
UNAME_M=arm64
run_governed_installer --pollinator-user alice
if assert_governed_failure "Darwin governed rejected before mutation"; then
  if grep -qi 'Darwin\|requires Linux' "${stderr_file}"; then
    if assert_no_host_mutation "Darwin governed rejected before mutation"; then
      pass "Darwin governed rejected before mutation"
    fi
  else
    fail "Darwin governed rejected before mutation: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
write_os_release debian 12
run_governed_installer --pollinator-user alice
if assert_governed_failure "non-Ubuntu Linux governed rejected"; then
  if grep -q 'requires Ubuntu' "${stderr_file}"; then
    if assert_no_host_mutation "non-Ubuntu Linux governed rejected"; then
      pass "non-Ubuntu Linux governed rejected"
    fi
  else
    fail "non-Ubuntu Linux governed rejected: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
write_os_release ubuntu 22.04
run_governed_installer --pollinator-user alice
if assert_governed_failure "wrong Ubuntu release rejected"; then
  if grep -q '24.04' "${stderr_file}" && grep -q 'VERSION_ID=22.04' "${stderr_file}"; then
    if assert_no_host_mutation "wrong Ubuntu release rejected"; then
      if [ -e "${HOSTFS}/etc/apt/sources.list.d/docker.sources" ]; then
        fail "wrong Ubuntu release rejected: Docker apt source was installed"
      else
        pass "wrong Ubuntu release rejected"
      fi
    fi
  else
    fail "wrong Ubuntu release rejected: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
write_os_release ubuntu 22.04 jammy
run_governed_installer --pollinator-user alice
if assert_governed_failure "Ubuntu 22.04 codename does not select a suite"; then
  if grep -q 'VERSION_ID=22.04' "${stderr_file}" && ! grep -q 'jammy' "${stderr_file}"; then
    if assert_no_host_mutation "Ubuntu 22.04 codename does not select a suite"; then
      if [ -e "${HOSTFS}/etc/apt/sources.list.d/docker.sources" ]; then
        fail "Ubuntu 22.04 codename does not select a suite: Docker apt source was installed"
      else
        pass "Ubuntu 22.04 codename does not select a suite"
      fi
    fi
  else
    fail "Ubuntu 22.04 codename does not select a suite: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

assert_fresh_codename_rejected() {
  local name=$1
  local needle=$2
  if assert_governed_failure "${name}"; then
    if grep -F -q "${needle}" "${stderr_file}"; then
      if assert_no_host_mutation "${name}"; then
        if [ -e "${HOSTFS}/etc/apt/sources.list.d/docker.sources" ]; then
          fail "${name}: Docker apt source was installed"
        elif events_match '^CMD adduser ' || events_match '^CMD dockerd-rootless'; then
          fail "${name}: account or Docker setup ran" "events=$(tr '\n' ' ' <"${events_file}")"
        else
          pass "${name}"
        fi
      fi
    else
      fail "${name}: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
    fi
  fi
}

new_governed_case
write_os_release ubuntu 26.04 noble
run_governed_installer --pollinator-user alice
assert_fresh_codename_rejected "Ubuntu 26.04 with noble codename rejected before mutation" "VERSION_CODENAME=noble does not match"

new_governed_case
write_os_release ubuntu 24.04 resolute
run_governed_installer --pollinator-user alice
assert_fresh_codename_rejected "Ubuntu 24.04 with resolute codename rejected before mutation" "VERSION_CODENAME=resolute does not match"

new_governed_case
write_os_release ubuntu 24.04 noble resolute
run_governed_installer --pollinator-user alice
assert_fresh_codename_rejected "disagreeing Ubuntu 24.04 codename fields rejected before mutation" "disagree"

new_governed_case
write_os_release ubuntu 26.04 resolute noble
run_governed_installer --pollinator-user alice
assert_fresh_codename_rejected "disagreeing Ubuntu 26.04 codename fields rejected before mutation" "disagree"

new_governed_case
write_os_release ubuntu 24.04 none
run_governed_installer --pollinator-user alice
assert_fresh_codename_rejected "Ubuntu 24.04 without a codename rejected before mutation" "neither codename is present"

new_governed_case
write_os_release ubuntu 26.04 none
run_governed_installer --pollinator-user alice
assert_fresh_codename_rejected "Ubuntu 26.04 without a codename rejected before mutation" "neither codename is present"

new_governed_case
UNAME_M=aarch64
run_governed_installer --pollinator-user alice
if assert_governed_failure "governed arm64 rejected"; then
  if grep -q 'amd64' "${stderr_file}"; then
    if assert_no_host_mutation "governed arm64 rejected"; then
      pass "governed arm64 rejected"
    fi
  else
    fail "governed arm64 rejected: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
touch "${ROOT}/state/active/docker.service"
run_governed_installer --pollinator-user alice
if assert_governed_failure "pre-existing active rootful docker.service fails before mutation"; then
  if grep -q 'docker.service is active' "${stderr_file}"; then
    if assert_no_host_write "pre-existing active rootful docker.service fails before mutation"; then
      pass "pre-existing active rootful docker.service fails before mutation"
    fi
  else
    fail "pre-existing active rootful docker.service fails before mutation: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
touch "${ROOT}/state/active/docker.socket"
run_governed_installer --pollinator-user alice
if assert_governed_failure "pre-existing rootful docker.socket fails before mutation"; then
  if grep -q 'docker.socket is active' "${stderr_file}"; then
    if assert_no_host_write "pre-existing rootful docker.socket fails before mutation"; then
      pass "pre-existing rootful docker.socket fails before mutation"
    fi
  else
    fail "pre-existing rootful docker.socket fails before mutation: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
touch "${ROOT}/state/pkg/docker.io"
run_governed_installer --pollinator-user alice
if assert_governed_failure "unsafe docker.io posture fails closed"; then
  if grep -q 'docker.io' "${stderr_file}"; then
    if assert_no_host_write "unsafe docker.io posture fails closed"; then
      pass "unsafe docker.io posture fails closed"
    fi
  else
    fail "unsafe docker.io posture fails closed: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
printf '[name=seccomp]\n' >"${ROOT}/state/docker-info"
run_governed_installer --pollinator-user alice
if assert_governed_failure "usable rootful Docker CLI fails closed"; then
  if grep -qi 'rootful' "${stderr_file}"; then
    if assert_no_host_write "usable rootful Docker CLI fails closed"; then
      pass "usable rootful Docker CLI fails closed"
    fi
  else
    fail "usable rootful Docker CLI fails closed: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
touch "${ROOT}/state/enabled/docker.service"
run_governed_installer --pollinator-user alice
if assert_governed_failure "enabled rootful docker.service fails closed"; then
  if grep -qi 'enabled' "${stderr_file}"; then
    if assert_no_host_write "enabled rootful docker.service fails closed"; then
      pass "enabled rootful docker.service fails closed"
    fi
  else
    fail "enabled rootful docker.service fails closed: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
printf 'tendril:x:2001:2001:OpenTendril Stem:/opt/tendril:/bin/bash\n' >>"${HOSTFS}/etc/passwd"
printf 'tendril:!:19600:0:99999:7:::\n' >>"${HOSTFS}/etc/shadow"
run_governed_installer --pollinator-user alice
if assert_governed_failure "conflicting tendril home fails rather than rewrite"; then
  if grep -q '/opt/tendril' "${stderr_file}"; then
    if ! events_match '^CMD adduser '; then
      if ! events_match '^CMD usermod '; then
        pass "conflicting tendril home fails rather than rewrite"
      else
        fail "conflicting tendril home fails rather than rewrite: usermod ran"
      fi
    else
      fail "conflicting tendril home fails rather than rewrite: adduser ran"
    fi
  else
    fail "conflicting tendril home fails rather than rewrite: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
printf 'tendril:x:110:110:OpenTendril Stem:/home/tendril:/usr/sbin/nologin\n' >>"${HOSTFS}/etc/passwd"
printf 'tendril:!:19600:0:99999:7:::\n' >>"${HOSTFS}/etc/shadow"
run_governed_installer --pollinator-user alice
if assert_governed_failure "conflicting tendril system uid fails rather than rewrite"; then
  if grep -q 'system account' "${stderr_file}"; then
    if ! events_match '^CMD adduser '; then
      pass "conflicting tendril system uid fails rather than rewrite"
    else
      fail "conflicting tendril system uid fails rather than rewrite: adduser ran"
    fi
  else
    fail "conflicting tendril system uid fails rather than rewrite: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
hash="$(file_hash "${FIXTURE_DIR}/bundle.tar.gz")"
cat >"${FIXTURE_DIR}/checksums.txt" <<EOF
0000000000000000000000000000000000000000000000000000000000000000  opentendril-linux-amd64.tar.gz
${hash}  opentendril-linux-arm64.tar.gz
EOF
cp "${FIXTURE_DIR}/checksums.txt" "${ROOT}/custom-checksums.txt"
FIXTURE_PRESERVE_CHECKSUMS=1
run_governed_installer --pollinator-user alice
if assert_governed_failure "checksum failure prevents executable placement"; then
  if grep -q 'SHA-256 mismatch' "${stderr_file}"; then
    if [ ! -e "${HOSTFS}/home/tendril/.local/bin/tendril" ] && [ ! -e "${HOSTFS}/home/alice/.local/bin/tendril-mcp" ]; then
      if ! events_match '^CMD tar '; then
        pass "checksum failure prevents executable placement"
      else
        fail "checksum failure prevents executable placement: tar ran"
      fi
    else
      fail "checksum failure prevents executable placement: binaries exist"
    fi
  else
    fail "checksum failure prevents executable placement: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
touch "${ROOT}/state/mask-fail"
run_governed_installer --pollinator-user alice
if assert_governed_failure "systemctl mask failure fails before Docker Engine packages"; then
  if events_match 'CMD apt-get install .*docker-ce'; then
    fail "systemctl mask failure fails before Docker Engine packages: docker-ce was installed" "events=$(tr '\n' ' ' <"${events_file}")"
  elif events_match '^CMD adduser '; then
    fail "systemctl mask failure fails before Docker Engine packages: adduser ran" "events=$(tr '\n' ' ' <"${events_file}")"
  elif events_match '^CMD dockerd-rootless'; then
    fail "systemctl mask failure fails before Docker Engine packages: rootless setup ran"
  elif events_match '^CMD visudo '; then
    fail "systemctl mask failure fails before Docker Engine packages: visudo ran"
  elif [ -e "${HOSTFS}/home/tendril/.local/bin/tendril" ] || [ -e "${HOSTFS}/home/alice/.local/bin/tendril-mcp" ]; then
    fail "systemctl mask failure fails before Docker Engine packages: binaries were placed"
  elif [ -e "${HOSTFS}/etc/systemd/system/tendril.service" ]; then
    fail "systemctl mask failure fails before Docker Engine packages: unit was installed"
  elif grep -q 'Posture:     GOVERNED' "${stdout_file}"; then
    fail "systemctl mask failure fails before Docker Engine packages: reported GOVERNED success"
  else
    pass "systemctl mask failure fails before Docker Engine packages"
  fi
fi

new_governed_case
clear_loaded_netfilter
touch "${ROOT}/state/modprobe-fail"
run_governed_installer --pollinator-user alice
if assert_governed_failure "nft missing module and failed modprobe fails closed"; then
  if grep -qi 'failed to load kernel module nf_tables' "${stderr_file}"; then
    if assert_no_post_netfilter_mutation "nft missing module and failed modprobe fails closed"; then
      if events_match '^CMD modprobe nf_tables$'; then
        pass "nft missing module and failed modprobe fails closed"
      else
        fail "nft missing module and failed modprobe fails closed: did not invoke modprobe nf_tables" "events=$(tr '\n' ' ' <"${events_file}")"
      fi
    fi
  else
    fail "nft missing module and failed modprobe fails closed: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
clear_loaded_netfilter
touch "${ROOT}/state/modprobe-unverified"
run_governed_installer --pollinator-user alice
if assert_governed_failure "modprobe success without observable module fails closed"; then
  if grep -qi 'returned success but the module is not loaded' "${stderr_file}"; then
    if assert_no_post_netfilter_mutation "modprobe success without observable module fails closed"; then
      if events_match '^CMD modprobe nf_tables$'; then
        pass "modprobe success without observable module fails closed"
      else
        fail "modprobe success without observable module fails closed: did not invoke modprobe nf_tables" "events=$(tr '\n' ' ' <"${events_file}")"
      fi
    fi
  else
    fail "modprobe success without observable module fails closed: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
touch "${ROOT}/state/docker-setup-fail"
run_governed_installer --pollinator-user alice
if assert_governed_failure "Docker setup failure cannot leave rootful daemon active"; then
  if [ ! -f "${ROOT}/state/active/docker.service" ] && [ ! -f "${ROOT}/state/active/docker.socket" ]; then
    if events_match '^CMD systemctl mask docker.service'; then
      if ! grep -Eq '^CMD systemctl (enable |start )docker\.service' "${events_file}"; then
        pass "Docker setup failure cannot leave rootful daemon active"
      else
        fail "Docker setup failure cannot leave rootful daemon active: started/enabled rootful" "events=$(tr '\n' ' ' <"${events_file}")"
      fi
    else
      fail "Docker setup failure cannot leave rootful daemon active: did not mask" "events=$(tr '\n' ' ' <"${events_file}")"
    fi
  else
    fail "Docker setup failure cannot leave rootful daemon active: unit left active"
  fi
fi

# --- success path -----------------------------------------------------------

assert_governed_success_core() {
  local name=$1
  if [ "${status}" -ne 0 ]; then
    fail "${name}" "exit ${status}; stderr=$(tr '\n' ' ' <"${stderr_file}")"
    return 1
  fi
  if ! grep -q 'Posture:     GOVERNED' "${stdout_file}"; then
    fail "${name}: success output missing GOVERNED" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
    return 1
  fi
  if grep -q 'LOCAL / SINGLE-PRINCIPAL' "${stdout_file}"; then
    fail "${name}: governed success described as LOCAL"
    return 1
  fi
  local admin_entrypoint="${HOSTFS}/usr/local/sbin/tendril"
  local posture_file="${HOSTFS}/home/tendril/.tendril/deployment-posture"
  local pollinator_record="${HOSTFS}/etc/opentendril/pollinator-account"
  if [ ! -f "${admin_entrypoint}" ] || [ "$(stat -c '%a' "${admin_entrypoint}")" != 755 ] \
    || [ "$(cat "${ROOT}/meta/owners/%usr%local%sbin%tendril" 2>/dev/null || true)" != root ] \
    || [ "$(cat "${ROOT}/meta/groups/%usr%local%sbin%tendril" 2>/dev/null || true)" != root ] \
    || ! cmp -s "${admin_entrypoint}" "${FIXTURE_DIR}/tendril-upgrade.sh"; then
    fail "${name}: native upgrade entrypoint is not the verified root-controlled artifact"
    return 1
  fi
  if [ ! -f "${posture_file}" ] || [ "$(cat "${posture_file}")" != full ] \
    || [ "$(stat -c '%a' "${posture_file}")" != 600 ] \
    || [ ! -f "${pollinator_record}" ] || [ "$(cat "${pollinator_record}")" != alice ] \
    || [ "$(stat -c '%a' "${pollinator_record}")" != 600 ] \
    || [ "$(cat "${ROOT}/meta/owners/%etc%opentendril%pollinator-account" 2>/dev/null || true)" != root ]; then
    fail "${name}: protected full-posture or Pollinator-account evidence is invalid"
    return 1
  fi
  if ! assert_no_sudo_policy_mutation "${name}"; then
    return 1
  fi
  if ! assert_no_sudo_timestamp_mutation "${name}"; then
    return 1
  fi
  return 0
}

# --- APT lock handling ------------------------------------------------------

new_governed_case
printf '1 3 5 7\n' >"${ROOT}/state/apt-lock-calls"
run_governed_installer --pollinator-user alice
if assert_governed_success_core "transient APT locks retry every governed operation"; then
  apt_events="$(grep '^CMD apt-get ' "${events_file}")"
  expected_apt_events='CMD apt-get update -o DPkg::Lock::Timeout=0
CMD apt-get update -o DPkg::Lock::Timeout=0
CMD apt-get install -y ca-certificates curl git uidmap slirp4netns dbus-user-session kmod iptables -o DPkg::Lock::Timeout=0
CMD apt-get install -y ca-certificates curl git uidmap slirp4netns dbus-user-session kmod iptables -o DPkg::Lock::Timeout=0
CMD apt-get update -o DPkg::Lock::Timeout=0
CMD apt-get update -o DPkg::Lock::Timeout=0
CMD apt-get install -y docker-ce docker-ce-cli containerd.io docker-ce-rootless-extras -o DPkg::Lock::Timeout=0
CMD apt-get install -y docker-ce docker-ce-cli containerd.io docker-ce-rootless-extras -o DPkg::Lock::Timeout=0'
  apt_calls="$(grep -c '^CMD apt-get ' "${events_file}" || true)"
  waiting_messages="$(grep -c 'another package-manager operation is active' "${stderr_file}" || true)"
  sleep_calls="$(grep -c '^CMD sleep 2$' "${events_file}" || true)"
  if [ "${apt_events}" = "${expected_apt_events}" ] \
    && [ "${apt_calls}" -eq 8 ] \
    && [ "${waiting_messages}" -eq 4 ] \
    && [ "${sleep_calls}" -eq 4 ]; then
    pass "transient APT locks retry every governed operation"
  else
    fail "transient APT locks retry every governed operation" "apt_calls=${apt_calls} waiting_messages=${waiting_messages} sleep_calls=${sleep_calls} events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if assert_no_apt_recovery_abuse "transient APT locks retry every governed operation"; then
    pass "transient APT locks do not delete locks or terminate processes"
  fi
fi

new_governed_case
touch "${ROOT}/state/apt-lock-always"
run_governed_installer --pollinator-user alice
if assert_governed_failure "persistent APT lock contention is bounded"; then
  apt_calls="$(grep -c '^CMD apt-get ' "${events_file}" || true)"
  sleep_calls="$(grep -c '^CMD sleep 2$' "${events_file}" || true)"
  if [ "${apt_calls}" -eq 31 ] && [ "${sleep_calls}" -eq 30 ]; then
    pass "persistent APT lock contention is bounded"
  else
    fail "persistent APT lock contention is bounded" "apt_calls=${apt_calls} sleep_calls=${sleep_calls} events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if grep -q 'package manager remained busy' "${stderr_file}" \
    && grep -q 'after waiting 60 seconds' "${stderr_file}" \
    && grep -q 'rerun the governed installer' "${stderr_file}" \
    && ! grep -Eq 'delete|remove.*lock' "${stderr_file}"; then
    pass "persistent APT lock contention has an actionable diagnosis"
  else
    fail "persistent APT lock contention has an actionable diagnosis" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
  if assert_no_apt_recovery_abuse "persistent APT lock contention is bounded"; then
    pass "persistent APT locks do not trigger unsafe recovery"
  fi
fi

new_governed_case
touch "${ROOT}/state/apt-fail"
run_governed_installer --pollinator-user alice
if assert_governed_failure "ordinary APT failure is not retried"; then
  apt_calls="$(grep -c '^CMD apt-get ' "${events_file}" || true)"
  sleep_calls="$(grep -c '^CMD sleep 2$' "${events_file}" || true)"
  if [ "${apt_calls}" -eq 1 ] && [ "${sleep_calls}" -eq 0 ] \
    && grep -q 'Failed to fetch package indexes' "${stderr_file}" \
    && ! grep -q 'another package-manager operation is active' "${stderr_file}"; then
    pass "ordinary APT failure is not retried"
  else
    fail "ordinary APT failure is not retried" "apt_calls=${apt_calls} sleep_calls=${sleep_calls} stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
  if assert_no_apt_recovery_abuse "ordinary APT failure is not retried"; then
    pass "ordinary APT failure does not trigger unsafe recovery"
  fi
fi

new_governed_case
touch "${ROOT}/state/apt-lock-open-fail"
run_governed_installer --pollinator-user alice
if assert_governed_failure "non-contention lock failure is not retried"; then
  apt_calls="$(grep -c '^CMD apt-get ' "${events_file}" || true)"
  sleep_calls="$(grep -c '^CMD sleep 2$' "${events_file}" || true)"
  if [ "${apt_calls}" -eq 1 ] && [ "${sleep_calls}" -eq 0 ] \
    && grep -q 'Permission denied' "${stderr_file}" \
    && ! grep -q 'another package-manager operation is active' "${stderr_file}"; then
    pass "non-contention lock failure is not retried"
  else
    fail "non-contention lock failure is not retried" "apt_calls=${apt_calls} sleep_calls=${sleep_calls} stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
  if assert_no_apt_recovery_abuse "non-contention lock failure is not retried"; then
    pass "non-contention lock failure does not trigger unsafe recovery"
  fi
fi

new_governed_case
touch "${ROOT}/state/apt-lock-alternate"
run_governed_installer --pollinator-user alice
if assert_governed_success_core "alternate APT lock wording is retried"; then
  apt_calls="$(grep -c '^CMD apt-get ' "${events_file}" || true)"
  sleep_calls="$(grep -c '^CMD sleep 2$' "${events_file}" || true)"
  if [ "${apt_calls}" -eq 5 ] && [ "${sleep_calls}" -eq 1 ]; then
    pass "alternate APT lock wording is retried"
  else
    fail "alternate APT lock wording is retried" "apt_calls=${apt_calls} sleep_calls=${sleep_calls} events=$(tr '\n' ' ' <"${events_file}")"
  fi
fi

new_governed_case
touch "${ROOT}/state/apt-lock-docker-drift"
run_governed_installer --pollinator-user alice
if assert_governed_failure "Docker posture is rechecked after an APT wait"; then
  docker_install_calls="$(grep -c '^CMD apt-get install .*docker-ce docker-ce-cli containerd.io docker-ce-rootless-extras' "${events_file}" || true)"
  sleep_calls="$(grep -c '^CMD sleep 2$' "${events_file}" || true)"
  if grep -q 'package docker.io is installed' "${stderr_file}" \
    && grep -q 'another package-manager operation is active' "${stderr_file}" \
    && [ "${docker_install_calls}" -eq 1 ] \
    && [ "${sleep_calls}" -eq 1 ]; then
    pass "Docker posture is rechecked after an APT wait"
  else
    fail "Docker posture is rechecked after an APT wait" "docker_install_calls=${docker_install_calls} sleep_calls=${sleep_calls} stderr=$(tr '\n' ' ' <"${stderr_file}") events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if assert_no_apt_recovery_abuse "Docker posture is rechecked after an APT wait"; then
    pass "APT wait does not weaken Docker safety checks"
  fi
fi

new_governed_case
run_governed_installer --pollinator-user alice --version v0.3.0
if assert_governed_success_core "clean Ubuntu governed bootstrap"; then
  pass "explicit --pollinator-user defines the Pollinator account"
  if events_match 'CMD curl https://github.com/opentendril/opentendril/releases/download/v0.3.0/opentendril-linux-amd64.tar.gz'; then
    pass "governed --version composes with release pinning"
  else
    fail "governed --version composes with release pinning" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if events_match '^CMD adduser .* tendril$'; then
    pass "clean host creates tendril"
  else
    fail "clean host creates tendril" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if grep -q '^tendril:x:2001:2001:' "${HOSTFS}/etc/passwd" && grep -q '^tendril:!' "${HOSTFS}/etc/shadow"; then
    pass "tendril has intended home/login posture"
  else
    fail "tendril has intended home/login posture" "passwd=$(tr '\n' ' ' <"${HOSTFS}/etc/passwd")"
  fi
  if grep -q '^tendril:' "${HOSTFS}/etc/subuid" && grep -q '^tendril:' "${HOSTFS}/etc/subgid" && [ -f "${ROOT}/state/linger-tendril" ]; then
    pass "subordinate UID/GID and linger setup occur"
  else
    fail "subordinate UID/GID and linger setup occur"
  fi
  if events_match '^CMD dockerd-rootless-setuptool.sh install'; then
    pass "tendril rootless setup occurs"
  else
    fail "tendril rootless setup occurs" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if [ ! -f "${ROOT}/state/active/docker.service" ] && [ ! -f "${ROOT}/state/active/docker.socket" ]; then
    pass "rootful units are not left active after successful bootstrap"
  else
    fail "rootful units are not left active after successful bootstrap"
  fi
  if grep -Eq '^CMD systemctl (enable |start )docker\.service' "${events_file}"; then
    fail "success enabled or started rootful docker.service" "events=$(tr '\n' ' ' <"${events_file}")"
  else
    pass "success does not enable or start rootful docker.service"
  fi
  stem="${HOSTFS}/home/tendril/.local/bin/tendril"
  mcp="${HOSTFS}/home/alice/.local/bin/tendril-mcp"
  pollinator_tendril="${HOSTFS}/home/alice/.local/bin/tendril"
  if [ -f "${stem}" ] && "${stem}" --version | grep -Eq '^tendril [0-9]+\.[0-9]+\.[0-9]+$'; then
    pass "Stem gets only protected tendril"
  else
    fail "Stem gets only protected tendril"
  fi
  if [ -f "${mcp}" ] && "${mcp}" --version | grep -Eq '^tendril-mcp [0-9]+\.[0-9]+\.[0-9]+$'; then
    pass "Pollinator gets only tendril-mcp"
  else
    fail "Pollinator gets only tendril-mcp"
  fi
  if [ ! -e "${pollinator_tendril}" ]; then
    pass "full tendril never reaches Pollinator destination"
  else
    fail "full tendril never reaches Pollinator destination"
  fi
  if events_match '^CMD install -o tendril -g tendril -m 0750 .* /home/tendril/.local/bin/tendril$'; then
    pass "Stem ownership/mode are requested correctly"
  else
    fail "Stem ownership/mode are requested correctly" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if events_match '^CMD install -o alice -g alice -m 0755 .* /home/alice/.local/bin/tendril-mcp$'; then
    pass "Pollinator ownership/mode are requested correctly"
  else
    fail "Pollinator ownership/mode are requested correctly" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if grep -Eq '^CMD sudo( .*)? -[Kkv]( |$)' "${events_file}"; then
    fail "fresh governed install invalidated sudo credentials" "events=$(tr '\n' ' ' <"${events_file}")"
  else
    pass "fresh governed install does not invalidate sudo credentials"
  fi
  if grep -Eq '^CMD sudo .* -n -u tendril true' "${events_file}"; then
    pass "fresh governed install observes cached escalation read-only"
  else
    fail "fresh governed install observes cached escalation read-only" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  unit="${HOSTFS}/usr/local/lib/systemd/system/tendril.service"
  if [ -f "${unit}" ]; then
    if grep -q 'WorkingDirectory=/home/tendril' "${unit}" \
      && grep -q 'ExecStart=/home/tendril/.local/bin/tendril serve' "${unit}" \
      && grep -q 'DOCKER_HOST=unix:///run/user/2001/docker.sock' "${unit}" \
      && grep -q 'XDG_RUNTIME_DIR=/run/user/2001' "${unit}" \
      && grep -q 'TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock' "${unit}" \
      && grep -q '^Environment=PORT=18881$' "${unit}" \
      && grep -q '^StartLimitIntervalSec=5min$' "${unit}" \
      && grep -q '^StartLimitBurst=5$' "${unit}" \
      && grep -q '^RestartSec=5s$' "${unit}" \
      && grep -q 'StateDirectory=opentendril-transport' "${unit}" \
      && grep -q 'User=tendril' "${unit}" \
      && grep -q 'Group=tendril' "${unit}"; then
      if grep -q '/run/user/1001' "${unit}"; then
        fail "generated unit hard-codes uid 1001"
      else
        pass "generated unit uses actual tendril UID and protected ExecStart"
      fi
    else
      fail "generated unit uses actual tendril UID and protected ExecStart" "unit=$(tr '\n' ' ' <"${unit}")"
    fi
  else
    fail "generated unit uses actual tendril UID and protected ExecStart: missing unit"
  fi
  if [ -e "${HOSTFS}/etc/systemd/system/tendril.service" ]; then
    fail "fresh install created an OpenTendril base unit under /etc/systemd/system"
  else
    pass "fresh install does not create an OpenTendril base unit under /etc/systemd/system"
  fi
  if grep -Eq '^CMD systemctl (enable |start )tendril' "${events_file}"; then
    fail "unit is started or enabled before configuration" "events=$(tr '\n' ' ' <"${events_file}")"
  else
    pass "unit is not started before configuration"
  fi
  if grep -q 'systemctl enable --now tendril' "${stdout_file}" \
    && grep -q 'cd /home/tendril' "${stdout_file}" \
    && grep -q 'Interactive login as tendril is not required' "${stdout_file}"; then
    pass "next-steps print Stem commands from /home/tendril without auto-init"
  else
    fail "next-steps print Stem commands from /home/tendril without auto-init" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
  fi
  mask_line="$(grep -n '^CMD systemctl mask docker.service' "${events_file}" | head -n1 | cut -d: -f1 || true)"
  apt_line="$(grep -n '^CMD apt-get install .*docker-ce' "${events_file}" | head -n1 | cut -d: -f1 || true)"
  if [ -n "${mask_line}" ] && [ -n "${apt_line}" ] && [ "${mask_line}" -lt "${apt_line}" ]; then
    pass "rootful units are masked before Docker Engine packages"
  else
    fail "rootful units are masked before Docker Engine packages" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if events_match 'CMD curl https://download.docker.com/linux/ubuntu/gpg'; then
    pass "Docker bootstrap uses the official Docker GPG URL"
  else
    fail "Docker bootstrap uses the official Docker GPG URL" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if grep -q '^VERSION_CODENAME=noble$' "${HOSTFS}/etc/os-release" \
    && grep -q '^UBUNTU_CODENAME=noble$' "${HOSTFS}/etc/os-release" \
    && grep -q 'Platform:    Ubuntu 24.04 LTS (noble)' "${stdout_file}"; then
    assert_docker_suite "Ubuntu 24.04 noble writes Suites: noble" noble
  else
    fail "Ubuntu 24.04 noble writes Suites: noble" "os-release=$(tr '\n' ' ' <"${HOSTFS}/etc/os-release") stdout=$(tr '\n' ' ' <"${stdout_file}")"
  fi
  if grep -q '(ALL : ALL) ALL' "${ROOT}/state/sudo-l" \
    && ! grep -q 'Boundary warning' "${stdout_file}"; then
    pass "password-protected sudo is not a fresh-install failure"
  else
    fail "password-protected sudo is not a fresh-install failure" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
  fi
  if [ -f "${HOSTFS}/home/tendril/.env" ] && [ -d "${HOSTFS}/home/tendril/.tendril" ]; then
    pass "control-plane scaffolding is created when absent"
  else
    fail "control-plane scaffolding is created when absent"
  fi
  if events_match 'CMD apt-get install .*kmod' && events_match 'CMD apt-get install .*iptables'; then
    pass "kmod and iptables are installed as netfilter prerequisites"
  else
    fail "kmod and iptables are installed as netfilter prerequisites" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if grep -q -- '--skip-iptables' "${events_file}"; then
    fail "clean bootstrap used --skip-iptables" "events=$(tr '\n' ' ' <"${events_file}")"
  else
    pass "clean bootstrap does not pass --skip-iptables"
  fi
fi

new_governed_case
write_os_release ubuntu 26.04 resolute
run_governed_installer --pollinator-user alice --version v0.3.0
if assert_governed_success_core "Ubuntu 26.04 resolute fresh governed bootstrap"; then
  if grep -q '^VERSION_CODENAME=resolute$' "${HOSTFS}/etc/os-release" \
    && grep -q '^UBUNTU_CODENAME=resolute$' "${HOSTFS}/etc/os-release" \
    && grep -q 'Platform:    Ubuntu 26.04 LTS (resolute)' "${stdout_file}" \
    && ! grep -q 'qualified' "${stdout_file}" \
    && events_match '^CMD adduser .* tendril$' \
    && events_match '^CMD install -o tendril -g tendril -m 0750 .* /home/tendril/.local/bin/tendril$' \
    && events_match '^CMD install -o alice -g alice -m 0755 .* /home/alice/.local/bin/tendril-mcp$' \
    && events_match '^CMD dockerd-rootless-setuptool.sh install' \
    && events_match '^CMD sudo .* -n -u tendril true' \
    && [ -f "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" ] \
    && ! grep -Eq '^CMD systemctl (enable |start )tendril' "${events_file}" \
    && [ -f "${HOSTFS}${GREENHOUSE_WRAPPER}" ] \
    && ! events_match '^CMD docker .* run ' \
    && grep -q '(ALL : ALL) ALL' "${ROOT}/state/sudo-l" \
    && ! grep -q 'Boundary warning' "${stdout_file}"; then
    assert_docker_suite "Ubuntu 26.04 resolute writes Suites: resolute" resolute
  else
    fail "Ubuntu 26.04 resolute fresh governed bootstrap" "stdout=$(tr '\n' ' ' <"${stdout_file}") events=$(tr '\n' ' ' <"${events_file}")"
  fi
fi

new_governed_case
write_os_release ubuntu 24.04 noble none
run_governed_installer --pollinator-user alice
if assert_governed_success_core "Ubuntu 24.04 accepts VERSION_CODENAME alone"; then
  if grep -q '^VERSION_CODENAME=noble$' "${HOSTFS}/etc/os-release" \
    && ! grep -q '^UBUNTU_CODENAME=' "${HOSTFS}/etc/os-release"; then
    assert_docker_suite "Ubuntu 24.04 VERSION_CODENAME noble writes Suites: noble" noble
  else
    fail "Ubuntu 24.04 accepts VERSION_CODENAME alone" "os-release=$(tr '\n' ' ' <"${HOSTFS}/etc/os-release")"
  fi
fi

new_governed_case
write_os_release ubuntu 26.04 none resolute
run_governed_installer --pollinator-user alice
if assert_governed_success_core "Ubuntu 26.04 accepts UBUNTU_CODENAME alone"; then
  if ! grep -q '^VERSION_CODENAME=' "${HOSTFS}/etc/os-release" \
    && grep -q '^UBUNTU_CODENAME=resolute$' "${HOSTFS}/etc/os-release"; then
    assert_docker_suite "Ubuntu 26.04 UBUNTU_CODENAME resolute writes Suites: resolute" resolute
  else
    fail "Ubuntu 26.04 accepts UBUNTU_CODENAME alone" "os-release=$(tr '\n' ' ' <"${HOSTFS}/etc/os-release")"
  fi
fi

# --- netfilter prerequisite -------------------------------------------------

new_governed_case
clear_loaded_netfilter
run_governed_installer --pollinator-user alice
if assert_governed_success_core "nft missing module is loaded via modprobe"; then
  if events_match '^CMD modprobe nf_tables$'; then
    if grep -q '^nf_tables ' "${HOSTFS}/proc/modules" && [ -d "${HOSTFS}/sys/module/nf_tables" ]; then
      pass "nft missing module is loaded via modprobe"
    else
      fail "nft missing module is loaded via modprobe: module state not observed after load" "modules=$(tr '\n' ' ' <"${HOSTFS}/proc/modules")"
    fi
  else
    fail "nft missing module is loaded via modprobe: did not invoke modprobe nf_tables" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if grep -q -- '--skip-iptables' "${events_file}"; then
    fail "nft missing-module path used --skip-iptables"
  fi
fi

new_governed_case
run_governed_installer --pollinator-user alice
if assert_governed_success_core "already-loaded nf_tables is accepted"; then
  if events_match '^CMD modprobe '; then
    fail "already-loaded nf_tables is accepted: unnecessary modprobe" "events=$(tr '\n' ' ' <"${events_file}")"
  else
    pass "already-loaded nf_tables is accepted"
  fi
fi

new_governed_case
clear_loaded_netfilter
printf 'kernel/net/netfilter/nf_tables.ko\n' >"${HOSTFS}/lib/modules/6.8.0-generic/modules.builtin"
run_governed_installer --pollinator-user alice
if assert_governed_success_core "builtin nf_tables is accepted without modprobe"; then
  if events_match '^CMD modprobe '; then
    fail "builtin nf_tables is accepted without modprobe: modprobe ran" "events=$(tr '\n' ' ' <"${events_file}")"
  else
    pass "builtin nf_tables is accepted without modprobe"
  fi
fi

new_governed_case
clear_loaded_netfilter
printf 'iptables v1.8.10 (legacy)\n' >"${ROOT}/state/iptables-version"
run_governed_installer --pollinator-user alice
if assert_governed_success_core "legacy iptables selects ip_tables"; then
  if events_match '^CMD modprobe ip_tables$' && ! events_match '^CMD modprobe nf_tables$'; then
    pass "legacy iptables selects ip_tables"
  else
    fail "legacy iptables selects ip_tables" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
fi

if grep -q -- '--skip-iptables' "${installer}"; then
  fail "installer source never uses --skip-iptables"
else
  pass "installer source never uses --skip-iptables"
fi

privilege_observation="$(awk '/^observe_pollinator_privilege\(\)/,/^}$/' "${installer}")"
if grep -Eq 'SUDOERS_|/etc/sudoers|visudo|sudo .*(-K|-k)' "${installer}"; then
  fail "installer never validates or mutates sudo policy or invalidates sudo credentials"
elif [ -z "${privilege_observation}" ] \
  || ! printf '%s\n' "${privilege_observation}" | grep -q -- 'sudo -l -U' \
  || ! printf '%s\n' "${privilege_observation}" | grep -q -- 'sudo -n -u'; then
  fail "installer observes sudo posture without sudo-policy provenance"
else
  pass "installer observes sudo posture without sudo-policy provenance or mutation"
fi

new_governed_case
GOVERNED_SUDO_USER=alice
run_governed_installer
if assert_governed_success_core "SUDO_USER resolves a valid Pollinator"; then
  if [ -f "${HOSTFS}/home/alice/.local/bin/tendril-mcp" ]; then
    pass "SUDO_USER resolves a valid Pollinator"
  else
    fail "SUDO_USER resolves a valid Pollinator: missing tendril-mcp"
  fi
fi

new_governed_case
printf 'bob:x:1001:1001:Bob:/home/bob:/bin/bash\n' >>"${HOSTFS}/etc/passwd"
printf 'bob:!:19600:0:99999:7:::\n' >>"${HOSTFS}/etc/shadow"
mkdir -p "${HOSTFS}/home/bob"
printf 'bob\n' >"${ROOT}/meta/owners/%home%bob"
GOVERNED_SUDO_USER=bob
run_governed_installer --pollinator-user alice
if assert_governed_success_core "explicit --pollinator-user overrides SUDO_USER"; then
  if [ -f "${HOSTFS}/home/alice/.local/bin/tendril-mcp" ] && [ ! -e "${HOSTFS}/home/bob/.local/bin/tendril-mcp" ]; then
    pass "explicit --pollinator-user overrides SUDO_USER"
  else
    fail "explicit --pollinator-user overrides SUDO_USER"
  fi
fi

new_governed_case
preseed_tendril_user with-subid
run_governed_installer --pollinator-user alice
if assert_governed_success_core "existing compatible tendril user is accepted"; then
  if events_match '^CMD adduser '; then
    fail "existing compatible tendril user is accepted: adduser ran"
  else
    pass "existing compatible tendril user is accepted"
  fi
fi

new_governed_case
preseed_tendril_user
run_governed_installer --pollinator-user alice
if assert_governed_success_core "existing tendril without subids gets usermod"; then
  if events_match '^CMD usermod '; then
    pass "existing tendril without subids gets usermod"
  else
    fail "existing tendril without subids gets usermod" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
fi

new_governed_case
mark_docker_engine_packages
run_governed_installer --pollinator-user alice
if assert_governed_success_core "installer-compatible docker-ce packages are not rejected"; then
  pass "installer-compatible docker-ce packages are not rejected"
  if grep -Eq '^CMD systemctl (enable |start )docker\.service' "${events_file}"; then
    fail "compatible package run enabled rootful Docker"
  else
    pass "compatible package run does not enable rootful Docker"
  fi
fi

new_governed_case
mkdir -p "${HOSTFS}/home/alice/.local/bin"
printf 'leftover-tendril\n' >"${HOSTFS}/home/alice/.local/bin/tendril"
run_governed_installer --pollinator-user alice
if assert_governed_failure "pre-existing Pollinator tendril is diagnosed not deleted"; then
  if [ "$(cat "${HOSTFS}/home/alice/.local/bin/tendril")" = "leftover-tendril" ]; then
    pass "pre-existing Pollinator tendril is diagnosed not deleted"
  else
    fail "pre-existing Pollinator tendril is diagnosed not deleted: file changed"
  fi
fi

new_governed_case
cat >"${ROOT}/state/sudo-l" <<'EOF'
User alice may run the following commands on this host:
    (ALL) NOPASSWD: ALL
EOF
rm -f "${HOSTFS}/etc/sudoers" "${HOSTFS}/etc/sudoers-rs"
rm -rf "${HOSTFS}/etc/sudoers.d"
run_governed_installer --pollinator-user alice
if assert_governed_success_core "fresh install reports existing NOPASSWD without changing policy"; then
  pass "fresh install with no existing sudo-policy paths creates none"
  if grep -q 'Boundary warning: passwordless or cached sudo escalation was detected' "${stdout_file}" \
    && grep -q 'administrator-owned host policy was not changed' "${stdout_file}" \
    && grep -q 'Review it with tendril hardiness' "${stdout_file}"; then
    pass "fresh install reports passwordless posture and points to tendril hardiness"
  else
    fail "fresh install reports passwordless posture and points to tendril hardiness" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
  fi
  if [ ! -e "${HOSTFS}/etc/sudoers.d/opentendril-p2" ]; then
    pass "fresh install does not create the legacy sudoers drop-in"
  else
    fail "fresh install does not create the legacy sudoers drop-in"
  fi
fi

new_governed_case
touch "${ROOT}/state/passwordless-tendril"
run_governed_installer --pollinator-user alice
if assert_governed_success_core "fresh install reports cached sudo without invalidating it"; then
  if grep -q 'Boundary warning: passwordless or cached sudo escalation was detected' "${stdout_file}" \
    && grep -q 'Review it with tendril hardiness' "${stdout_file}"; then
    pass "fresh install reports cached posture and points to tendril hardiness"
  else
    fail "fresh install reports cached posture and points to tendril hardiness" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
  fi
fi

new_governed_case
touch "${ROOT}/state/sudo-l-fail"
run_governed_installer --pollinator-user alice
if assert_governed_failure "unreadable sudo policy fails P2 closed"; then
  if grep -qi 'sudo policy\|refusing to classify' "${stderr_file}"; then
    if grep -q 'Posture:     GOVERNED' "${stdout_file}"; then
      fail "unreadable sudo policy fails P2 closed: reported GOVERNED success"
    else
      pass "unreadable sudo policy fails P2 closed"
    fi
  else
    fail "unreadable sudo policy fails P2 closed: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
setup_governed_host
setup_governed_release_fixture 0.3.13
setup_governed_shims
capture_sudo_policy_snapshot "${ROOT}/sudo-policy-before"
write_exec "${SHIM_DIR}/docker" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd docker "\$*"
case "\${DOCKER_HOST:-}" in
  unix:///run/user/*)
    printf '[name=seccomp]\\n'
    exit 0
    ;;
esac
exit 1
EOF
set +e
(
  cd "${ROOT}" || exit 1
  env -i HOME="${HOSTFS}/root" PATH="${SHIM_DIR}" TMPDIR="${TMP_DIR}" LC_ALL=C \
    UNAME_S=Linux UNAME_M=x86_64 \
    /bin/sh "${installer}" --governed --pollinator-user alice
) >"${stdout_file}" 2>"${stderr_file}"
status=$?
set -e
if assert_governed_failure "missing rootless result fails governance"; then
  if grep -qi 'not rootless' "${stderr_file}"; then
    pass "missing rootless result fails governance"
  else
    fail "missing rootless result fails governance: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

# --- rerun / idempotence ----------------------------------------------------

new_governed_case
run_governed_installer --pollinator-user alice
if [ "${status}" -ne 0 ]; then
  fail "rerun fixture first install" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
else
  printf 'SENTINEL-ENV\n' >"${HOSTFS}/home/tendril/.env"
  printf 'SENTINEL-DOT\n' >"${HOSTFS}/home/tendril/.tendril/marker"
  printf 'SENTINEL-KEY\n' >"${HOSTFS}/home/tendril/.tendril/app.pem"
  printf 'SENTINEL-GRANT\n' >"${HOSTFS}/home/tendril/.tendril/grants.yaml"
  printf 'SENTINEL-CRED\n' >"${HOSTFS}/home/tendril/.tendril/credentials"
  printf 'SENTINEL-SUB\n' >"${HOSTFS}/home/tendril/substrates.yaml"
  mkdir -p "${HOSTFS}/home/tendril/.tendril/substrates/myrepo"
  printf 'SENTINEL-REPO\n' >"${HOSTFS}/home/tendril/.tendril/substrates/myrepo/HEAD"
  mkdir -p "${HOSTFS}/home/tendril/.tendril/workspaces"
  printf 'SENTINEL-WS\n' >"${HOSTFS}/home/tendril/.tendril/workspaces/ws1"
  mkdir -p "${HOSTFS}/home/tendril/.tendril/run-workspaces"
  printf 'SENTINEL-RW\n' >"${HOSTFS}/home/tendril/.tendril/run-workspaces/rw1"
  run_governed_installer --pollinator-user alice
  if assert_governed_success_core "rerun completes without destructive recreation"; then
    pass "rerun completes without destructive recreation"
    if [ "$(cat "${HOSTFS}/home/tendril/.env")" = "SENTINEL-ENV" ]; then
      pass "existing .env sentinel preserved"
    else
      fail "existing .env sentinel preserved" "content=$(cat "${HOSTFS}/home/tendril/.env")"
    fi
    if [ "$(cat "${HOSTFS}/home/tendril/.tendril/marker")" = "SENTINEL-DOT" ]; then
      pass "existing .tendril sentinel preserved"
    else
      fail "existing .tendril sentinel preserved"
    fi
    if [ "$(cat "${HOSTFS}/home/tendril/.tendril/app.pem")" = "SENTINEL-KEY" ] \
      && [ "$(cat "${HOSTFS}/home/tendril/.tendril/grants.yaml")" = "SENTINEL-GRANT" ] \
      && [ "$(cat "${HOSTFS}/home/tendril/.tendril/credentials")" = "SENTINEL-CRED" ] \
      && [ "$(cat "${HOSTFS}/home/tendril/substrates.yaml")" = "SENTINEL-SUB" ] \
      && [ "$(cat "${HOSTFS}/home/tendril/.tendril/substrates/myrepo/HEAD")" = "SENTINEL-REPO" ] \
      && [ "$(cat "${HOSTFS}/home/tendril/.tendril/workspaces/ws1")" = "SENTINEL-WS" ] \
      && [ "$(cat "${HOSTFS}/home/tendril/.tendril/run-workspaces/rw1")" = "SENTINEL-RW" ]; then
      pass "credential/grant/Substrate/workspace fixtures preserved"
    else
      fail "credential/grant/Substrate/workspace fixtures preserved"
    fi
    if grep -Eq '^CMD systemctl (enable |start )docker\.service' "${events_file}"; then
      fail "rerun does not enable rootful Docker" "events=$(tr '\n' ' ' <"${events_file}")"
    else
      pass "rerun does not enable rootful Docker"
    fi
    if events_match '^CMD adduser '; then
      fail "rerun recreated the tendril account"
    fi
  fi
fi

# --- fresh install collision and effective validation -----------------------

new_governed_case
mkdir -p "${HOSTFS}/etc/systemd/system"
printf 'pre-existing-full-unit\n' >"${HOSTFS}/etc/systemd/system/tendril.service"
run_governed_installer --pollinator-user alice
if assert_governed_failure "fresh install rejects a pre-existing /etc full-unit collision"; then
  if grep -q -- '--governed-upgrade' "${stderr_file}" \
    && grep -q '/etc/systemd/system/tendril.service already exists' "${stderr_file}"; then
    if [ "$(cat "${HOSTFS}/etc/systemd/system/tendril.service")" = "pre-existing-full-unit" ]; then
      if assert_no_host_mutation "fresh install rejects a pre-existing /etc full-unit collision"; then
        pass "fresh install rejects a pre-existing /etc full-unit collision"
      fi
    else
      fail "fresh install rejects a pre-existing /etc full-unit collision: /etc unit was rewritten"
    fi
  else
    fail "fresh install rejects a pre-existing /etc full-unit collision: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
mkdir -p "${HOSTFS}/etc/systemd/system/tendril.service.d"
cat >"${HOSTFS}/etc/systemd/system/tendril.service.d/weaken.conf" <<'EOF'
[Service]
User=root
EOF
run_governed_installer --pollinator-user alice
if assert_governed_failure "fresh install effective-validation rejects a weakening drop-in"; then
  if grep -q 'effective service validation failed' "${stderr_file}"; then
    if [ -f "${HOSTFS}/etc/systemd/system/tendril.service.d/weaken.conf" ]; then
      pass "fresh install effective-validation rejects a weakening drop-in"
    else
      fail "fresh install effective-validation rejects a weakening drop-in: drop-in was removed"
    fi
  else
    fail "fresh install effective-validation rejects a weakening drop-in: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

# --- governed upgrade -------------------------------------------------------

new_governed_case
printf '1000\n' >"${ROOT}/euid"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'requires root' "${stderr_file}"; then
  pass "governed upgrade requires root"
else
  fail "governed upgrade requires root" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
run_governed_installer --governed-upgrade --pollinator-user alice
if assert_governed_failure "mutual exclusion is enforced in governed mode"; then
  if grep -q 'mutually exclusive' "${stderr_file}"; then
    pass "mutual-exclusion failure"
  else
    fail "mutual-exclusion failure: message" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
prepare_upgrade_host
run_governed_upgrade_installer
if [ "${status}" -ne 0 ] && grep -q -- '--pollinator-user' "${stderr_file}"; then
  pass "governed upgrade requires named --pollinator-user"
else
  fail "governed upgrade requires named --pollinator-user" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
GOVERNED_SUDO_USER=alice
run_governed_upgrade_installer
if [ "${status}" -ne 0 ] && grep -q -- '--pollinator-user' "${stderr_file}"; then
  pass "governed upgrade does not guess a Pollinator from SUDO_USER"
else
  fail "governed upgrade does not guess a Pollinator from SUDO_USER" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -eq 0 ]; then
  pass "named Pollinator selection"
  if events_match 'CMD curl https://github.com/opentendril/opentendril/releases/download/v0.3.0/opentendril-linux-amd64.tar.gz'; then
    pass "governed upgrade pins the requested release"
  else
    fail "governed upgrade pins the requested release" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if [ -f "${HOSTFS}${GREENHOUSE_WRAPPER}" ] \
    && [ -f "${ROOT}/state/greenhouse-tag-present" ] \
    && [ "$(cat "${ROOT}/state/greenhouse-tag-image-id")" = "$(cat "${ROOT}/state/greenhouse-daemon-image-id")" ] \
    && grep -Fqx "IMAGE='opentendril-greenhouse:0.3.0'" "${HOSTFS}${GREENHOUSE_WRAPPER}" \
    && grep -Fqx "IMAGE_ID='sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'" "${HOSTFS}${GREENHOUSE_WRAPPER}"; then
    pass "successful upgrade installs the verified release wrapper and matching immutable image tag"
  else
    fail "successful upgrade installs the verified release wrapper and matching immutable image tag" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if events_match '^CMD install -o tendril -g tendril -m 0750 .* /home/tendril/.local/bin/tendril$'; then
    pass "Stem binary remains owner tendril:tendril mode 0750"
  else
    fail "Stem binary remains owner tendril:tendril mode 0750" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if grep -q 'tendril-payload' "${HOSTFS}/home/tendril/.local/bin/tendril" \
    && ! grep -q 'tendril old' "${HOSTFS}/home/tendril/.local/bin/tendril"; then
    pass "existing release baseline upgrades in place"
  else
    fail "existing release baseline upgrades in place"
  fi
  if [ -e "${HOSTFS}/home/alice/.local/bin/tendril-mcp" ]; then
    fail "MCP absence remains absence: MCP was created"
  else
    pass "MCP absent remains absent"
  fi
  if grep -q 'tendril-mcp: absent' "${stdout_file}"; then
    pass "MCP absence is reported"
  else
    fail "MCP absence is reported" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
  fi
  if assert_no_upgrade_bootstrap "no governed host-bootstrap operations during upgrade"; then
    pass "no governed host-bootstrap operations during upgrade"
  fi
  if assert_durable_untouched "durable .env, .tendril, credentials, grants and Substrates untouched"; then
    :
  fi
  if grep -Eq '^CMD systemctl (enable |disable).*tendril' "${events_file}"; then
    fail "enablement state is unchanged: enable/disable was invoked" "events=$(tr '\n' ' ' <"${events_file}")"
  else
    pass "enablement state is unchanged"
  fi
  if grep -q 'does not qualify this Ubuntu release for fresh governed installation' "${stdout_file}" \
    && grep -q 'Fresh governed installation admits Ubuntu 24.04 LTS and Ubuntu 26.04 LTS' "${stdout_file}" \
    && grep -q 'Ubuntu 26.04 LTS is not qualified until a fresh-host record exists' "${stdout_file}"; then
    pass "Ubuntu 24.04 governed upgrade does not qualify the host"
  else
    fail "Ubuntu 24.04 governed upgrade does not qualify the host" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
  fi
  if assert_no_sudo_timestamp_mutation "successful governed upgrade does not invalidate sudo timestamps"; then
    pass "successful governed upgrade does not invalidate sudo timestamps"
  fi
  if assert_upgrade_sudo_posture "Ubuntu 24.04 upgrade does not depend on OpenTendril sudo provenance"; then
    pass "Ubuntu 24.04 upgrade leaves administrator sudo policy untouched"
  fi
  if grep -q 'timestamp_timeout=15' "${ROOT}/state/sudo-l"; then
    pass "Ubuntu 24.04 success fixture permits a nonzero administrator timeout"
  else
    fail "Ubuntu 24.04 success fixture permits a nonzero administrator timeout"
  fi
else
  fail "named Pollinator selection" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
place_old_mcp alice
touch "${ROOT}/state/active/tendril.service"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -eq 0 ] \
  && grep -q 'mcp-payload' "${HOSTFS}/home/alice/.local/bin/tendril-mcp" \
  && ! grep -q 'tendril-mcp old' "${HOSTFS}/home/alice/.local/bin/tendril-mcp"; then
  pass "MCP present is upgraded at the named Pollinator path"
  if events_match '^CMD install -o alice -g alice -m 0755 .* /home/alice/.local/bin/tendril-mcp$'; then
    pass "MCP replacement uses the named Pollinator owner"
  else
    fail "MCP replacement uses the named Pollinator owner" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if events_match '^CMD runuser -u alice -- env -i HOME=/home/alice USER=alice LOGNAME=alice PATH=/usr/bin:/bin /home/alice/.local/bin/tendril-mcp diagnose$'; then
    pass "governed upgrade verifies Pollinator MCP connectivity and authentication after restart"
  else
    fail "governed upgrade verifies Pollinator MCP connectivity and authentication after restart" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
else
  fail "MCP present is upgraded at the named Pollinator path" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
place_old_mcp alice
touch "${ROOT}/state/active/tendril.service"
touch "${ROOT}/state/fail-pollinator-diagnose"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -ne 0 ] \
  && grep -q 'Pollinator MCP connectivity or authentication verification failed' "${stderr_file}" \
  && grep -q 'tendril old' "${HOSTFS}/home/tendril/.local/bin/tendril" \
  && grep -q 'tendril-mcp old' "${HOSTFS}/home/alice/.local/bin/tendril-mcp" \
  && [ -f "${ROOT}/state/active/tendril.service" ]; then
  pass "Pollinator MCP diagnostic failure restores both prior executables and the active Stem"
else
  fail "Pollinator MCP diagnostic failure restores both prior executables and the active Stem" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
printf 'bob:x:1001:1001:Bob:/home/bob:/bin/bash\n' >>"${HOSTFS}/etc/passwd"
printf 'bob:!:19600:0:99999:7:::\n' >>"${HOSTFS}/etc/shadow"
printf 'bob:x:1001:\n' >>"${HOSTFS}/etc/group"
mkdir -p "${HOSTFS}/home/bob"
printf 'bob\n' >"${ROOT}/meta/owners/%home%bob"
place_old_mcp bob
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -eq 0 ]; then
  if [ -e "${HOSTFS}/home/alice/.local/bin/tendril-mcp" ]; then
    fail "named Pollinator without MCP does not create MCP"
  elif ! grep -q 'tendril-mcp old' "${HOSTFS}/home/bob/.local/bin/tendril-mcp"; then
    fail "MCP at an unnamed account was mutated"
  else
    pass "MCP is upgraded only at the named Pollinator path"
  fi
else
  fail "MCP is upgraded only at the named Pollinator path" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
rm -f "${HOSTFS}/home/tendril/.local/bin/tendril"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'protected Stem binary' "${stderr_file}"; then
  if events_match '^CMD tar '; then
    fail "missing protected Stem binary: mutated after failure" "events=$(tr '\n' ' ' <"${events_file}")"
  else
    pass "missing protected Stem binary"
  fi
else
  fail "missing protected Stem binary" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
preseed_tendril_user with-subid
place_old_stem_binary
seed_durable_stem_state
write_floor_systemctl_show 2001
prepare_upgrade_sudo_policy
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'neither /usr/local/lib/systemd/system/tendril.service nor /etc/systemd/system/tendril.service exists' "${stderr_file}"; then
  pass "governed upgrade fails if base unit is missing"
else
  fail "governed upgrade fails if base unit is missing" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
preseed_tendril_user with-subid
place_old_stem_binary
seed_durable_stem_state
write_tendril_unit_file "${HOSTFS}/etc/systemd/system/tendril.service" 2001
write_floor_systemctl_show 2001
prepare_upgrade_rootless_runtime
prepare_upgrade_sudo_policy
legacy_hash="$(file_hash "${HOSTFS}/etc/systemd/system/tendril.service")"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -eq 0 ] \
  && [ -f "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" ] \
  && [ ! -e "${HOSTFS}/etc/systemd/system/tendril.service" ]; then
  pass "exact known legacy unit migrates"
  if grep -q 'Known legacy unit migrated' "${stdout_file}"; then
    pass "exact legacy migration is reported"
  else
    fail "exact legacy migration is reported" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
  fi
  if grep -q 'tendril-payload' "${HOSTFS}/home/tendril/.local/bin/tendril" \
    && ! grep -q 'tendril old' "${HOSTFS}/home/tendril/.local/bin/tendril"; then
    pass "legacy migration replaces the protected Stem binary"
  else
    fail "legacy migration replaces the protected Stem binary"
  fi
  migrated_unit="${HOSTFS}/usr/local/lib/systemd/system/tendril.service"
  if grep -q '^Environment=PORT=8080$' "${migrated_unit}" \
    && grep -q '^StartLimitIntervalSec=5min$' "${migrated_unit}" \
    && grep -q '^StartLimitBurst=5$' "${migrated_unit}" \
    && grep -q '^RestartSec=5s$' "${migrated_unit}"; then
    pass "legacy migration preserves implicit 8080 and adds bounded restart policy"
  else
    fail "legacy migration preserves implicit 8080 and adds bounded restart policy"
  fi
else
  fail "exact known legacy unit migrates" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
preseed_tendril_user with-subid
place_old_stem_binary
seed_durable_stem_state
write_tendril_unit_file "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" 2001
write_floor_systemctl_show 2001
sed -i 's#TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock#TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock PORT=19123#' "${ROOT}/state/systemctl-show-tendril.service"
mkdir -p "${HOSTFS}/home/alice/.config/tendril"
printf 'version: 1\ndefault: local\nconnections:\n  local:\n    endpoint: http://127.0.0.1:19123\n    credential: codex\n' >"${HOSTFS}/home/alice/.config/tendril/connections.yaml"
chmod 0600 "${HOSTFS}/home/alice/.config/tendril/connections.yaml"
cp "${HOSTFS}/home/alice/.config/tendril/connections.yaml" "${ROOT}/expected-connections.yaml"
prepare_upgrade_rootless_runtime
prepare_upgrade_sudo_policy
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -eq 0 ] \
  && grep -q '^Environment=PORT=19123$' "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" \
  && cmp -s "${ROOT}/expected-connections.yaml" "${HOSTFS}/home/alice/.config/tendril/connections.yaml"; then
  pass "upgrade preserves the effective local port and saved Pollinator connection"
else
  fail "upgrade preserves the effective local port and saved Pollinator connection" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
write_tendril_unit_file "${HOSTFS}/etc/systemd/system/tendril.service" 2001
administrator_unit_hash="$(file_hash "${HOSTFS}/etc/systemd/system/tendril.service")"
old_unit="$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")"
old_stem="$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")"
mkdir -p "${HOSTFS}/home/alice/.config/tendril"
printf 'version: 1\ndefault: local\nconnections:\n  local:\n    endpoint: http://127.0.0.1:8080\n    credential: codex\n' >"${HOSTFS}/home/alice/.config/tendril/connections.yaml"
chmod 0600 "${HOSTFS}/home/alice/.config/tendril/connections.yaml"
cp "${HOSTFS}/home/alice/.config/tendril/connections.yaml" "${ROOT}/expected-connections.yaml"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -ne 0 ] \
  && grep -q 'administrator-owned full-unit override relies on the old implicit PORT=8080' "${stderr_file}" \
  && grep -q 'Environment=PORT=8080' "${stderr_file}" \
  && [ "$(file_hash "${HOSTFS}/etc/systemd/system/tendril.service")" = "${administrator_unit_hash}" ] \
  && [ "$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")" = "${old_unit}" ] \
  && [ "$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")" = "${old_stem}" ] \
  && cmp -s "${ROOT}/expected-connections.yaml" "${HOSTFS}/home/alice/.config/tendril/connections.yaml"; then
  if assert_upgrade_preflight_unmutated "administrator full-unit override requires explicit legacy PORT"; then
    pass "administrator full-unit override requires explicit PORT=8080 before preserving legacy clients"
  fi
else
  fail "administrator full-unit override requires explicit legacy PORT before mutation" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
write_tendril_unit_file "${HOSTFS}/etc/systemd/system/tendril.service" 2001
printf 'Environment=PORT=8080\n' >>"${HOSTFS}/etc/systemd/system/tendril.service"
sed -i 's#TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock#TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock PORT=8080#' "${ROOT}/state/systemctl-show-tendril.service"
administrator_unit_hash="$(file_hash "${HOSTFS}/etc/systemd/system/tendril.service")"
mkdir -p "${HOSTFS}/home/alice/.config/tendril"
printf 'version: 1\ndefault: local\nconnections:\n  local:\n    endpoint: http://127.0.0.1:8080\n    credential: codex\n' >"${HOSTFS}/home/alice/.config/tendril/connections.yaml"
chmod 0600 "${HOSTFS}/home/alice/.config/tendril/connections.yaml"
cp "${HOSTFS}/home/alice/.config/tendril/connections.yaml" "${ROOT}/expected-connections.yaml"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -eq 0 ] \
  && grep -q '^Environment=PORT=8080$' "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" \
  && [ "$(file_hash "${HOSTFS}/etc/systemd/system/tendril.service")" = "${administrator_unit_hash}" ] \
  && cmp -s "${ROOT}/expected-connections.yaml" "${HOSTFS}/home/alice/.config/tendril/connections.yaml"; then
  pass "administrator full-unit override preserves explicit PORT=8080 and saved Pollinator endpoint"
else
  fail "administrator full-unit override preserves explicit PORT=8080 and saved Pollinator endpoint" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
preseed_tendril_user with-subid
place_old_stem_binary
seed_durable_stem_state
write_tendril_unit_file "${HOSTFS}/etc/systemd/system/tendril.service" 2001
printf 'x' >>"${HOSTFS}/etc/systemd/system/tendril.service"
write_floor_systemctl_show 2001
prepare_upgrade_sudo_policy
before_legacy="$(cat "${HOSTFS}/etc/systemd/system/tendril.service")"
before_stem="$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'fails closed before mutation' "${stderr_file}"; then
  if [ -e "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" ]; then
    fail "one-byte legacy rejection: vendor unit was written"
  elif [ "$(cat "${HOSTFS}/etc/systemd/system/tendril.service")" != "${before_legacy}" ]; then
    fail "one-byte legacy rejection: /etc unit was mutated"
  elif [ "$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")" != "${before_stem}" ]; then
    fail "one-byte legacy rejection: Stem binary was mutated"
  elif events_match '^CMD (install |systemctl stop |systemctl start )'; then
    fail "one-byte legacy rejection: host mutation occurred" "events=$(tr '\n' ' ' <"${events_file}")"
  else
    pass "one-byte legacy rejection"
    pass "ambiguous /etc base unit fails closed"
  fi
else
  fail "one-byte legacy rejection" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
mkdir -p "${HOSTFS}/etc/systemd/system/tendril.service.d"
printf '[Service]\nEnvironment=CUSTOM_ADMIN=1\n' >"${HOSTFS}/etc/systemd/system/tendril.service.d/10-admin.conf"
dropin_hash="$(file_hash "${HOSTFS}/etc/systemd/system/tendril.service.d/10-admin.conf")"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -eq 0 ] \
  && [ "$(file_hash "${HOSTFS}/etc/systemd/system/tendril.service.d/10-admin.conf")" = "${dropin_hash}" ]; then
  pass "administrator drop-in preservation"
  if grep -q 'Administrator drop-ins preserved' "${stdout_file}"; then
    pass "administrator drop-ins are reported"
  else
    fail "administrator drop-ins are reported" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
  fi
else
  fail "administrator drop-in preservation" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
printf 'SENTINEL-FULL-UNIT\nEnvironment=PORT=8080\n' >"${HOSTFS}/etc/systemd/system/tendril.service"
sed -i 's#TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock#TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock PORT=8080#' "${ROOT}/state/systemctl-show-tendril.service"
full_hash="$(file_hash "${HOSTFS}/etc/systemd/system/tendril.service")"
full_unit="$(cat "${HOSTFS}/etc/systemd/system/tendril.service")"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -eq 0 ] \
  && [ "$(file_hash "${HOSTFS}/etc/systemd/system/tendril.service")" = "${full_hash}" ] \
  && [ "$(cat "${HOSTFS}/etc/systemd/system/tendril.service")" = "${full_unit}" ]; then
  pass "administrator full-unit preservation"
  if grep -q 'Administrator full-unit override preserved' "${stdout_file}"; then
    pass "administrator full-unit override is reported"
  else
    fail "administrator full-unit override is reported" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
  fi
else
  fail "administrator full-unit preservation" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
sed -i 's/User=tendril/User=root/' "${ROOT}/state/systemctl-show-tendril.service"
old_unit="$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")"
old_stem="$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'effective service validation failed' "${stderr_file}"; then
  pass "effective-property weakening"
  if [ "$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")" = "${old_unit}" ] \
    && [ "$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")" = "${old_stem}" ]; then
    if assert_upgrade_preflight_unmutated "weakened pre-upgrade effective service fails before mutation"; then
      pass "weakened pre-upgrade effective service fails before mutation"
    fi
  else
    fail "weakened pre-upgrade effective service fails before mutation: host files changed"
  fi
else
  fail "effective-property weakening" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
cat >"${ROOT}/state/systemctl-show-tendril.service" <<'EOF'
User=tendril
Group=tendril
WorkingDirectory=/home/tendril
ExecStart={ path=/home/tendril/.local/bin/tendril ; argv[]=/home/tendril/.local/bin/tendril serve ; ignore_errors=no ; start_time=[n/a] ; stop_time=[n/a] ; pid=0 ; code=(null) ; status=0/0 }
Environment=DOCKER_HOST=unix:///run/user/2001/docker.sock XDG_RUNTIME_DIR=/run/user/2001 TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock
StateDirectory=opentendril-transport
StateDirectoryMode=0755
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectKernelTunables=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes
ReadWritePaths=/home/tendril /run/user/2001 /tmp
EOF
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'ReadWritePaths' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "ReadWritePaths widening rejection"; then
    pass "ReadWritePaths widening rejection"
  fi
else
  fail "ReadWritePaths widening rejection" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
touch "${ROOT}/state/active/tendril.service"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -eq 0 ] \
  && events_match '^CMD work-admission close$' \
  && events_match '^CMD systemctl stop tendril.service' \
  && events_match '^CMD systemctl start tendril.service' \
  && events_match '^CMD work-admission open$' \
  && [ ! -f "${ROOT}/state/work-admission-closed" ] \
  && [ -f "${ROOT}/state/active/tendril.service" ]; then
  pass "active Stem admission is closed through shutdown and restored after restart"
else
  fail "active Stem admission is closed through shutdown and restored after restart" "status=${status} events=$(tr '\n' ' ' <"${events_file}") stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

posture_write_line="$(grep -n '^CMD install .*deployment-posture' "${events_file}" | head -n1 | cut -d: -f1 || true)"
restart_line="$(grep -n '^CMD systemctl start tendril.service$' "${events_file}" | head -n1 | cut -d: -f1 || true)"
readiness_line="$(grep -n '^CMD curl Stem-readiness http://localhost/health$' "${events_file}" | head -n1 | cut -d: -f1 || true)"
if [ "${status}" -eq 0 ] \
  && [ -n "${posture_write_line}" ] \
  && [ -n "${restart_line}" ] \
  && [ -n "${readiness_line}" ] \
  && [ "${posture_write_line}" -lt "${restart_line}" ] \
  && [ "${restart_line}" -lt "${readiness_line}" ]; then
  pass "full posture is recorded before restart and readiness checks"
else
  fail "full posture is recorded before restart and readiness checks" "status=${status} posture=${posture_write_line:-missing} restart=${restart_line:-missing} readiness=${readiness_line:-missing} events=$(tr '\n' ' ' <"${events_file}")"
fi

new_governed_case
prepare_upgrade_host
touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/active-work"
old_unit="$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")"
old_stem="$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -ne 0 ] \
  && grep -q 'active work prevents upgrade' "${stderr_file}" \
  && events_match '^CMD work-admission close$' \
  && events_match '^CMD work-admission open$' \
  && ! events_match '^CMD systemctl stop tendril.service' \
  && [ "$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")" = "${old_unit}" ] \
  && [ "$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")" = "${old_stem}" ] \
  && [ ! -f "${ROOT}/state/work-admission-closed" ] \
  && [ -f "${ROOT}/state/active/tendril.service" ]; then
  pass "active work refuses upgrade and restores normal admission before shutdown"
else
  fail "active work refuses upgrade and restores normal admission before shutdown" "status=${status} events=$(tr '\n' ' ' <"${events_file}") stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
touch "${ROOT}/state/active/tendril.service"
printf '%064d\n' 0 >"${ROOT}/state/work-admission-owner"
touch "${ROOT}/state/work-admission-closed"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -ne 0 ] \
  && grep -q 'active work prevents upgrade or Stem work admission could not be quiesced' "${stderr_file}" \
  && events_match '^CMD work-admission close$' \
  && events_match '^CMD work-admission open$' \
  && ! events_match '^CMD systemctl stop tendril.service' \
  && [ -f "${ROOT}/state/work-admission-closed" ] \
  && [ "$(cat "${ROOT}/state/work-admission-owner")" = "$(printf '%064d' 0)" ]; then
  pass "failed competing close cannot reopen another maintenance operation's admission gate"
else
  fail "failed competing close cannot reopen another maintenance operation's admission gate" "status=${status} events=$(tr '\n' ' ' <"${events_file}") stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
hold_upgrade_transaction_lock
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
release_upgrade_transaction_lock
if [ "${status}" -ne 0 ] \
  && grep -q 'another Stem upgrade transaction is already active' "${stderr_file}" \
  && ! events_match '^CMD work-admission ' \
  && ! events_match '^CMD systemctl stop tendril.service'; then
  pass "full governed installer upgrade shares the Stem transaction lock"
else
  fail "full governed installer upgrade shares the Stem transaction lock" "status=${status} events=$(tr '\n' ' ' <"${events_file}") stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -eq 0 ] \
  && ! events_match '^CMD systemctl start tendril.service' \
  && [ ! -f "${ROOT}/state/active/tendril.service" ]; then
  pass "inactive Stem remains inactive"
else
  fail "inactive Stem remains inactive" "status=${status} events=$(tr '\n' ' ' <"${events_file}")"
fi

new_governed_case
prepare_upgrade_host
touch "${ROOT}/state/enabled/tendril.service"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -eq 0 ] \
  && [ -f "${ROOT}/state/enabled/tendril.service" ] \
  && ! grep -Eq '^CMD systemctl (enable |disable).*tendril' "${events_file}"; then
  pass "enablement preservation"
else
  fail "enablement preservation" "status=${status} events=$(tr '\n' ' ' <"${events_file}")"
fi

new_governed_case
prepare_upgrade_host
old_unit="$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")"
old_stem="$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")"
touch "${ROOT}/state/fail-daemon-reload-once"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'daemon-reload failed' "${stderr_file}"; then
  if [ "$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")" = "${old_unit}" ] \
    && [ "$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")" = "${old_stem}" ]; then
    pass "service-definition failure rollback"
  else
    fail "service-definition failure rollback: prior state was not restored"
  fi
else
  fail "service-definition failure rollback" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
old_unit="$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")"
old_stem="$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")"
touch "${ROOT}/state/fail-install-tendril"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'failed to replace the protected Stem binary' "${stderr_file}"; then
  if [ "$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")" = "${old_unit}" ] \
    && [ "$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")" = "${old_stem}" ]; then
    pass "Stem binary replacement failure rollback"
  else
    fail "Stem binary replacement failure rollback: prior state was not restored"
  fi
else
  fail "Stem binary replacement failure rollback" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
place_old_mcp alice
old_unit="$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")"
old_stem="$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")"
old_mcp="$(cat "${HOSTFS}/home/alice/.local/bin/tendril-mcp")"
touch "${ROOT}/state/fail-install-mcp"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'failed to replace tendril-mcp' "${stderr_file}"; then
  if [ "$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")" = "${old_unit}" ] \
    && [ "$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")" = "${old_stem}" ] \
    && [ "$(cat "${HOSTFS}/home/alice/.local/bin/tendril-mcp")" = "${old_mcp}" ]; then
    pass "MCP replacement failure rollback"
  else
    fail "MCP replacement failure rollback: prior state was not restored"
  fi
else
  fail "MCP replacement failure rollback" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/required-ingress-unavailable"
old_unit="$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")"
old_stem="$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] \
  && grep -q 'Stem required ingress readiness check failed after restart' "${stderr_file}" \
  && awk '
    $0 == "CMD curl Stem-readiness http://localhost/health" { if (!first_health) first_health = NR; last_health = NR; health_count++ }
    $0 == "CMD curl Stem-readiness http://localhost/ready" && !ready_line { ready_line = NR }
    END { exit !(health_count >= 2 && first_health < ready_line && ready_line < last_health) }
  ' "${events_file}" \
  && [ "$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")" = "${old_unit}" ] \
  && [ "$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")" = "${old_stem}" ] \
  && [ ! -e "${HOSTFS}/home/tendril/.tendril/deployment-posture" ] \
  && [ -f "${ROOT}/state/active/tendril.service" ]; then
  pass "required ingress unavailable with HTTP 200 rejects upgrade and legacy rollback health remains compatible"
else
  fail "required ingress unavailable with HTTP 200 rejects upgrade and legacy rollback health remains compatible" "status=${status} events=$(tr '\n' ' ' <"${events_file}") stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
place_old_mcp alice
old_unit="$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")"
old_stem="$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")"
old_mcp="$(cat "${HOSTFS}/home/alice/.local/bin/tendril-mcp")"
seed_greenhouse_rollback_state
old_greenhouse_wrapper="${ROOT}/expected-greenhouse-wrapper"
cp -a "${HOSTFS}${GREENHOUSE_WRAPPER}" "${old_greenhouse_wrapper}"
touch "${ROOT}/state/active/tendril.service"
touch "${ROOT}/state/fail-start-tendril-once"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'failed to restart tendril.service' "${stderr_file}"; then
  if [ "$(cat "${HOSTFS}/usr/local/lib/systemd/system/tendril.service")" = "${old_unit}" ] \
    && [ "$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")" = "${old_stem}" ] \
    && [ "$(cat "${HOSTFS}/home/alice/.local/bin/tendril-mcp")" = "${old_mcp}" ] \
    && [ -f "${ROOT}/state/active/tendril.service" ]; then
    pass "restart failure rollback"
  else
    fail "restart failure rollback: prior state was not restored"
  fi
  if [ -f "${ROOT}/state/greenhouse-image-loaded" ] \
    && [ "$(cat "${ROOT}/state/greenhouse-tag-image-id")" = 'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa' ] \
    && cmp -s "${old_greenhouse_wrapper}" "${HOSTFS}${GREENHOUSE_WRAPPER}" \
    && [ "$(stat -c '%a' "${HOSTFS}${GREENHOUSE_WRAPPER}")" = 755 ] \
    && [ "$(cat "${ROOT}/meta/owners/%usr%local%sbin%opentendril-greenhouse")" = root ] \
    && [ "$(cat "${ROOT}/meta/groups/%usr%local%sbin%opentendril-greenhouse")" = root ] \
    && events_match '^CMD docker --host=unix:///run/user/2001/docker.sock image tag sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa opentendril-greenhouse:0.3.13$'; then
    pass "Greenhouse prior tag and wrapper remain coherent after post-load, pre-wrapper upgrade failure"
  else
    fail "Greenhouse prior tag and wrapper remain coherent after post-load, pre-wrapper upgrade failure" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
else
  fail "restart failure rollback" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
touch "${ROOT}/state/active/tendril.service"
touch "${ROOT}/state/fail-start-tendril-once"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.13
if [ "${status}" -ne 0 ] \
  && grep -q 'failed to restart tendril.service' "${stderr_file}" \
  && [ -f "${ROOT}/state/greenhouse-image-loaded" ] \
  && [ ! -e "${HOSTFS}${GREENHOUSE_WRAPPER}" ] \
  && [ ! -e "${ROOT}/state/greenhouse-tag-present" ] \
  && events_match '^CMD docker --host=unix:///run/user/2001/docker.sock image rm opentendril-greenhouse:0.3.13$' \
  && ! events_match '^CMD docker --host=unix:///run/user/2001/docker.sock container (start|stop)'; then
  pass "failed pre-Greenhouse upgrade removes the introduced tag and leaves the wrapper absent without lifecycle actions"
else
  fail "failed pre-Greenhouse upgrade removes the introduced tag and leaves the wrapper absent without lifecycle actions" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") events=$(tr '\n' ' ' <"${events_file}")"
fi

new_governed_case
prepare_upgrade_host
seed_greenhouse_rollback_state
old_greenhouse_wrapper="${ROOT}/expected-greenhouse-wrapper"
cp -a "${HOSTFS}${GREENHOUSE_WRAPPER}" "${old_greenhouse_wrapper}"
touch "${ROOT}/state/fail-wrapper-mv-after"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.13
if [ "${status}" -ne 0 ] \
  && grep -q 'failed to install /usr/local/sbin/opentendril-greenhouse' "${stderr_file}" \
  && grep -q 'simulated failure after replacing Greenhouse wrapper' "${stderr_file}" \
  && cmp -s "${old_greenhouse_wrapper}" "${HOSTFS}${GREENHOUSE_WRAPPER}" \
  && [ "$(stat -c '%a' "${HOSTFS}${GREENHOUSE_WRAPPER}")" = 755 ] \
  && [ "$(cat "${ROOT}/meta/owners/%usr%local%sbin%opentendril-greenhouse")" = root ] \
  && [ "$(cat "${ROOT}/meta/groups/%usr%local%sbin%opentendril-greenhouse")" = root ] \
  && [ "$(cat "${ROOT}/state/greenhouse-tag-image-id")" = 'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa' ] \
  && events_match '^CMD docker --host=unix:///run/user/2001/docker.sock image tag sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa opentendril-greenhouse:0.3.13$'; then
  pass "failure after wrapper replacement restores exact prior wrapper bytes, owner, mode, and same-tag image mapping"
else
  fail "failure after wrapper replacement restores exact prior wrapper bytes, owner, mode, and same-tag image mapping" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") events=$(tr '\n' ' ' <"${events_file}")"
fi
if events_match '^CMD sudo -u tendril -H env -i .*XDG_RUNTIME_DIR=/run/user/2001 DOCKER_HOST=unix:///run/user/2001/docker.sock docker --host=unix:///run/user/2001/docker.sock image tag sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa opentendril-greenhouse:0.3.13$' \
  && ! events_match '^CMD sudo -u root .*docker image tag' \
  && ! events_match '^CMD docker image tag'; then
  pass "Greenhouse rollback restores image tags only through tendril rootless Docker"
else
  fail "Greenhouse rollback restores image tags only through tendril rootless Docker" "events=$(tr '\n' ' ' <"${events_file}")"
fi

new_governed_case
prepare_upgrade_host
touch "${ROOT}/state/fail-install-tendril"
touch "${ROOT}/state/fail-rollback-cp"
run_governed_upgrade_installer --pollinator-user alice
recovery_marker="${HOSTFS}/var/lib/opentendril-upgrade/active"
recovery_transaction="$(cat "${recovery_marker}" 2>/dev/null || true)"
if [ "${status}" -ne 0 ] \
  && grep -q 'failed to replace the protected Stem binary' "${stderr_file}" \
  && grep -q 'rollback failed' "${stderr_file}" \
  && ! grep -q 'governed upgrade completed' "${stdout_file}" \
  && [ -n "${recovery_transaction}" ] \
  && [[ "${recovery_transaction}" == "${HOSTFS}/var/lib/opentendril-upgrade/transaction."* ]] \
  && [ -f "${recovery_transaction}/recovery-install.sh" ] \
  && [ "$(stat -c '%a' "${recovery_transaction}/recovery-install.sh")" = 600 ]; then
  pass "rollback failure retains its active marker and protected recovery installer"
else
  fail "rollback failure retains protected recovery material" "status=${status} marker=${recovery_transaction:-missing} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi


set_fixture_path_owner "${recovery_transaction}/rollback/tendril" tendril tendril
recovery_installer_hash="$(file_hash "${recovery_transaction}/recovery-install.sh")"
recovery_checksums_hash="$(file_hash "${recovery_transaction}/checksums.txt")"
chmod 0644 "${recovery_marker}"
run_recovery_installer --recover-upgrade-active
if [ "${status}" -ne 0 ] \
  && grep -q 'interrupted upgrade marker is missing or unsafe' "${stderr_file}" \
  && ! events_match '^CMD systemctl (stop|start) tendril.service$' \
  && [ "$(file_hash "${recovery_transaction}/recovery-install.sh")" = "${recovery_installer_hash}" ] \
  && [ "$(file_hash "${recovery_transaction}/checksums.txt")" = "${recovery_checksums_hash}" ] \
  && [ "$(cat "${recovery_marker}")" = "${recovery_transaction}" ]; then
  pass "unsafe corrected-transaction recovery evidence fails before mutation and preserves retained recovery material"
else
  fail "unsafe corrected-transaction recovery evidence fails before mutation and preserves retained recovery material" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi
chmod 0600 "${recovery_marker}"
rm -f "${ROOT}/state/fail-rollback-cp"
recovery_rollback_mode="$(stat -c '%a' "${recovery_transaction}/rollback")"
run_recovery_installer --recover-upgrade-active
if [ "${status}" -eq 0 ] \
  && [ ! -e "${recovery_marker}" ] \
  && [ "${recovery_rollback_mode}" = 700 ] \
  && [ "$("${HOSTFS}/home/tendril/.local/bin/tendril" --version)" = 'tendril 0.3.12' ] \
  && events_match '^CMD runuser -u tendril -- env -i .* /run/opentendril-version-probe\.'; then
  pass "corrected interrupted transaction recovers and probes its rollback artifact as tendril"
else
  fail "corrected interrupted transaction recovers and probes its rollback artifact as tendril" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi



new_governed_case
run_recovery_installer --recovery-contract
if [ "${status}" -eq 0 ] && [ "$(cat "${stdout_file}")" = 'opentendril-upgrade-recovery-v2' ]; then
  pass "recovery entrypoint exposes the independently verified correction contract"
else
  fail "recovery entrypoint exposes the independently verified correction contract" "status=${status} stdout=$(tr '\n' ' ' <"${stdout_file}") stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

for transfer_fixture in fail-health-transfer fail-readiness-transfer; do
  new_governed_case
  prepare_remote_upgrade_host
  touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/${transfer_fixture}"
  run_remote_git_upgrade_installer --version v0.5.8
  case "${transfer_fixture}" in
    fail-health-transfer) expected_transfer_error='Stem application health check failed after restart' ;;
    fail-readiness-transfer) expected_transfer_error='Stem required ingress readiness check failed after restart' ;;
  esac
  if [ "${status}" -ne 0 ] \
    && grep -q "${expected_transfer_error}" "${stderr_file}" \
    && grep -q 'exit 28' "${events_file}" \
    && [ "$("${HOSTFS}/home/tendril/.local/bin/tendril" --version)" = 'tendril 0.3.12' ] \
    && [ ! -e "${HOSTFS}/var/lib/opentendril-upgrade/active" ]; then
    pass "${transfer_fixture} rejects a successful-looking response from an unsuccessful transfer and verifies rollback"
  else
    fail "${transfer_fixture} rejects a successful-looking response from an unsuccessful transfer and verifies rollback" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
done

new_governed_case
prepare_remote_upgrade_host
touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/wrong-installed-executable"
cat >"${ROOT}/wrong-tendril" <<'EOF'
#!/bin/sh
if [ "${1:-}" = --version ]; then
  printf 'tendril 0.5.8\n'
  exit 0
fi
exit 0
EOF
chmod 0755 "${ROOT}/wrong-tendril"
run_remote_git_upgrade_installer --version v0.5.8
if [ "${status}" -ne 0 ] \
  && grep -q 'Stem executable or deployment posture verification failed after restart' "${stderr_file}" \
  && [ "$("${HOSTFS}/home/tendril/.local/bin/tendril" --version)" = 'tendril 0.3.12' ] \
  && [ ! -e "${HOSTFS}/var/lib/opentendril-upgrade/active" ] \
  && events_match '^CMD runuser -u tendril -- env -i .* /run/opentendril-version-probe\.'; then
  pass "same-version wrong installed executable bytes reject the candidate and verify the rollback as tendril"
else
  fail "same-version wrong installed executable bytes reject the candidate and verify the rollback as tendril" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") events=$(tr '\n' ' ' <"${events_file}")"
fi

new_governed_case
prepare_remote_upgrade_host
touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/wrong-running-executable"
cat >"${ROOT}/wrong-tendril" <<'EOF'
#!/bin/sh
if [ "${1:-}" = --version ]; then
  printf 'tendril 0.5.8\n'
  exit 0
fi
exit 0
EOF
chmod 0755 "${ROOT}/wrong-tendril"
run_remote_git_upgrade_installer --version v0.5.8
recovery_marker="${HOSTFS}/var/lib/opentendril-upgrade/active"
recovery_transaction="$(cat "${recovery_marker}" 2>/dev/null || true)"
if [ "${status}" -ne 0 ] \
  && grep -q 'rollback failed' "${stderr_file}" \
  && [ -e "${recovery_marker}" ]; then
  chmod 0700 "${recovery_transaction}/rollback"
  set_fixture_path_owner "${recovery_transaction}/rollback/tendril" tendril tendril
  if [ -f "${recovery_transaction}/rollback/deployment-posture" ]; then
    set_fixture_path_owner "${recovery_transaction}/rollback/deployment-posture" tendril tendril
  fi
  rm -f "${ROOT}/state/wrong-running-executable"
  run_recovery_installer --recover-upgrade-active
  if [ "${status}" -eq 0 ] \
    && [ ! -e "${recovery_marker}" ] \
    && [ "$("${HOSTFS}/home/tendril/.local/bin/tendril" --version)" = 'tendril 0.3.12' ]; then
    pass "running same-version wrong executable is detected and exact rollback recovery completes after identity is restored"
  else
    fail "running same-version wrong executable is detected and exact rollback recovery completes after identity is restored" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
else
  fail "running same-version wrong executable is detected and exact rollback recovery completes after identity is restored" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

for old_version in 0.5.4 0.5.5; do
  new_governed_case
  FIXTURE_OLD_VERSION=${old_version}
  prepare_upgrade_host
  touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/health-candidate-fail"
  printf '0.5.8\n' >"${ROOT}/state/greenhouse-image-version"
  if [ "${old_version}" = 0.5.5 ]; then
    touch "${ROOT}/state/readiness-supported-failed"
  fi
  run_governed_upgrade_installer --pollinator-user alice --version v0.5.8
  if [ "${old_version}" = 0.5.4 ]; then
    if [ "${status}" -ne 0 ] \
      && grep -q 'Stem application health check failed after restart' "${stderr_file}" \
      && grep -q '^CMD curl http://127.0.0.1:8080/health$' "${events_file}" \
      && [ ! -e "${HOSTFS}/var/lib/opentendril-upgrade/active" ]; then
      pass "v0.5.4 without /ready uses the narrowly bounded legacy health-only recovery"
    else
      fail "v0.5.4 without /ready uses the narrowly bounded legacy health-only recovery" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") events=$(tr '\n' ' ' <"${events_file}")"
    fi
  else
    if [ "${status}" -ne 0 ] \
      && grep -q 'Stem required ingress readiness check failed after restart' "${stderr_file}" \
      && ! grep -q '^CMD curl http://127.0.0.1:18881/health$' "${events_file}" \
      && [ -e "${HOSTFS}/var/lib/opentendril-upgrade/active" ]; then
      pass "v0.5.5 readiness failure does not activate the v0.5.4 legacy fallback"
    else
      fail "v0.5.5 readiness failure does not activate the v0.5.4 legacy fallback" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") events=$(tr '\n' ' ' <"${events_file}")"
    fi
  fi
done

new_governed_case
FIXTURE_OLD_VERSION=0.5.6
prepare_remote_upgrade_host
touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/fail-install-tendril" "${ROOT}/state/fail-rollback-cp"
run_remote_git_upgrade_installer --version v0.5.8
recovery_marker="${HOSTFS}/var/lib/opentendril-upgrade/active"
recovery_transaction="$(cat "${recovery_marker}" 2>/dev/null || true)"
if [ "${status}" -ne 0 ] && [ -n "${recovery_transaction}" ] \
  && [[ "${recovery_transaction}" == "${HOSTFS}/var/lib/opentendril-upgrade/transaction."* ]]; then
  chmod 0700 "${recovery_transaction}/rollback"
  set_fixture_path_owner "${recovery_transaction}/rollback/tendril" tendril tendril
  if [ -f "${recovery_transaction}/rollback/deployment-posture" ]; then
    set_fixture_path_owner "${recovery_transaction}/rollback/deployment-posture" tendril tendril
  fi
  printf '#!/bin/sh\nexit 1\n' >"${recovery_transaction}/recovery-install.sh"
  chmod 0600 "${recovery_transaction}/recovery-install.sh"
  printf '%s  install.sh\n' "$(file_hash "${recovery_transaction}/recovery-install.sh")" >"${recovery_transaction}/checksums.txt"
  retained_recovery_hash="$(file_hash "${recovery_transaction}/recovery-install.sh")"
  original_checksums_hash="$(file_hash "${recovery_transaction}/checksums.txt")"
  chmod 0644 "${recovery_marker}"
  run_recovery_installer --recover-upgrade-active
  if [ "${status}" -ne 0 ] \
    && grep -q 'interrupted upgrade marker is missing or unsafe' "${stderr_file}" \
    && ! events_match '^CMD systemctl (stop|start) tendril.service$' \
    && [ "$(file_hash "${recovery_transaction}/recovery-install.sh")" = "${retained_recovery_hash}" ] \
    && [ "$(file_hash "${recovery_transaction}/checksums.txt")" = "${original_checksums_hash}" ] \
    && [ "$(cat "${recovery_marker}")" = "${recovery_transaction}" ]; then
    pass "unsafe affected-transaction recovery evidence is rejected before mutation and preserves original retained material"
  else
    fail "unsafe affected-transaction recovery evidence is rejected before mutation and preserves original retained material" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
  chmod 0600 "${recovery_marker}"
  rm -f "${ROOT}/state/fail-rollback-cp"
  run_recovery_installer --recover-upgrade-active
  if [ "${status}" -eq 0 ] \
    && [ ! -e "${recovery_marker}" ] \
    && [ "$("${HOSTFS}/home/tendril/.local/bin/tendril" --version)" = 'tendril 0.5.6' ] \
    && events_match '^CMD runuser -u tendril -- env -i .* /run/opentendril-version-probe\.'; then
    pass "affected v0.5.6 interrupted transaction recovers through the corrected entrypoint with verified original checksum evidence"
  else
    fail "affected v0.5.6 interrupted transaction recovers through the corrected entrypoint with verified original checksum evidence" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
else
  fail "affected v0.5.6 interrupted transaction is prepared for corrected recovery" "status=${status} marker=${recovery_transaction:-missing} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'tendril account does not exist' "${stderr_file}"; then
  pass "governed upgrade fails if tendril principal is missing"
else
  fail "governed upgrade fails if tendril principal is missing" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
write_os_release ubuntu 26.04
write_sudo_rs_privilege_listing
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -eq 0 ] \
  && [ -f "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" ] \
  && grep -q 'tendril-payload' "${HOSTFS}/home/tendril/.local/bin/tendril" \
  && grep -q 'does not qualify this Ubuntu release for fresh governed installation' "${stdout_file}" \
  && grep -q 'Fresh governed installation admits Ubuntu 24.04 LTS and Ubuntu 26.04 LTS' "${stdout_file}" \
  && grep -q 'Ubuntu 26.04 LTS is not qualified until a fresh-host record exists' "${stdout_file}"; then
  pass "valid Ubuntu 26.04 existing governed upgrade"
  if assert_no_upgrade_bootstrap "valid Ubuntu 26.04 existing governed upgrade"; then
    pass "Ubuntu 26.04 upgrade does not bootstrap Docker or the Stem principal"
  fi
  if assert_durable_untouched "Ubuntu 26.04 upgrade leaves durable Stem state untouched"; then
    :
  fi
  if assert_upgrade_sudo_posture "Ubuntu 26.04 upgrade does not depend on OpenTendril sudo provenance"; then
    pass "Ubuntu 26.04 upgrade leaves administrator sudo policy untouched"
  fi
  if grep -q 'timestamp_timeout' "${ROOT}/state/sudo-l"; then
    fail "Ubuntu 26.04 success fixture uses sudo-rs-shaped privilege-list output: listing still mentioned timestamp_timeout"
  else
    pass "Ubuntu 26.04 success fixture uses sudo-rs-shaped privilege-list output"
  fi
  if assert_no_sudo_timestamp_mutation "Ubuntu 26.04 upgrade performs no sudo timestamp mutation"; then
    pass "Ubuntu 26.04 upgrade performs no sudo timestamp mutation"
  fi
else
  fail "valid Ubuntu 26.04 existing governed upgrade" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") stdout=$(tr '\n' ' ' <"${stdout_file}")"
fi

new_governed_case
write_os_release debian 12
prepare_upgrade_host
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'requires Ubuntu' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "non-Ubuntu governed upgrade rejected"; then
    pass "non-Ubuntu governed upgrade rejected"
  fi
else
  fail "non-Ubuntu governed upgrade rejected" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
WSL_DISTRO=Ubuntu
prepare_upgrade_host
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'does not support WSL' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "WSL governed upgrade rejected"; then
    pass "WSL governed upgrade rejected"
  fi
else
  fail "WSL governed upgrade rejected" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
rm -rf "${HOSTFS}/run/user/2001"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q '/run/user/2001 is missing' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "missing tendril runtime directory fails before mutation"; then
    pass "missing tendril runtime directory fails before mutation"
  fi
else
  fail "missing tendril runtime directory fails before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
printf 'root\n' >"${ROOT}/meta/owners/%run%user%2001"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q '/run/user/2001 is owned by root' "${stderr_file}"; then
  if [ "$(cat "${ROOT}/meta/owners/%run%user%2001")" = root ]; then
    if assert_upgrade_preflight_unmutated "wrong-owner tendril runtime directory fails before mutation"; then
      pass "wrong-owner tendril runtime directory fails before mutation"
    fi
  else
    fail "wrong-owner tendril runtime directory fails before mutation: ownership was repaired"
  fi
else
  fail "wrong-owner tendril runtime directory fails before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
rm -f "${ROOT}/state/docker-rootless-ready"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -qi 'failed to query the tendril Docker daemon\|will not install, start, or repair Docker' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "unreachable tendril Docker fails before mutation"; then
    pass "unreachable tendril Docker fails before mutation"
  fi
else
  fail "unreachable tendril Docker fails before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
printf '[name=seccomp]\n' >"${ROOT}/state/docker-tendril-info"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -qi 'not rootless' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "non-rootless tendril Docker fails before mutation"; then
    pass "non-rootless tendril Docker fails before mutation"
  fi
else
  fail "non-rootless tendril Docker fails before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
touch "${ROOT}/state/active/docker.service"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'docker.service is active' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "upgrade rejects active rootful docker.service"; then
    pass "upgrade rejects active rootful docker.service"
  fi
else
  fail "upgrade rejects active rootful docker.service" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
touch "${ROOT}/state/enabled/docker.socket"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -qi 'enabled' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "upgrade rejects enabled rootful docker.socket"; then
    pass "upgrade rejects enabled rootful docker.socket"
  fi
else
  fail "upgrade rejects enabled rootful docker.socket" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
printf '[name=seccomp]\n' >"${ROOT}/state/docker-info"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -qi 'rootful' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "upgrade rejects usable ambient rootful Docker"; then
    pass "upgrade rejects usable ambient rootful Docker"
  fi
else
  fail "upgrade rejects usable ambient rootful Docker" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
printf 'root\n' >"${ROOT}/meta/owners/%home%tendril"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q '/home/tendril is owned by root' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "invalid Stem home ownership fails before mutation"; then
    pass "invalid Stem home ownership fails before mutation"
  fi
else
  fail "invalid Stem home ownership fails before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
printf 'tendril:$6$notlocked:19600:0:99999:7:::\n' >"${HOSTFS}/etc/shadow.tmp"
grep -v '^tendril:' "${HOSTFS}/etc/shadow" >>"${HOSTFS}/etc/shadow.tmp"
mv "${HOSTFS}/etc/shadow.tmp" "${HOSTFS}/etc/shadow"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -qi 'interactive password' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "interactive Stem principal fails before mutation"; then
    pass "interactive Stem principal fails before mutation"
  fi
else
  fail "interactive Stem principal fails before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
preseed_tendril_user with-subid
rm -rf "${HOSTFS}/home/tendril"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q '/home/tendril is missing' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "missing Stem home fails before mutation"; then
    pass "missing Stem home fails before mutation"
  fi
else
  fail "missing Stem home fails before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
rm -f "${HOSTFS}/home/tendril/.local/bin/tendril"
mkdir -p "${HOSTFS}/home/tendril/.local/bin/tendril"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'not a regular file' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "protected Stem directory fails before mutation"; then
    pass "protected Stem directory fails before mutation"
  fi
else
  fail "protected Stem directory fails before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
printf 'root\n' >"${ROOT}/meta/owners/%home%tendril%.local%bin%tendril"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'owned by root' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "invalid protected Stem owner fails before mutation"; then
    pass "invalid protected Stem owner fails before mutation"
  fi
else
  fail "invalid protected Stem owner fails before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
mkdir -p "${ROOT}/meta/groups"
printf 'alice\n' >"${ROOT}/meta/groups/%home%tendril%.local%bin%tendril"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'group is alice' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "invalid protected Stem group fails before mutation"; then
    pass "invalid protected Stem group fails before mutation"
  fi
else
  fail "invalid protected Stem group fails before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
chmod 0755 "${HOSTFS}/home/tendril/.local/bin/tendril"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'mode is 755' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "invalid protected Stem mode fails before mutation"; then
    pass "invalid protected Stem mode fails before mutation"
  fi
else
  fail "invalid protected Stem mode fails before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
run_governed_upgrade_installer --pollinator-user tendril
if [ "${status}" -ne 0 ] && grep -q 'cannot be tendril' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "Pollinator/Stem overlap fails before mutation"; then
    pass "Pollinator/Stem overlap fails before mutation"
  fi
else
  fail "Pollinator/Stem overlap fails before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
printf 'alice tendril\n' >"${ROOT}/state/groups-alice"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] && grep -q 'is in group tendril' "${stderr_file}"; then
  if assert_upgrade_preflight_unmutated "Pollinator in Stem group fails before mutation"; then
    pass "Pollinator in Stem group fails before mutation"
  fi
else
  fail "Pollinator in Stem group fails before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
rewrite_host_file "${HOSTFS}/etc/sudoers" <<'EOF'
Defaults env_reset
alice ALL=(ALL:ALL) NOPASSWD: ALL
#includedir /etc/sudoers.d
EOF
cat >"${ROOT}/state/sudo-l" <<'EOF'
User alice may run the following commands on this host:
    (ALL) NOPASSWD: ALL
EOF
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -eq 0 ] \
  && grep -q 'governed upgrade completed' "${stdout_file}" \
  && grep -q 'Boundary warning: passwordless or cached sudo escalation was detected' "${stdout_file}" \
  && grep -q 'Review it with tendril hardiness' "${stdout_file}"; then
  pass "governed upgrade reports existing NOPASSWD posture instead of rejecting it"
  if assert_upgrade_sudo_posture "governed upgrade with NOPASSWD leaves policy untouched"; then
    pass "governed upgrade with NOPASSWD leaves policy and cache untouched"
  fi
else
  fail "governed upgrade reports existing NOPASSWD posture instead of rejecting it" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") stdout=$(tr '\n' ' ' <"${stdout_file}")"
fi

new_governed_case
prepare_upgrade_host
touch "${ROOT}/state/passwordless-tendril"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -eq 0 ] \
  && grep -q 'governed upgrade completed' "${stdout_file}" \
  && grep -q 'Boundary warning: passwordless or cached sudo escalation was detected' "${stdout_file}" \
  && grep -q 'Review it with tendril hardiness' "${stdout_file}"; then
  pass "governed upgrade reports cached escalation instead of rejecting it"
  if assert_upgrade_sudo_posture "governed upgrade with cached escalation leaves policy untouched"; then
    pass "governed upgrade with cached escalation does not invalidate the cache"
  fi
else
  fail "governed upgrade reports cached escalation instead of rejecting it" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") stdout=$(tr '\n' ' ' <"${stdout_file}")"
fi

new_governed_case
prepare_upgrade_host
rm -f "${HOSTFS}/etc/sudoers.d/opentendril-p2"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -eq 0 ] \
  && grep -q 'governed upgrade completed' "${stdout_file}" \
  && [ ! -e "${HOSTFS}/etc/sudoers.d/opentendril-p2" ]; then
  pass "governed upgrade with sudo authority succeeds without the legacy drop-in"
  if assert_upgrade_sudo_posture "upgrade without the legacy drop-in leaves policy untouched"; then
    pass "upgrade without the legacy drop-in leaves sudo policy untouched"
  fi
else
  fail "governed upgrade with sudo authority succeeds without the legacy drop-in" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") stdout=$(tr '\n' ' ' <"${stdout_file}")"
fi

new_governed_case
prepare_upgrade_host
write_sudo_rs_privilege_listing
legacy_sudoers_file="${HOSTFS}/etc/sudoers.d/opentendril-p2"
rewrite_host_file "${legacy_sudoers_file}" <<'EOF'
Defaults:alice timestamp_timeout=37
# legacy administrator file; installer must preserve these exact bytes
EOF
chmod 0644 "${legacy_sudoers_file}"
printf 'alice\n' >"${ROOT}/meta/owners/%etc%sudoers.d%opentendril-p2"
printf 'alice\n' >"${ROOT}/meta/groups/%etc%sudoers.d%opentendril-p2"
rewrite_host_file "${HOSTFS}/etc/sudoers" <<'EOF'
Defaults env_reset
Defaults timestamp_timeout=23
root ALL=(ALL:ALL) ALL
EOF
printf 'Defaults timestamp_timeout=11\n' >"${HOSTFS}/etc/sudoers.d/99-timeout"
printf 'Defaults env_reset\n' >"${HOSTFS}/etc/sudoers-rs"
cp -a "${legacy_sudoers_file}" "${ROOT}/legacy-sudoers.before"
touch "${ROOT}/state/visudo-c-fail"
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -eq 0 ] \
  && grep -q 'governed upgrade completed' "${stdout_file}" \
  && cmp -s "${legacy_sudoers_file}" "${ROOT}/legacy-sudoers.before" \
  && [ "$(stat -c '%a' "${legacy_sudoers_file}")" = 644 ] \
  && [ "$(cat "${ROOT}/meta/owners/%etc%sudoers.d%opentendril-p2")" = alice ] \
  && [ "$(cat "${ROOT}/meta/groups/%etc%sudoers.d%opentendril-p2")" = alice ] \
  && ! events_match '^CMD visudo '; then
  pass "upgrade ignores host timeout/include/owner/mode provenance and preserves legacy bytes"
  if assert_upgrade_sudo_posture "noncanonical sudo policy upgrade remains observational"; then
    pass "noncanonical sudo policy and legacy file are byte-identical after upgrade"
  fi
else
  fail "upgrade ignores host timeout/include/owner/mode provenance and preserves legacy bytes" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") stdout=$(tr '\n' ' ' <"${stdout_file}") events=$(tr '\n' ' ' <"${events_file}")"
fi

new_governed_case
prepare_upgrade_host
rm -f "${HOSTFS}/etc/sudoers.d/opentendril-p2"
cat >"${ROOT}/state/sudo-l" <<'EOF'
User alice is not allowed to run sudo on testhost.
EOF
run_governed_upgrade_installer --pollinator-user alice --version v0.3.0
if [ "${status}" -eq 0 ] \
  && grep -q 'governed upgrade completed' "${stdout_file}" \
  && ! grep -q 'Boundary warning:' "${stdout_file}"; then
  pass "Pollinator without sudo authority remains upgrade-admissible"
  if assert_upgrade_sudo_posture "upgrade without Pollinator sudo authority leaves policy untouched"; then
    pass "upgrade without Pollinator sudo authority leaves sudo policy untouched"
  fi
else
  fail "Pollinator without sudo authority remains upgrade-admissible" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") stdout=$(tr '\n' ' ' <"${stdout_file}")"
fi

greenhouse_wrapper_test=""
greenhouse_wrapper_out=""
greenhouse_wrapper_err=""
greenhouse_wrapper_status=0

prepare_installed_greenhouse_wrapper() {
  local installed="${HOSTFS}${GREENHOUSE_WRAPPER}"
  if [ ! -f "${installed}" ]; then
    fail "installed Greenhouse wrapper is present" "missing ${installed}"
    return 1
  fi
  greenhouse_wrapper_test="${ROOT}/greenhouse-wrapper-test"
  greenhouse_wrapper_out="${ROOT}/greenhouse-wrapper.stdout"
  greenhouse_wrapper_err="${ROOT}/greenhouse-wrapper.stderr"
  sed \
    -e "s|^SOCKET_CHECK_PATH=.*|SOCKET_CHECK_PATH='${HOSTFS}/var/lib/opentendril-transport/stem.sock'|" \
    -e "s|^DOCKER_BIN=.*|DOCKER_BIN='${SHIM_DIR}/docker'|" \
    -e "s|^RUNUSER_BIN=.*|RUNUSER_BIN='${SHIM_DIR}/runuser'|" \
    -e "s|^ID_BIN=.*|ID_BIN='${SHIM_DIR}/wrapper-id'|" \
    "${installed}" >"${greenhouse_wrapper_test}"
  chmod 0755 "${greenhouse_wrapper_test}"
  write_exec "${SHIM_DIR}/wrapper-id" <<EOF
#!/bin/sh
if [ "\$1" = -u ] && [ -f "${ROOT}/state/wrapper-nonroot" ]; then
  printf '1000\\n'
else
  printf '0\\n'
fi
EOF
  write_exec "${SHIM_DIR}/runuser" <<EOF
#!/bin/sh
. "${SHIM_DIR}/hostpath.lib"
logcmd runuser "\$*"
[ "\$1" = -u ] && [ "\$2" = tendril ] && [ "\$3" = -- ] || exit 1
shift 3
exec "\$@"
EOF
}

run_installed_greenhouse_wrapper() {
  set +e
  /usr/bin/env \
    DOCKER_HOST=tcp://127.0.0.1:2375 \
    DOCKER_CONTEXT=attacker-selected \
    DOCKER_CONFIG=/tmp/attacker-docker-config \
    DOCKER_OPTS=--privileged \
    IMAGE=attacker-selected-image \
    STEM_TRANSPORT=tcp \
    STEM_SOCKET=/etc/passwd \
    UI_BIND=0.0.0.0 \
    UI_PORT=80 \
    "${greenhouse_wrapper_test}" "$@" >"${greenhouse_wrapper_out}" 2>"${greenhouse_wrapper_err}"
  greenhouse_wrapper_status=$?
  set -e
}

create_governed_stem_socket_fixture() {
  local socket_path="${HOSTFS}/var/lib/opentendril-transport/stem.sock"
  mkdir -p "$(dirname "${socket_path}")"
  rm -f "${socket_path}"
  python3 - "${socket_path}" <<'PY'
import socket
import sys

listener = socket.socket(socket.AF_UNIX)
listener.bind(sys.argv[1])
listener.close()
PY
}

assert_greenhouse_artifact_rejected() {
  local name=$1
  local reason=$2
  if [ "${status}" -eq 0 ]; then
    fail "${name}: installer succeeded unexpectedly" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
    return 1
  fi
  if grep -qi "${reason}" "${stderr_file}"; then
    if events_match '^CMD docker .* load '; then
      fail "${name}: Docker load ran after the artifact was rejected" "events=$(tr '\n' ' ' <"${events_file}")"
      return 1
    fi
    if [ -e "${HOSTFS}${GREENHOUSE_WRAPPER}" ]; then
      fail "${name}: installed wrapper was replaced after artifact rejection"
      return 1
    fi
    pass "${name}"
    return 0
  fi
  fail "${name}: rejection was not diagnostic" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  return 1
}

# --- installed Greenhouse artifact and bounded lifecycle -------------------

new_governed_case
run_governed_installer --pollinator-user alice --version v0.3.13
if assert_governed_success_core "governed install verifies and stages Greenhouse without starting it"; then
  greenhouse_wrapper_path="${HOSTFS}${GREENHOUSE_WRAPPER}"
  if events_match 'CMD curl https://github.com/opentendril/opentendril/releases/download/v0.3.13/checksums.txt' \
    && events_match 'CMD curl https://github.com/opentendril/opentendril/releases/download/v0.3.13/opentendril-greenhouse-linux-amd64.tar.gz' \
    && events_match "CMD curl https://raw.githubusercontent.com/opentendril/opentendril/${FIXTURE_REVISION}/VERSION" \
    && events_match 'CMD git ls-remote https://github.com/opentendril/opentendril.git refs/tags/v0.3.13'; then
    pass "Greenhouse archive, canonical VERSION, and source revision come from the pinned release"
  else
    fail "Greenhouse archive, canonical VERSION, and source revision come from the pinned release" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  greenhouse_verify_line=$(grep -n 'CMD python3 .*opentendril-greenhouse-linux-amd64.tar.gz' "${events_file}" | head -1 | cut -d: -f1)
  greenhouse_checksum_line=$(grep -n 'CMD sha256sum .*opentendril-greenhouse-linux-amd64.tar.gz' "${events_file}" | head -1 | cut -d: -f1)
  greenhouse_load_line=$(grep -n '^CMD docker --host=unix:///run/user/2001/docker.sock load$' "${events_file}" | head -1 | cut -d: -f1)
  if [ -n "${greenhouse_verify_line}" ] && [ -n "${greenhouse_checksum_line}" ] && [ -n "${greenhouse_load_line}" ] \
    && [ "${greenhouse_checksum_line}" -lt "${greenhouse_verify_line}" ] \
    && [ "${greenhouse_verify_line}" -lt "${greenhouse_load_line}" ] \
    && events_match '^CMD sudo -u tendril .*DOCKER_HOST=unix:///run/user/2001/docker.sock docker --host=unix:///run/user/2001/docker.sock load$' \
    && events_match '^CMD docker --host=unix:///run/user/2001/docker.sock load$'; then
    pass "Greenhouse checksum and metadata verification precede a streamed load into tendril rootless Docker"
  else
    fail "Greenhouse checksum and metadata verification precede a streamed load into tendril rootless Docker" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if events_match 'CMD docker --host=unix:///run/user/2001/docker.sock image inspect .*opentendril-greenhouse:0.3.13' \
    && grep -q "IMAGE='opentendril-greenhouse:0.3.13'" "${greenhouse_wrapper_path}" \
    && grep -q "IMAGE_ID='sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'" "${greenhouse_wrapper_path}" \
    && ! events_match '^CMD docker .* run '; then
    pass "installed wrapper uses the exact verified image and install does not start Greenhouse"
  else
    fail "installed wrapper uses the exact verified image and install does not start Greenhouse" "events=$(tr '\n' ' ' <"${events_file}")"
  fi
  if [ "$(stat -c '%a' "${greenhouse_wrapper_path}")" = 755 ] \
    && [ "$(cat "${ROOT}/meta/owners/%usr%local%sbin%opentendril-greenhouse")" = root ] \
    && [ "$(cat "${ROOT}/meta/groups/%usr%local%sbin%opentendril-greenhouse")" = root ] \
    && grep -q 'start|stop|restart|status|check|address' "${greenhouse_wrapper_path}"; then
    pass "installed lifecycle wrapper is root-owned mode 0755 with only the approved verbs"
  else
    fail "installed lifecycle wrapper is root-owned mode 0755 with only the approved verbs"
  fi
  prepare_installed_greenhouse_wrapper
else
  fail "Greenhouse positive artifact fixture failed before focused assertions" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
FIXTURE_MISSING_GREENHOUSE=1
run_governed_installer --pollinator-user alice --version v0.3.13
assert_greenhouse_artifact_rejected "missing Greenhouse artifact is rejected before load" "failed to download"

new_governed_case
FIXTURE_MISSING_GREENHOUSE_CHECKSUM=1
run_governed_installer --pollinator-user alice --version v0.3.13
assert_greenhouse_artifact_rejected "missing Greenhouse checksum entry is rejected before load" "no entry for opentendril-greenhouse-linux-amd64.tar.gz"

new_governed_case
FIXTURE_BAD_GREENHOUSE_CHECKSUM=1
run_governed_installer --pollinator-user alice --version v0.3.13
assert_greenhouse_artifact_rejected "Greenhouse checksum mismatch is rejected before load" "SHA-256 mismatch for opentendril-greenhouse-linux-amd64.tar.gz"

new_governed_case
FIXTURE_CORRUPT_GREENHOUSE=1
run_governed_installer --pollinator-user alice --version v0.3.13
assert_greenhouse_artifact_rejected "malformed Greenhouse image archive is rejected before load" "archive is malformed"

new_governed_case
FIXTURE_IMAGE_VERSION=9.9.9
run_governed_installer --pollinator-user alice --version v0.3.13
assert_greenhouse_artifact_rejected "Greenhouse VERSION label incoherence is rejected before load" "OCI version label does not match canonical VERSION"

new_governed_case
FIXTURE_IMAGE_REVISION=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
run_governed_installer --pollinator-user alice --version v0.3.13
assert_greenhouse_artifact_rejected "Greenhouse source-revision incoherence is rejected before load" "OCI source revision label does not match the pinned release tag"

new_governed_case
FIXTURE_IMAGE_ARCH=arm64
run_governed_installer --pollinator-user alice --version v0.3.13
assert_greenhouse_artifact_rejected "Greenhouse architecture incoherence is rejected before load" "image is not linux/amd64"

new_governed_case
FIXTURE_IMAGE_TAG=opentendril-greenhouse:other
run_governed_installer --pollinator-user alice --version v0.3.13
assert_greenhouse_artifact_rejected "Greenhouse tag incoherence is rejected before load" "image tag does not match the pinned release identity"

new_governed_case
FIXTURE_CANONICAL_VERSION=0.3.99
run_governed_installer --pollinator-user alice --version v0.3.13
assert_greenhouse_artifact_rejected "canonical VERSION and expected release tag must agree" "canonical VERSION 0.3.99 does not match release tag v0.3.13"

new_governed_case
run_governed_installer --pollinator-user alice --version v0.3.13
if assert_governed_success_core "Greenhouse lifecycle fixture installation"; then
  prepare_installed_greenhouse_wrapper
  if grep -q '^DOCKER_BIN=.*/docker' "${greenhouse_wrapper_test}" \
    && grep -q '^RUNUSER_BIN=.*/runuser' "${greenhouse_wrapper_test}" \
    && ! grep -Eq 'compose|docker-compose|sudoers|NOPASSWD' "${greenhouse_wrapper_test}"; then
    pass "fixed lifecycle wrapper has no Compose, sudoers, or generic frontend surface"
  else
    fail "fixed lifecycle wrapper has no Compose, sudoers, or generic frontend surface"
  fi

  : >"${events_file}"
  run_installed_greenhouse_wrapper address
  if [ "${greenhouse_wrapper_status}" -eq 0 ] \
    && [ "$(cat "${greenhouse_wrapper_out}")" = 'http://127.0.0.1:4173' ] \
    && ! events_match '^CMD docker '; then
    pass "address reports the fixed loopback URL without mutating or querying Docker"
  else
    fail "address reports the fixed loopback URL without mutating or querying Docker" "stdout=$(tr '\n' ' ' <"${greenhouse_wrapper_out}") stderr=$(tr '\n' ' ' <"${greenhouse_wrapper_err}")"
  fi

  run_installed_greenhouse_wrapper start --privileged
  if [ "${greenhouse_wrapper_status}" -ne 0 ] && grep -q 'exactly one supported verb' "${greenhouse_wrapper_err}"; then
    pass "arbitrary lifecycle arguments are rejected"
  else
    fail "arbitrary lifecycle arguments are rejected" "status=${greenhouse_wrapper_status} stderr=$(tr '\n' ' ' <"${greenhouse_wrapper_err}")"
  fi
  run_installed_greenhouse_wrapper --help
  if [ "${greenhouse_wrapper_status}" -ne 0 ] && grep -q 'unsupported verb' "${greenhouse_wrapper_err}"; then
    pass "unsupported lifecycle verbs are rejected"
  else
    fail "unsupported lifecycle verbs are rejected" "status=${greenhouse_wrapper_status} stderr=$(tr '\n' ' ' <"${greenhouse_wrapper_err}")"
  fi
  : >"${ROOT}/state/wrapper-nonroot"
  run_installed_greenhouse_wrapper start
  rm -f "${ROOT}/state/wrapper-nonroot"
  if [ "${greenhouse_wrapper_status}" -ne 0 ] \
    && grep -q 'requires an explicit administrator invocation' "${greenhouse_wrapper_err}" \
    && ! events_match '^CMD runuser '; then
    pass "ordinary invocation cannot self-elevate or execute as tendril"
  else
    fail "ordinary invocation cannot self-elevate or execute as tendril" "status=${greenhouse_wrapper_status} stderr=$(tr '\n' ' ' <"${greenhouse_wrapper_err}")"
  fi

  transport_socket="${HOSTFS}/var/lib/opentendril-transport/stem.sock"
  mkdir -p "$(dirname "${transport_socket}")"
  rm -f "${transport_socket}"
  run_installed_greenhouse_wrapper start
  if [ "${greenhouse_wrapper_status}" -ne 0 ] \
    && grep -q 'governed Stem Unix socket is missing or not a socket' "${greenhouse_wrapper_err}" \
    && ! events_match '^CMD docker .* run '; then
    pass "start fails clearly when the Stem Unix socket is absent and never falls back to TCP"
  else
    fail "start fails clearly when the Stem Unix socket is absent and never falls back to TCP" "status=${greenhouse_wrapper_status} stderr=$(tr '\n' ' ' <"${greenhouse_wrapper_err}")"
  fi
  printf 'not-a-socket\n' >"${transport_socket}"
  run_installed_greenhouse_wrapper restart
  if [ "${greenhouse_wrapper_status}" -ne 0 ] \
    && grep -q 'governed Stem Unix socket is missing or not a socket' "${greenhouse_wrapper_err}" \
    && ! events_match '^CMD docker .* restart '; then
    pass "restart rejects a non-socket Stem path without selecting TCP"
  else
    fail "restart rejects a non-socket Stem path without selecting TCP" "status=${greenhouse_wrapper_status} stderr=$(tr '\n' ' ' <"${greenhouse_wrapper_err}")"
  fi

  create_governed_stem_socket_fixture
  : >"${events_file}"
  run_installed_greenhouse_wrapper start
  run_event=$(grep '^CMD docker .* run ' "${events_file}" | head -1)
  run_args=${run_event#* run }
  mount_count=$(printf '%s\n' "${run_args}" | grep -o -- '--mount' | wc -l | tr -d '[:space:]')
  tmpfs_count=$(printf '%s\n' "${run_args}" | grep -o -- '--tmpfs' | wc -l | tr -d '[:space:]')
  env_count=$(printf '%s\n' "${run_args}" | grep -o -- '--env' | wc -l | tr -d '[:space:]')
  if [ "${greenhouse_wrapper_status}" -eq 0 ] \
    && [ "${mount_count}" = 1 ] \
    && [ "${tmpfs_count}" = 2 ] \
    && [ "${env_count}" = 2 ] \
    && [[ "${run_args}" == *'--publish 127.0.0.1:4173:8080'* ]] \
    && [[ "${run_args}" == *'--mount type=bind,source=/var/lib/opentendril-transport,target=/var/lib/opentendril-transport,readonly'* ]] \
    && [[ "${run_args}" == *'--env STEM_TRANSPORT=unix'* ]] \
    && [[ "${run_args}" == *'--env STEM_SOCKET=/var/lib/opentendril-transport/stem.sock'* ]] \
    && [[ "${run_args}" == *'--read-only'* ]] \
    && [[ "${run_args}" == *'--tmpfs /tmp'* ]] \
    && [[ "${run_args}" == *'--tmpfs /etc/nginx/conf.d:uid=101,gid=101,mode=0755'* ]] \
    && [[ "${run_args}" == *'--cap-drop ALL'* ]] \
    && [[ "${run_args}" == *'--security-opt no-new-privileges:true'* ]] \
    && [[ "${run_args}" == *'--health-cmd wget -q -O /dev/null http://127.0.0.1:8080/'* ]] \
    && [[ "${run_args}" == *'--restart unless-stopped'* ]] \
    && [[ "${run_args}" == *'--pull=never'* ]] \
    && [[ "${run_args}" == *'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'* ]] \
    && ! printf '%s\n' "${run_args}" | grep -Eqi '/home/tendril|docker\.sock|/run/user|BOTANIST|provider|pollinator|substrate|terrarium|--privileged|--cap-add|STEM_TRANSPORT=tcp|0\.0\.0\.0'; then
    pass "start uses fixed loopback, exact read-only transport mount, hardened container, and no protected authority"
  else
    fail "start uses fixed loopback, exact read-only transport mount, hardened container, and no protected authority" "status=${greenhouse_wrapper_status} run=${run_args} stderr=$(tr '\n' ' ' <"${greenhouse_wrapper_err}")"
  fi
  if events_match '^DOCKER_ENV host=unix:///run/user/2001/docker.sock context= transport= socket= image= opts=$'; then
    pass "caller Docker, Stem, image, port, and bind overrides are ignored safely"
  else
    fail "caller Docker, Stem, image, port, and bind overrides are ignored safely" "env-events=$(grep '^DOCKER_ENV' "${events_file}" | tr '\n' ' ')"
  fi
  if [ "$(cat "${ROOT}/state/greenhouse-run-count")" = 1 ]; then
    pass "first start creates exactly one Greenhouse instance"
  else
    fail "first start creates exactly one Greenhouse instance"
  fi

  run_installed_greenhouse_wrapper start
  if [ "${greenhouse_wrapper_status}" -eq 0 ] \
    && [ "$(cat "${ROOT}/state/greenhouse-run-count")" = 1 ] \
    && grep -q 'already running' "${greenhouse_wrapper_out}"; then
    pass "repeated start is idempotent and creates no duplicate container"
  else
    fail "repeated start is idempotent and creates no duplicate container" "status=${greenhouse_wrapper_status} stdout=$(tr '\n' ' ' <"${greenhouse_wrapper_out}")"
  fi

  lifecycle_mutations_before=$(grep -Ec '^CMD docker .* (run|container (start|stop|restart|rm))' "${events_file}" || true)
  run_installed_greenhouse_wrapper status
  lifecycle_mutations_after=$(grep -Ec '^CMD docker .* (run|container (start|stop|restart|rm))' "${events_file}" || true)
  if [ "${greenhouse_wrapper_status}" -eq 0 ] \
    && grep -q 'Greenhouse: running (health: healthy; image: sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef)' "${greenhouse_wrapper_out}" \
    && [ "${lifecycle_mutations_before}" = "${lifecycle_mutations_after}" ]; then
    pass "status reports truthful running and health state without mutation"
  else
    fail "status reports truthful running and health state without mutation" "stdout=$(tr '\n' ' ' <"${greenhouse_wrapper_out}")"
  fi
  run_installed_greenhouse_wrapper check
  if [ "${greenhouse_wrapper_status}" -eq 0 ] \
    && grep -q 'healthy on local Unix transport' "${greenhouse_wrapper_out}" \
    && ! grep -Eqi 'botanist|api-key|authorization|http.*(/v1|/health)' "${events_file}"; then
    pass "check is deterministic and requires no Botanist authority or authenticated Stem probe"
  else
    fail "check is deterministic and requires no Botanist authority or authenticated Stem probe" "status=${greenhouse_wrapper_status} stdout=$(tr '\n' ' ' <"${greenhouse_wrapper_out}")"
  fi
  run_installed_greenhouse_wrapper address
  if [ "${greenhouse_wrapper_status}" -eq 0 ] && [ "$(cat "${greenhouse_wrapper_out}")" = 'http://127.0.0.1:4173' ]; then
    pass "address remains fixed after lifecycle operations"
  else
    fail "address remains fixed after lifecycle operations"
  fi

  printf '%s\n' 'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa' >"${ROOT}/state/greenhouse-tag-image-id"
  : >"${events_file}"
  run_installed_greenhouse_wrapper start
  if [ "${greenhouse_wrapper_status}" -ne 0 ] \
    && grep -q 'tag no longer identifies the verified release image' "${greenhouse_wrapper_err}" \
    && ! events_match '^CMD docker .* run '; then
    pass "lifecycle refuses a changed mutable tag and never runs an unverified image"
  else
    fail "lifecycle refuses a changed mutable tag and never runs an unverified image" "status=${greenhouse_wrapper_status} stderr=$(tr '\n' ' ' <"${greenhouse_wrapper_err}")"
  fi
  printf '%s\n' 'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef' >"${ROOT}/state/greenhouse-tag-image-id"

  run_installed_greenhouse_wrapper restart
  if [ "${greenhouse_wrapper_status}" -eq 0 ] \
    && events_match '^CMD docker --host=unix:///run/user/2001/docker.sock container restart opentendril-greenhouse$' \
    && [ "$(cat "${ROOT}/state/greenhouse-run-count")" = 1 ]; then
    pass "restart preserves the fixed configuration without duplicate instances"
  else
    fail "restart preserves the fixed configuration without duplicate instances" "status=${greenhouse_wrapper_status} stderr=$(tr '\n' ' ' <"${greenhouse_wrapper_err}")"
  fi
  run_installed_greenhouse_wrapper stop
  if [ "${greenhouse_wrapper_status}" -eq 0 ] \
    && events_match '^CMD docker --host=unix:///run/user/2001/docker.sock container stop opentendril-greenhouse$' \
    && grep -q 'Stem was not changed' "${greenhouse_wrapper_out}" \
    && ! grep -Eq '^CMD systemctl .*tendril|^CMD docker .* (stop|restart|rm) tendril' "${events_file}"; then
    pass "stop affects only Greenhouse and leaves Stem untouched"
  else
    fail "stop affects only Greenhouse and leaves Stem untouched" "status=${greenhouse_wrapper_status} events=$(tr '\n' ' ' <"${events_file}")"
  fi
  run_installed_greenhouse_wrapper status
  if [ "${greenhouse_wrapper_status}" -eq 0 ] && grep -q 'Greenhouse: exited' "${greenhouse_wrapper_out}"; then
    pass "status truthfully reports stopped Greenhouse"
  else
    fail "status truthfully reports stopped Greenhouse" "stdout=$(tr '\n' ' ' <"${greenhouse_wrapper_out}")"
  fi
  run_installed_greenhouse_wrapper check
  if [ "${greenhouse_wrapper_status}" -ne 0 ] && grep -q 'not running' "${greenhouse_wrapper_err}"; then
    pass "check fails clearly while Greenhouse is stopped"
  else
    fail "check fails clearly while Greenhouse is stopped" "status=${greenhouse_wrapper_status} stderr=$(tr '\n' ' ' <"${greenhouse_wrapper_err}")"
  fi
  run_installed_greenhouse_wrapper start
  if [ "${greenhouse_wrapper_status}" -eq 0 ] \
    && [ "$(cat "${ROOT}/state/greenhouse-run-count")" = 1 ] \
    && events_match '^CMD docker --host=unix:///run/user/2001/docker.sock container start opentendril-greenhouse$'; then
    pass "start resumes the stable stopped instance without creating a duplicate"
  else
    fail "start resumes the stable stopped instance without creating a duplicate" "status=${greenhouse_wrapper_status} stderr=$(tr '\n' ' ' <"${greenhouse_wrapper_err}")"
  fi
else
  fail "Greenhouse lifecycle fixture installation failed" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

# --- remote-git posture ------------------------------------------------------

new_case
run_installer --governed --governed-remote-git
assert_failure_no_extract "--governed and --governed-remote-git are mutually exclusive"
if grep -q 'mutually exclusive' "${stderr_file}"; then
  pass "--governed and --governed-remote-git are mutually exclusive"
else
  fail "--governed and --governed-remote-git are mutually exclusive" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_case
run_installer --governed-remote-git --pollinator-user alice
assert_failure_no_extract "--pollinator-user is rejected by remote-git before install"
if grep -q 'not valid with the remote-git posture' "${stderr_file}"; then
  pass "--pollinator-user is rejected by remote-git before install"
else
  fail "--pollinator-user is rejected by remote-git before install" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

assert_remote_git_success() {
  local name=$1
  if [ "${status}" -ne 0 ]; then
    fail "${name}" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
    return 1
  fi
  if ! grep -q '^Posture:     remote-git$' "${stdout_file}"; then
    fail "${name}: success text" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
    return 1
  fi
  if grep -q '^Posture:     GOVERNED$' "${stdout_file}"; then
    fail "${name}: reported the full governed posture"
    return 1
  fi
  local stem="${HOSTFS}/home/tendril/.local/bin/tendril"
  local unit="${HOSTFS}/usr/local/lib/systemd/system/tendril.service"
  local posture="${HOSTFS}/home/tendril/.tendril/deployment-posture"
  local admin_entrypoint="${HOSTFS}/usr/local/sbin/tendril"
  local gitconfig="${HOSTFS}/home/tendril/.gitconfig"
  local hooks="${HOSTFS}/home/tendril/.config/opentendril/git-hooks"
  local template="${HOSTFS}/home/tendril/.config/opentendril/git-template"
  if [ ! -f "${stem}" ] || [ "$(stat -c '%a' "${stem}")" != 750 ]; then
    fail "${name}: protected binary mode" "mode=$(stat -c '%a' "${stem}" 2>/dev/null || echo missing)"
    return 1
  fi
  if [ "$(stat -c '%a' "${HOSTFS}/home/tendril")" != 750 ]; then
    fail "${name}: home mode" "mode=$(stat -c '%a' "${HOSTFS}/home/tendril")"
    return 1
  fi
  if [ "$(cat "${ROOT}/meta/owners/%home%tendril%.local%bin%tendril")" != "tendril" ]; then
    fail "${name}: binary owner"
    return 1
  fi
  if [ ! -f "${posture}" ] || [ "$(cat "${posture}")" != "remote-git" ] || [ "$(stat -c '%a' "${posture}")" != 600 ]; then
    fail "${name}: posture file" "posture=$(cat "${posture}" 2>/dev/null || echo missing)"
    return 1
  fi
  if [ ! -f "${admin_entrypoint}" ] || [ "$(stat -c '%a' "${admin_entrypoint}")" != 755 ] \
    || [ "$(cat "${ROOT}/meta/owners/%usr%local%sbin%tendril" 2>/dev/null || true)" != root ] \
    || [ "$(cat "${ROOT}/meta/groups/%usr%local%sbin%tendril" 2>/dev/null || true)" != root ] \
    || ! cmp -s "${admin_entrypoint}" "${FIXTURE_DIR}/tendril-upgrade.sh"; then
    fail "${name}: native upgrade entrypoint is not the verified root-controlled artifact"
    return 1
  fi
  if [ ! -f "${unit}" ] \
    || ! grep -q '^Environment=TENDRIL_DEPLOYMENT_POSTURE=remote-git$' "${unit}" \
    || ! grep -q '^ReadWritePaths=/home/tendril$' "${unit}" \
    || ! grep -q '^Environment=PORT=18881$' "${unit}" \
    || ! grep -q '^StartLimitIntervalSec=5min$' "${unit}" \
    || ! grep -q '^StartLimitBurst=5$' "${unit}" \
    || ! grep -q '^RestartSec=5s$' "${unit}" \
    || grep -q 'DOCKER_HOST' "${unit}" \
    || grep -q 'XDG_RUNTIME_DIR' "${unit}" \
    || grep -q '/run/user/' "${unit}"; then
    fail "${name}: unit" "unit=$(tr '\n' ' ' <"${unit}" 2>/dev/null || echo missing)"
    return 1
  fi
  if [ ! -f "${gitconfig}" ] \
    || ! grep -q 'hooksPath = /home/tendril/.config/opentendril/git-hooks' "${gitconfig}" \
    || ! grep -q 'templateDir = /home/tendril/.config/opentendril/git-template' "${gitconfig}" \
    || grep -Eq 'filter\.|credential\.helper|core\.sshCommand' "${gitconfig}"; then
    fail "${name}: gitconfig" "gitconfig=$(tr '\n' ' ' <"${gitconfig}" 2>/dev/null || echo missing)"
    return 1
  fi
  if [ -n "$(ls -A "${hooks}")" ] || [ -n "$(ls -A "${template}")" ]; then
    fail "${name}: hook directories are not empty"
    return 1
  fi
  if find "${hooks}" "${template}" -type f -perm -111 | grep -q .; then
    fail "${name}: hook directory contains an executable"
    return 1
  fi
  if [ -e "${HOSTFS}/home/alice/.local/bin/tendril-mcp" ] \
    || [ -e "${HOSTFS}/etc/apt/sources.list.d/docker.sources" ] \
    || [ -e "${ROOT}/state/pkg/docker-ce" ] \
    || [ -e "${ROOT}/state/linger-tendril" ] \
    || [ -e "${HOSTFS}${GREENHOUSE_WRAPPER}" ]; then
    fail "${name}: installed Docker, Greenhouse, linger, or tendril-mcp"
    return 1
  fi
  if grep -Eq '^CMD (usermod |loginctl |dockerd-rootless|python3 )' "${events_file}" \
    || grep -Eq 'docker-ce|uidmap|slirp4netns' "${events_file}"; then
    fail "${name}: ran a full-governed dependency" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  if grep -Eq '^CMD systemctl (enable |start )tendril' "${events_file}"; then
    fail "${name}: started the Stem" "events=$(tr '\n' ' ' <"${events_file}")"
    return 1
  fi
  pass "${name}"
  return 0
}

new_governed_case
run_remote_git_installer --version v0.3.0
assert_remote_git_success "Ubuntu 24.04 remote-git install has no Docker and no local Pollinator account"
if grep -q 'Platform:    Ubuntu 24.04 LTS (noble)' "${stdout_file}" \
  && grep -q 'not qualified until a fresh-host record exists' "${stdout_file}" \
  && grep -q 'did not create a local Pollinator-hosting account' "${stdout_file}"; then
  pass "Ubuntu 24.04 remote-git success names the posture and the qualification limit"
else
  fail "Ubuntu 24.04 remote-git success names the posture and the qualification limit" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
fi

new_governed_case
write_os_release ubuntu 26.04 resolute
run_remote_git_installer --version v0.3.0
assert_remote_git_success "Ubuntu 26.04 remote-git install is admitted"
if grep -q 'Platform:    Ubuntu 26.04 LTS (resolute)' "${stdout_file}" \
  && grep -q 'not qualified until a fresh-host record exists' "${stdout_file}"; then
  pass "Ubuntu 26.04 remote-git admission is not described as qualification"
else
  fail "Ubuntu 26.04 remote-git admission is not described as qualification" "stdout=$(tr '\n' ' ' <"${stdout_file}")"
fi

new_governed_case
write_os_release debian 12
run_remote_git_installer
if assert_governed_failure "remote-git rejects non-Ubuntu" && assert_no_host_mutation "remote-git rejects non-Ubuntu"; then
  if grep -q 'requires Ubuntu' "${stderr_file}" && ! grep -q 'rootless Docker' "${stderr_file}"; then
    pass "remote-git rejects non-Ubuntu before mutation"
  else
    fail "remote-git rejects non-Ubuntu before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
write_os_release ubuntu 22.04
run_remote_git_installer
if assert_governed_failure "remote-git rejects Ubuntu 22.04" && assert_no_host_mutation "remote-git rejects Ubuntu 22.04"; then
  if grep -q 'not admitted' "${stderr_file}" && ! grep -q 'rootless Docker' "${stderr_file}"; then
    pass "remote-git rejects Ubuntu 22.04 before mutation"
  else
    fail "remote-git rejects Ubuntu 22.04 before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
WSL_DISTRO=Ubuntu
run_remote_git_installer
if assert_governed_failure "remote-git rejects WSL" && assert_no_host_mutation "remote-git rejects WSL"; then
  if grep -q 'does not support WSL' "${stderr_file}" && ! grep -q 'Docker' "${stderr_file}"; then
    pass "remote-git rejects WSL before mutation"
  else
    fail "remote-git rejects WSL before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
UNAME_M=aarch64
run_remote_git_installer
if assert_governed_failure "remote-git rejects arm64" && assert_no_host_mutation "remote-git rejects arm64"; then
  if grep -q 'linux/amd64' "${stderr_file}" && ! grep -q 'Docker' "${stderr_file}"; then
    pass "remote-git rejects arm64 before mutation"
  else
    fail "remote-git rejects arm64 before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
run_remote_git_installer --pollinator-user alice
if assert_governed_failure "remote-git rejects --pollinator-user" && assert_no_host_mutation "remote-git rejects --pollinator-user"; then
  if grep -q 'not valid with the remote-git posture' "${stderr_file}"; then
    pass "remote-git rejects --pollinator-user before mutation"
  else
    fail "remote-git rejects --pollinator-user before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
preseed_tendril_user
write_remote_git_unit_file "${HOSTFS}/usr/local/lib/systemd/system/tendril.service"
mkdir -p "${HOSTFS}/home/tendril/.tendril"
printf 'remote-git\n' >"${HOSTFS}/home/tendril/.tendril/deployment-posture"
run_governed_installer --pollinator-user alice
if assert_governed_failure "full install refuses a remote-git host" && assert_no_host_mutation "full install refuses a remote-git host"; then
  if grep -q 'records the remote-git deployment posture' "${stderr_file}" && ! grep -q 'rootless Docker' "${stderr_file}"; then
    pass "full install refuses a remote-git host before mutation"
  else
    fail "full install refuses a remote-git host before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
fi

new_governed_case
preseed_tendril_user
write_tendril_unit_file "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" 2001
run_remote_git_installer
if assert_governed_failure "remote-git install refuses a full unit" && assert_no_host_mutation "remote-git install refuses a full unit"; then
  if grep -q 'records the full governed posture' "${stderr_file}" && ! events_match '^CMD tar '; then
    pass "remote-git install refuses a full unit before mutation"
  else
    fail "remote-git install refuses a full unit before mutation" "stderr=$(tr '\n' ' ' <"${stderr_file}") events=$(tr '\n' ' ' <"${events_file}")"
  fi
fi

new_governed_case
prepare_remote_upgrade_host
place_old_mcp alice
posture_before="$(stat -c '%Y %s' "${HOSTFS}/home/tendril/.tendril/deployment-posture")"
gitconfig_before="$(stat -c '%Y %s' "${HOSTFS}/home/tendril/.gitconfig")"
mcp_before="$(stat -c '%Y %s' "${HOSTFS}/home/alice/.local/bin/tendril-mcp")"
run_remote_git_upgrade_installer --version v0.3.0
if [ "${status}" -eq 0 ] \
  && grep -q 'remote-git upgrade completed' "${stdout_file}" \
  && grep -q '^Environment=PORT=8080$' "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" \
  && grep -q '^StartLimitIntervalSec=5min$' "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" \
  && grep -q '^StartLimitBurst=5$' "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" \
  && grep -q '^RestartSec=5s$' "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" \
  && grep -q 'tendril-payload' "${HOSTFS}/home/tendril/.local/bin/tendril" \
  && [ "$(stat -c '%Y %s' "${HOSTFS}/home/tendril/.tendril/deployment-posture")" = "${posture_before}" ] \
  && [ "$(stat -c '%Y %s' "${HOSTFS}/home/tendril/.gitconfig")" = "${gitconfig_before}" ] \
  && [ "$(cat "${HOSTFS}/home/tendril/.gitconfig")" = "SENTINEL-GITCONFIG" ] \
  && [ "$(stat -c '%Y %s' "${HOSTFS}/home/alice/.local/bin/tendril-mcp")" = "${mcp_before}" ] \
  && grep -q 'tendril-mcp old' "${HOSTFS}/home/alice/.local/bin/tendril-mcp" \
  && assert_durable_untouched "remote-git upgrade preserves durable state" \
  && assert_no_upgrade_bootstrap "remote-git upgrade does not bootstrap Docker"; then
  pass "remote-git upgrade preserves credentials, Git config, posture, and a planted MCP client"
else
  fail "remote-git upgrade preserves credentials, Git config, posture, and a planted MCP client" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_remote_upgrade_host
touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/health-optional-unavailable"
run_remote_git_upgrade_installer --version v0.5.8
if [ "${status}" -eq 0 ] \
  && grep -q 'remote-git upgrade completed' "${stdout_file}" \
  && grep -q '^CMD curl Stem-readiness http://localhost/health$' "${events_file}" \
  && grep -q '^CMD curl Stem-readiness http://localhost/ready$' "${events_file}" \
  && [ ! -e "${HOSTFS}/var/lib/opentendril-upgrade/active" ]; then
  pass "remote-git required-health evidence accepts only Docker and LLM unavailability while aggregate health remains 503"
else
  fail "remote-git required-health evidence accepts only Docker and LLM unavailability while aggregate health remains 503" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_remote_upgrade_host
touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/health-mandatory-unavailable"
run_remote_git_upgrade_installer --version v0.5.8
if [ "${status}" -ne 0 ] \
  && grep -q 'Stem application health check failed after restart' "${stderr_file}" \
  && grep -q 'mandatory health check failed' "${stderr_file}" \
  && [ "$("${HOSTFS}/home/tendril/.local/bin/tendril" --version)" = 'tendril 0.3.12' ] \
  && [ ! -e "${HOSTFS}/var/lib/opentendril-upgrade/active" ]; then
  pass "remote-git mandatory disk failure rejects the candidate and verifies a successful rollback"
else
  fail "remote-git mandatory disk failure rejects the candidate and verifies a successful rollback" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_upgrade_host
seed_greenhouse_rollback_state
touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/health-optional-unavailable"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.13
if [ "${status}" -ne 0 ] \
  && grep -q 'Stem application health check failed after restart' "${stderr_file}" \
  && [ "$("${HOSTFS}/home/tendril/.local/bin/tendril" --version)" = 'tendril 0.3.12' ] \
  && [ ! -e "${HOSTFS}/var/lib/opentendril-upgrade/active" ]; then
  pass "full governed health keeps Docker and LLM availability mandatory and verifies rollback"
else
	fail "full governed health keeps Docker and LLM availability mandatory and verifies rollback" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") events=$(tail -n 100 "${events_file}" | tr '\n' ' ')"
fi

new_governed_case
prepare_upgrade_host
seed_greenhouse_rollback_state
touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/health-mandatory-unavailable"
run_governed_upgrade_installer --pollinator-user alice --version v0.3.13
if [ "${status}" -ne 0 ] \
  && grep -q 'mandatory health check failed' "${stderr_file}" \
  && [ "$("${HOSTFS}/home/tendril/.local/bin/tendril" --version)" = 'tendril 0.3.12' ] \
  && [ ! -e "${HOSTFS}/var/lib/opentendril-upgrade/active" ]; then
  pass "full governed mandatory disk failure rejects the candidate and verifies rollback"
else
  fail "full governed mandatory disk failure rejects the candidate and verifies rollback" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

for health_fixture in health-malformed health-incomplete health-contradictory health-wrong-posture; do
  new_governed_case
  prepare_remote_upgrade_host
  touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/${health_fixture}"
  run_remote_git_upgrade_installer --version v0.5.8
  case "${health_fixture}" in
    health-malformed) expected_health_error='health response is not valid JSON' ;;
    health-incomplete) expected_health_error='health response is missing structured check results' ;;
    health-contradictory) expected_health_error='health aggregate contradicts its check results' ;;
    health-wrong-posture) expected_health_error='health response deployment posture does not match the protected posture' ;;
  esac
  if [ "${status}" -ne 0 ] \
    && grep -q "${expected_health_error}" "${stderr_file}" \
    && [ "$("${HOSTFS}/home/tendril/.local/bin/tendril" --version)" = 'tendril 0.3.12' ] \
    && [ ! -e "${HOSTFS}/var/lib/opentendril-upgrade/active" ]; then
    pass "${health_fixture} candidate evidence fails closed and a verified rollback succeeds"
  else
    fail "${health_fixture} candidate evidence fails closed and a verified rollback succeeds" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
done

for old_version in 0.5.6 0.5.7; do
  new_governed_case
  FIXTURE_OLD_VERSION=${old_version}
  prepare_remote_upgrade_host
  touch "${ROOT}/state/active/tendril.service" \
    "${ROOT}/state/health-candidate-fail" \
    "${ROOT}/state/health-legacy-optional-unavailable"
  run_remote_git_upgrade_installer --version v0.5.8
  if [ "${status}" -ne 0 ] \
    && grep -q 'Stem application health check failed after restart' "${stderr_file}" \
    && grep -q "tendril ${old_version}" <("${HOSTFS}/home/tendril/.local/bin/tendril" --version) \
    && [ ! -e "${HOSTFS}/var/lib/opentendril-upgrade/active" ] \
    && [ "$(grep -c '^CMD curl Stem-readiness http://localhost/ready$' "${events_file}")" -ge 1 ]; then
    pass "rollback to v${old_version} evaluates its existing structured health report and ingress"
  else
    fail "rollback to v${old_version} evaluates its existing structured health report and ingress" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
  fi
done

new_governed_case
prepare_upgrade_host
touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/remote-https-unavailable"
run_governed_upgrade_installer --pollinator-user alice --version v0.5.8
if [ "${status}" -eq 0 ] && grep -q 'governed upgrade completed' "${stdout_file}"; then
  pass "full governed posture keeps remote HTTPS optional while local ingress remains required"
else
  fail "full governed posture keeps remote HTTPS optional while local ingress remains required" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_remote_upgrade_host
touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/remote-https-unavailable"
run_remote_git_upgrade_installer --version v0.5.8
if [ "${status}" -ne 0 ] \
  && grep -q 'Stem required ingress readiness check failed after restart' "${stderr_file}" \
  && [ -e "${HOSTFS}/var/lib/opentendril-upgrade/active" ]; then
  pass "remote-git required HTTPS ingress failure rejects and retains uncertain rollback evidence"
else
  fail "remote-git required HTTPS ingress failure rejects and retains uncertain rollback evidence" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_remote_upgrade_host
touch "${ROOT}/state/active/tendril.service" "${ROOT}/state/active-work"
old_stem="$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")"
run_remote_git_upgrade_installer --version v0.3.0
if [ "${status}" -ne 0 ] \
  && grep -q 'active work prevents upgrade' "${stderr_file}" \
  && events_match '^CMD work-admission close$' \
  && events_match '^CMD work-admission open$' \
  && ! events_match '^CMD systemctl stop tendril.service' \
  && [ "$(cat "${HOSTFS}/home/tendril/.local/bin/tendril")" = "${old_stem}" ] \
  && [ ! -f "${ROOT}/state/work-admission-closed" ] \
  && [ -f "${ROOT}/state/active/tendril.service" ]; then
  pass "remote-git active work refuses upgrade and restores admission before shutdown"
else
  fail "remote-git active work refuses upgrade and restores admission before shutdown" "status=${status} events=$(tr '\n' ' ' <"${events_file}") stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_remote_upgrade_host
hold_upgrade_transaction_lock
run_remote_git_upgrade_installer --version v0.3.0
release_upgrade_transaction_lock
if [ "${status}" -ne 0 ] \
  && grep -q 'another Stem upgrade transaction is already active' "${stderr_file}" \
  && ! events_match '^CMD work-admission ' \
  && ! events_match '^CMD systemctl stop tendril.service'; then
  pass "remote-git installer upgrade shares the Stem transaction lock"
else
  fail "remote-git installer upgrade shares the Stem transaction lock" "status=${status} events=$(tr '\n' ' ' <"${events_file}") stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_remote_upgrade_host
run_governed_upgrade_installer --pollinator-user alice
if [ "${status}" -ne 0 ] \
  && grep -q 'records the remote-git deployment posture' "${stderr_file}" \
  && ! events_match '^CMD tar ' \
  && ! grep -Eq '^CMD (apt-get |dockerd-rootless)' "${events_file}"; then
  pass "full upgrade refuses a remote-git host before mutation"
else
  fail "full upgrade refuses a remote-git host before mutation" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") events=$(tr '\n' ' ' <"${events_file}")"
fi

new_governed_case
prepare_upgrade_host
run_remote_git_upgrade_installer
if [ "${status}" -ne 0 ] \
  && grep -q 'cannot upgrade remote-git' "${stderr_file}" \
  && ! events_match '^CMD tar '; then
  pass "remote-git upgrade refuses a full governed host before mutation"
else
  fail "remote-git upgrade refuses a full governed host before mutation" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
prepare_remote_upgrade_host
printf 'remote-git \n' >"${HOSTFS}/home/tendril/.tendril/deployment-posture"
run_remote_git_upgrade_installer
if [ "${status}" -ne 0 ] \
  && grep -q 'deployment posture is ambiguous' "${stderr_file}" \
  && ! events_match '^CMD tar '; then
  pass "remote-git upgrade fails closed on an ambiguous posture file"
else
  fail "remote-git upgrade fails closed on an ambiguous posture file" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}")"
fi

new_governed_case
FIXTURE_HISTORICAL_TENDRIL=1
run_remote_git_installer --version v0.3.0
if [ "${status}" -ne 0 ] \
  && grep -q 'tendril binary does not enforce remote-git execution denial' "${stderr_file}" \
  && ! grep -q 'Attempting rollback' "${stderr_file}" \
  && ! events_match '^CMD adduser ' \
  && ! events_match '^CMD systemctl stop ' \
  && [ ! -e "${HOSTFS}/home/tendril/.local/bin/tendril" ] \
  && [ ! -e "${HOSTFS}/usr/local/lib/systemd/system/tendril.service" ] \
  && [ ! -e "${HOSTFS}/home/tendril/.tendril/deployment-posture" ] \
  && events_match "CMD curl https://raw.githubusercontent.com/opentendril/opentendril/${FIXTURE_REVISION}/VERSION" \
  && events_match 'CMD git ls-remote https://github.com/opentendril/opentendril.git refs/tags/v0.3.0'; then
  pass "remote-git install refuses a historical binary after provenance checks"
else
  fail "remote-git install refuses a historical binary after provenance checks" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") events=$(tr '\n' ' ' <"${events_file}")"
fi

new_governed_case
prepare_remote_upgrade_host
FIXTURE_HISTORICAL_TENDRIL=1
run_remote_git_upgrade_installer --version v0.3.0
if [ "${status}" -ne 0 ] \
  && grep -q 'tendril binary does not enforce remote-git execution denial' "${stderr_file}" \
  && ! grep -q 'Attempting rollback' "${stderr_file}" \
  && ! events_match '^CMD systemctl stop ' \
  && grep -q 'tendril old' "${HOSTFS}/home/tendril/.local/bin/tendril" \
  && events_match "CMD curl https://raw.githubusercontent.com/opentendril/opentendril/${FIXTURE_REVISION}/VERSION" \
  && events_match 'CMD git ls-remote https://github.com/opentendril/opentendril.git refs/tags/v0.3.0'; then
  pass "remote-git upgrade refuses a historical binary before stopping the Stem"
else
  fail "remote-git upgrade refuses a historical binary before stopping the Stem" "status=${status} stderr=$(tr '\n' ' ' <"${stderr_file}") events=$(tr '\n' ' ' <"${events_file}")"
fi

if [ -n "${host_tendril}" ]; then
  after_hash="$(sha256sum "${host_tendril}")"
  if [ "${after_hash}" = "${host_tendril_hash}" ]; then
    pass "host tendril binary was not mutated"
  else
    fail "host tendril binary was not mutated"
  fi
else
  if [ -e "${real_home}/.local/bin/tendril" ]; then
    fail "tests created a host tendril binary"
  else
    pass "tests did not create a host tendril binary"
  fi
fi

host_unit_after="absent"
host_sudoers_after="absent"
if [ -e "${host_unit_path}" ]; then
  host_unit_after="$(stat -c '%s %Y' "${host_unit_path}" 2>/dev/null || echo present)"
fi
if [ -e "${host_sudoers_path}" ]; then
  host_sudoers_after="$(stat -c '%s %Y' "${host_sudoers_path}" 2>/dev/null || echo present)"
fi
if [ "${host_unit_after}" = "${host_unit_before}" ]; then
  pass "host systemd unit was not mutated"
else
  fail "host systemd unit was not mutated" "before=${host_unit_before} after=${host_unit_after}"
fi
if [ "${host_sudoers_after}" = "${host_sudoers_before}" ]; then
  pass "host sudoers snippet was not mutated"
else
  fail "host sudoers snippet was not mutated" "before=${host_sudoers_before} after=${host_sudoers_after}"
fi
host_tendril_home_after="$(ls -la /home/tendril 2>/dev/null || echo '__missing__')"
if [ "${host_tendril_home_after}" = "${host_tendril_home_before}" ]; then
  pass "host /home/tendril was not mutated"
else
  fail "host /home/tendril was not mutated"
fi

if [ "${failures}" -gt 0 ]; then
  echo
  echo "${failures} installer test(s) failed; ${passes} passed."
  exit 1
fi

echo
echo "All ${passes} installer tests passed."
