#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright (c) 2026 Drew Wolrige
#
# Full license text (Apache License, Version 2.0):
#
#
#                                  Apache License
#                            Version 2.0, January 2004
#                         http://www.apache.org/licenses/
#
#    TERMS AND CONDITIONS FOR USE, REPRODUCTION, AND DISTRIBUTION
#
#    1. Definitions.
#
#       "License" shall mean the terms and conditions for use, reproduction,
#       and distribution as defined by Sections 1 through 9 of this document.
#
#       "Licensor" shall mean the copyright owner or entity authorized by
#       the copyright owner that is granting the License.
#
#       "Legal Entity" shall mean the union of the acting entity and all
#       other entities that control, are controlled by, or are under common
#       control with that entity. For the purposes of this definition,
#       "control" means (i) the power, direct or indirect, to cause the
#       direction or management of such entity, whether by contract or
#       otherwise, or (ii) ownership of fifty percent (50%) or more of the
#       outstanding shares, or (iii) beneficial ownership of such entity.
#
#       "You" (or "Your") shall mean an individual or Legal Entity
#       exercising permissions granted by this License.
#
#       "Source" form shall mean the preferred form for making modifications,
#       including but not limited to software source code, documentation
#       source, and configuration files.
#
#       "Object" form shall mean any form resulting from mechanical
#       transformation or translation of a Source form, including but
#       not limited to compiled object code, generated documentation,
#       and conversions to other media types.
#
#       "Work" shall mean the work of authorship, whether in Source or
#       Object form, made available under the License, as indicated by a
#       copyright notice that is included in or attached to the work
#       (an example is provided in the Appendix below).
#
#       "Derivative Works" shall mean any work, whether in Source or Object
#       form, that is based on (or derived from) the Work and for which the
#       editorial revisions, annotations, elaborations, or other modifications
#       represent, as a whole, an original work of authorship. For the purposes
#       of this License, Derivative Works shall not include works that remain
#       separable from, or merely link (or bind by name) to the interfaces of,
#       the Work and Derivative Works thereof.
#
#       "Contribution" shall mean any work of authorship, including
#       the original version of the Work and any modifications or additions
#       to that Work or Derivative Works thereof, that is intentionally
#       submitted to Licensor for inclusion in the Work by the copyright owner
#       or by an individual or Legal Entity authorized to submit on behalf of
#       the copyright owner. For the purposes of this definition, "submitted"
#       means any form of electronic, verbal, or written communication sent
#       to the Licensor or its representatives, including but not limited to
#       communication on electronic mailing lists, source code control systems,
#       and issue tracking systems that are managed by, or on behalf of, the
#       Licensor for the purpose of discussing and improving the Work, but
#       excluding communication that is conspicuously marked or otherwise
#       designated in writing by the copyright owner as "Not a Contribution."
#
#       "Contributor" shall mean Licensor and any individual or Legal Entity
#       on behalf of whom a Contribution has been received by Licensor and
#       subsequently incorporated within the Work.
#
#    2. Grant of Copyright License. Subject to the terms and conditions of
#       this License, each Contributor hereby grants to You a perpetual,
#       worldwide, non-exclusive, no-charge, royalty-free, irrevocable
#       copyright license to reproduce, prepare Derivative Works of,
#       publicly display, publicly perform, sublicense, and distribute the
#       Work and such Derivative Works in Source or Object form.
#
#    3. Grant of Patent License. Subject to the terms and conditions of
#       this License, each Contributor hereby grants to You a perpetual,
#       worldwide, non-exclusive, no-charge, royalty-free, irrevocable
#       (except as stated in this section) patent license to make, have made,
#       use, offer to sell, sell, import, and otherwise transfer the Work,
#       where such license applies only to those patent claims licensable
#       by such Contributor that are necessarily infringed by their
#       Contribution(s) alone or by combination of their Contribution(s)
#       with the Work to which such Contribution(s) was submitted. If You
#       institute patent litigation against any entity (including a
#       cross-claim or counterclaim in a lawsuit) alleging that the Work
#       or a Contribution incorporated within the Work constitutes direct
#       or contributory patent infringement, then any patent licenses
#       granted to You under this License for that Work shall terminate
#       as of the date such litigation is filed.
#
#    4. Redistribution. You may reproduce and distribute copies of the
#       Work or Derivative Works thereof in any medium, with or without
#       modifications, and in Source or Object form, provided that You
#       meet the following conditions:
#
#       (a) You must give any other recipients of the Work or
#           Derivative Works a copy of this License; and
#
#       (b) You must cause any modified files to carry prominent notices
#           stating that You changed the files; and
#
#       (c) You must retain, in the Source form of any Derivative Works
#           that You distribute, all copyright, patent, trademark, and
#           attribution notices from the Source form of the Work,
#           excluding those notices that do not pertain to any part of
#           the Derivative Works; and
#
#       (d) If the Work includes a "NOTICE" text file as part of its
#           distribution, then any Derivative Works that You distribute must
#           include a readable copy of the attribution notices contained
#           within such NOTICE file, excluding those notices that do not
#           pertain to any part of the Derivative Works, in at least one
#           of the following places: within a NOTICE text file distributed
#           as part of the Derivative Works; within the Source form or
#           documentation, if provided along with the Derivative Works; or,
#           within a display generated by the Derivative Works, if and
#           wherever such third-party notices normally appear. The contents
#           of the NOTICE file are for informational purposes only and
#           do not modify the License. You may add Your own attribution
#           notices within Derivative Works that You distribute, alongside
#           or as an addendum to the NOTICE text from the Work, provided
#           that such additional attribution notices cannot be construed
#           as modifying the License.
#
#       You may add Your own copyright statement to Your modifications and
#       may provide additional or different license terms and conditions
#       for use, reproduction, or distribution of Your modifications, or
#       for any such Derivative Works as a whole, provided Your use,
#       reproduction, and distribution of the Work otherwise complies with
#       the conditions stated in this License.
#
#    5. Submission of Contributions. Unless You explicitly state otherwise,
#       any Contribution intentionally submitted for inclusion in the Work
#       by You to the Licensor shall be under the terms and conditions of
#       this License, without any additional terms or conditions.
#       Notwithstanding the above, nothing herein shall supersede or modify
#       the terms of any separate license agreement you may have executed
#       with Licensor regarding such Contributions.
#
#    6. Trademarks. This License does not grant permission to use the trade
#       names, trademarks, service marks, or product names of the Licensor,
#       except as required for reasonable and customary use in describing the
#       origin of the Work and reproducing the content of the NOTICE file.
#
#    7. Disclaimer of Warranty. Unless required by applicable law or
#       agreed to in writing, Licensor provides the Work (and each
#       Contributor provides its Contributions) on an "AS IS" BASIS,
#       WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
#       implied, including, without limitation, any warranties or conditions
#       of TITLE, NON-INFRINGEMENT, MERCHANTABILITY, or FITNESS FOR A
#       PARTICULAR PURPOSE. You are solely responsible for determining the
#       appropriateness of using or redistributing the Work and assume any
#       risks associated with Your exercise of permissions under this License.
#
#    8. Limitation of Liability. In no event and under no legal theory,
#       whether in tort (including negligence), contract, or otherwise,
#       unless required by applicable law (such as deliberate and grossly
#       negligent acts) or agreed to in writing, shall any Contributor be
#       liable to You for damages, including any direct, indirect, special,
#       incidental, or consequential damages of any character arising as a
#       result of this License or out of the use or inability to use the
#       Work (including but not limited to damages for loss of goodwill,
#       work stoppage, computer failure or malfunction, or any and all
#       other commercial damages or losses), even if such Contributor
#       has been advised of the possibility of such damages.
#
#    9. Accepting Warranty or Additional Liability. While redistributing
#       the Work or Derivative Works thereof, You may choose to offer,
#       and charge a fee for, acceptance of support, warranty, indemnity,
#       or other liability obligations and/or rights consistent with this
#       License. However, in accepting such obligations, You may act only
#       on Your own behalf and on Your sole responsibility, not on behalf
#       of any other Contributor, and only if You agree to indemnify,
#       defend, and hold each Contributor harmless for any liability
#       incurred by, or claims asserted against, such Contributor by reason
#       of your accepting any such warranty or additional liability.
#
#    END OF TERMS AND CONDITIONS
#
#    APPENDIX: How to apply the Apache License to your work.
#
#       To apply the Apache License to your work, attach the following
#       boilerplate notice, with the fields enclosed by brackets "[]"
#       replaced with your own identifying information. (Don't include
#       the brackets!)  The text should be enclosed in the appropriate
#       comment syntax for the file format. We also recommend that a
#       file or class name and description of purpose be included on the
#       same "printed page" as the copyright notice for easier
#       identification within third-party archives.
#
#    Copyright [yyyy] [name of copyright owner]
#
#    Licensed under the Apache License, Version 2.0 (the "License");
#    you may not use this file except in compliance with the License.
#    You may obtain a copy of the License at
#
#        http://www.apache.org/licenses/LICENSE-2.0
#
#    Unless required by applicable law or agreed to in writing, software
#    distributed under the License is distributed on an "AS IS" BASIS,
#    WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
#    See the License for the specific language governing permissions and
#    limitations under the License.
#

# OpenTendril installer.
#
# Default: LOCAL / SINGLE-PRINCIPAL bootstrap. Downloads an official GitHub
# Release archive, verifies SHA-256, and places only `tendril` at
# ~/.local/bin/tendril. Does not establish the governed P1-P5 boundary. Does
# not run tendril.
#
# Governed: Ubuntu 24.04 LTS (apt suite noble) and Ubuntu 26.04 LTS
# (apt suite resolute), linux/amd64, with systemd and rootless Docker.
# The suite comes from that fixed map. A codename does not select it.
# Ubuntu 26.04 LTS is not qualified until a fresh-host record exists.
# Requires root. Places protected tendril under the tendril principal and
# tendril-mcp under the Pollinator-hosting account. Does not start an
# unconfigured Stem.
#
# Governed upgrade: an existing governed Ubuntu linux/amd64 host may be
# upgraded after a read-only proof of the current governed posture. That
# proof is not a fresh-install qualification of other Ubuntu releases.
#
# Remote-git: the same protected tendril principal and governed Git
# capabilities, without Docker, without a Sprout runtime, and without a
# local Pollinator-hosting account. It does not replace a full governed
# installation, and a full installation does not become remote-git.
#
# This script must work when supplied on stdin for LOCAL installation:
#   curl -fsSL <release>/install.sh | sh
# Do not consult $0 as a filesystem path.
# Governed installation is invoked from an already-obtained installer:
#   sudo sh install.sh --governed --pollinator-user <user>
# Governed upgrade of an existing host:
#   sudo sh install.sh --governed-upgrade --pollinator-user <user> --version <tag>
# Remote-git installation and upgrade do not take a local Pollinator account:
#   sudo sh install.sh --governed-remote-git --version <tag>
#   sudo sh install.sh --governed-remote-git-upgrade --version <tag>
#
# Revision history:
#   2026-12-25 - Protect the interrupted-upgrade rollback directory with mode
#                0700 before capturing administrator state.
#   2026-12-21 - Record full posture before upgrade restart so Stem startup
#                resolves the intended posture and rollback stays consistent.

set -eu

RELEASE_ROOT="https://github.com/opentendril/opentendril/releases"
DOCKER_GPG_URL="https://download.docker.com/linux/ubuntu/gpg"
ARCHIVE_PREFIX="opentendril"
DEST_SUBDIR=".local/bin"
DEST_NAME="tendril"
STEM_USER="tendril"
STEM_HOME="/home/tendril"
STEM_BIN="${STEM_HOME}/.local/bin/tendril"
POSTURE_FILE="${STEM_HOME}/.tendril/deployment-posture"
POSTURE_REMOTE="remote-git"
POSTURE_FULL="full"
POSTURE_ENV="TENDRIL_DEPLOYMENT_POSTURE"
GIT_CONFIG_DIR="${STEM_HOME}/.config/opentendril"
GIT_HOOKS_DIR="${GIT_CONFIG_DIR}/git-hooks"
GIT_TEMPLATE_DIR="${GIT_CONFIG_DIR}/git-template"
UNIT_PATH="/usr/local/lib/systemd/system/tendril.service"
LEGACY_UNIT_PATH="/etc/systemd/system/tendril.service"
GREENHOUSE_ARCHIVE="opentendril-greenhouse-linux-amd64.tar.gz"
GREENHOUSE_WRAPPER="/usr/local/sbin/opentendril-greenhouse"
ADMIN_UPGRADE_PATH="/usr/local/sbin/tendril"
POLLINATOR_ACCOUNT_PATH="/etc/opentendril/pollinator-account"
UPGRADE_STATE_DIR="/var/lib/opentendril-upgrade"
UPGRADE_ACTIVE_MARKER="${UPGRADE_STATE_DIR}/active"
UPGRADE_LOCK_PATH="/run/opentendril-upgrade.lock"
GREENHOUSE_CONTAINER="opentendril-greenhouse"
GREENHOUSE_SOCKET="/var/lib/opentendril-transport/stem.sock"
STEM_API_KEY_FILE="${STEM_HOME}/.tendril/api-key"
RELEASE_GIT_URL="https://github.com/opentendril/opentendril.git"
SOURCE_RAW_ROOT="https://raw.githubusercontent.com/opentendril/opentendril"

version="${OPENTENDRIL_VERSION:-}"
want_help=0
governed=0
governed_upgrade=0
governed_remote_git=0
governed_remote_git_upgrade=0
recovery_transaction_path=""
recovery_contract=0
pollinator_user=""
workdir=""
stem_work_admission_token=""
staged_tendril_version=""
staged_mcp_version=""
docker_units_guarded=0
governed_finished=0
governed_docker_suite=
os_id=
os_version_id=
os_version_codename=
os_ubuntu_codename=
APT_LOCK_RETRY_DELAY_SECONDS=2
APT_LOCK_MAX_RETRIES=30
APT_LOCK_MAX_WAIT_SECONDS=$((APT_LOCK_RETRY_DELAY_SECONDS * APT_LOCK_MAX_RETRIES))

die() {
  printf 'install.sh: %s\n' "$*" >&2
  exit 1
}

request_stem_work_admission() {
  _action=$1
  case "$_action" in close|open) ;; *) return 2 ;; esac
  [ -n "${workdir:-}" ] || return 1
  if [ -z "${stem_work_admission_token:-}" ]; then
    stem_work_admission_token=$(python3 -c 'import secrets; print(secrets.token_hex(32))') || return 1
  fi
  printf '%s\n' "$stem_work_admission_token" | grep -Eq '^[0-9a-f]{64}$' || return 1
  [ ! -L "$STEM_API_KEY_FILE" ] && fs_is_file "$STEM_API_KEY_FILE" &&
    [ "$(fs_owner "$STEM_API_KEY_FILE")" = "$STEM_USER" ] &&
    [ "$(fs_group "$STEM_API_KEY_FILE")" = "$STEM_USER" ] &&
    [ "$(fs_mode "$STEM_API_KEY_FILE")" = 600 ] || {
      printf 'Stem Botanist key is missing or not private and Stem-owned\n' >&2
      return 1
    }
  _api_key=$(cat "$STEM_API_KEY_FILE") || return 1
  printf '%s\n' "$_api_key" | grep -Eq '^[0-9a-fA-F]{64}$' || {
    printf 'Stem Botanist key is not a stored 256-bit key; cannot quiesce work admission\n' >&2
    return 1
  }
  _header_file="${workdir}/work-admission.headers"
  _response_file="${workdir}/work-admission.response"
  printf 'Authorization: Bearer %s\n' "$_api_key" >"$_header_file" || return 1
  chmod 0600 "$_header_file" || return 1
  _status=$(curl --proto '=http' --unix-socket "$GREENHOUSE_SOCKET" \
    --connect-timeout 2 --max-time 5 --silent --show-error \
    --request POST --header "@${_header_file}" \
    --header 'Content-Type: application/json' \
    --data "{\"action\":\"${_action}\",\"ownerToken\":\"${stem_work_admission_token}\"}" \
    --output "$_response_file" --write-out '%{http_code}' \
    http://localhost/v1/lifecycle/work-admission) || return 1
  python3 - "$_action" "$_status" "$_response_file" <<'PY'
import json
import sys

action, status, path = sys.argv[1:]
try:
    with open(path, "rb") as response_file:
        response = json.load(response_file)
except Exception as error:
    print("invalid Stem work-admission response: " + str(error), file=sys.stderr)
    raise SystemExit(1)

expected = "closed" if action == "close" else "open"
if status != "200":
    if action == "open" and status == "409" and response.get("state") == "open":
        raise SystemExit(0)
    print(response.get("error", "Stem returned HTTP " + status), file=sys.stderr)
    raise SystemExit(1)
if response.get("state") != expected:
    print("Stem returned unexpected work-admission state", file=sys.stderr)
    raise SystemExit(1)
if action == "close" and response.get("activeWork") != 0:
    print("Stem reported active work", file=sys.stderr)
    raise SystemExit(1)
PY
}

upgrade_lock_helper=""
upgrade_lock_ready=""
upgrade_lock_control=""
upgrade_lock_helper_source=""

release_upgrade_transaction_lock() {
  if [ -n "${upgrade_lock_helper:-}" ]; then
    exec 9>&-
    wait "$upgrade_lock_helper" 2>/dev/null || true
    upgrade_lock_helper=""
  fi
  if [ -n "${upgrade_lock_ready:-}" ]; then
    rm -f "$upgrade_lock_ready"
    upgrade_lock_ready=""
  fi
  if [ -n "${upgrade_lock_control:-}" ]; then
    rm -f "$upgrade_lock_control"
    upgrade_lock_control=""
  fi
  if [ -n "${upgrade_lock_helper_source:-}" ]; then
    rm -f "$upgrade_lock_helper_source"
    upgrade_lock_helper_source=""
  fi
}

acquire_upgrade_transaction_lock() {
  require_cmd python3
  require_cmd mktemp
  require_cmd mkfifo
  upgrade_lock_ready=$(mktemp /var/tmp/opentendril-upgrade-ready.XXXXXX) || die "cannot create the upgrade transaction readiness record"
  trap 'release_upgrade_transaction_lock' EXIT
  trap 'release_upgrade_transaction_lock; exit 1' HUP INT TERM
  chmod 0600 "$upgrade_lock_ready" || die "cannot protect the upgrade transaction readiness record"
  upgrade_lock_helper_source=$(mktemp /var/tmp/opentendril-upgrade-helper.XXXXXX) || die "cannot create the upgrade transaction helper"
  upgrade_lock_control="${upgrade_lock_helper_source}.fifo"
  cat >"$upgrade_lock_helper_source" <<'PY'
import fcntl
import os
import stat
import sys

lock_path, ready_path = sys.argv[1:]

def report(status):
    descriptor = os.open(ready_path, os.O_WRONLY | os.O_TRUNC | os.O_NOFOLLOW)
    try:
        info = os.fstat(descriptor)
        if not stat.S_ISREG(info.st_mode) or info.st_uid != os.geteuid() or stat.S_IMODE(info.st_mode) != 0o600:
            raise RuntimeError("upgrade transaction readiness record is not private")
        os.write(descriptor, status.encode("ascii"))
        os.fsync(descriptor)
    finally:
        os.close(descriptor)

try:
    temporary = os.stat(os.path.dirname(ready_path), follow_symlinks=False)
    temporary_mode = stat.S_IMODE(temporary.st_mode)
    if not stat.S_ISDIR(temporary.st_mode) or temporary.st_uid != os.geteuid():
        raise RuntimeError("temporary directory is not controlled by the effective administrator")
    if temporary_mode & 0o022 and not (temporary.st_uid == 0 and temporary_mode & stat.S_ISVTX):
        raise RuntimeError("temporary directory is writable without sticky-directory protection")
    runtime = os.stat(os.path.dirname(lock_path), follow_symlinks=False)
    if not stat.S_ISDIR(runtime.st_mode) or runtime.st_uid != os.geteuid() or runtime.st_mode & 0o022:
        raise RuntimeError("runtime directory is not controlled by the effective administrator")
    descriptor = os.open(lock_path, os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
    lock_info = os.fstat(descriptor)
    if not stat.S_ISREG(lock_info.st_mode) or lock_info.st_uid != os.geteuid() or lock_info.st_mode & 0o077:
        raise RuntimeError("upgrade transaction lock is not a private administrator-owned file")
    fcntl.lockf(descriptor, fcntl.LOCK_EX | fcntl.LOCK_NB)
    os.ftruncate(descriptor, 0)
    os.write(descriptor, (str(os.getpid()) + "\n").encode())
    os.fsync(descriptor)
    report(str(os.getpid()))
    while os.read(0, 1):
        pass
except BlockingIOError:
    report("busy")
    print("install.sh: another Stem upgrade transaction is already active", file=sys.stderr)
    sys.exit(1)
except Exception as error:
    report("error")
    print("install.sh: cannot establish the shared upgrade transaction guard: " + str(error), file=sys.stderr)
    sys.exit(1)
PY
  chmod 0600 "$upgrade_lock_helper_source" || die "cannot protect the upgrade transaction helper"
  mkfifo "$upgrade_lock_control" || die "cannot create the upgrade transaction control pipe"
  chmod 0600 "$upgrade_lock_control" || die "cannot protect the upgrade transaction control pipe"
  python3 "$upgrade_lock_helper_source" "$UPGRADE_LOCK_PATH" "$upgrade_lock_ready" <"$upgrade_lock_control" &
  upgrade_lock_helper=$!
  exec 9>"$upgrade_lock_control"
  _lock_wait=0
  while [ ! -s "$upgrade_lock_ready" ]; do
    [ "$_lock_wait" -lt 50 ] || die "timed out establishing the upgrade transaction guard"
    sleep 0.1
    _lock_wait=$((_lock_wait + 1))
  done
  _lock_state=$(cat "$upgrade_lock_ready") || die "cannot read the upgrade transaction guard identity"
  case "$_lock_state" in
    "$upgrade_lock_helper") ;;
    busy) die "another Stem upgrade transaction is already active" ;;
    *) die "upgrade transaction guard identity is invalid" ;;
  esac
}

restore_stem_work_admission() {
  [ "${stem_work_admission_attempted:-0}" -eq 1 ] || return 0
  if systemctl is-active --quiet tendril.service; then
    if ! request_stem_work_admission open; then
      printf 'install.sh: could not restore Stem work admission; inspect tendril.service before retrying\n' >&2
    fi
  fi
  stem_work_admission_attempted=0
  stem_work_admission_token=""
}

cleanup() {
  if [ -n "${workdir:-}" ] && [ -d "$workdir" ]; then
    rm -rf "$workdir"
  fi
}

governed_cleanup() {
  if [ "${docker_units_guarded:-0}" -eq 1 ] && [ "${governed_finished:-0}" -ne 1 ]; then
    systemctl disable --now docker.service docker.socket </dev/null 2>/dev/null || true
  fi
  cleanup
}

usage() {
  cat <<'EOF'
OpenTendril installer

Usage:
  sh install.sh [--version <tag>]
  OPENTENDRIL_VERSION=<tag> sh install.sh
  curl -fsSL <url>/install.sh | sh
  curl -fsSL <url>/install.sh | sh -s -- --version <tag>

  sudo sh install.sh --governed --pollinator-user <user> [--version <tag>]
  sudo sh install.sh --governed-upgrade --pollinator-user <user> [--version <tag>]
  sudo sh install.sh --governed-remote-git [--version <tag>]
  sudo sh install.sh --governed-remote-git-upgrade [--version <tag>]

Options:
  --version <tag>              Pin to one GitHub Release (v0.3.0 or 0.3.0).
                               Also accepted as OPENTENDRIL_VERSION.
  --governed                   Establish the governed host on Ubuntu 24.04 LTS
                               or Ubuntu 26.04 LTS. Requires root. Does not
                               install locally. 26.04 admission is not
                               qualification.
  --governed-upgrade           Upgrade an existing governed Ubuntu host.
                               Requires root. Does not bootstrap Docker,
                               create the Stem principal, rewrite P2 policy,
                               run tendril init, or reinitialize durable state.
                               Other Ubuntu releases are not thereby qualified
                               for fresh governed installation.
  --governed-remote-git        Install the remote-git posture on Ubuntu 24.04
                               LTS or Ubuntu 26.04 LTS. Requires root. Does
                               not install Docker, create a local
                               Pollinator-hosting account, or start the Stem.
                               26.04 admission is not qualification.
  --governed-remote-git-upgrade
                               Upgrade an existing remote-git host. Requires
                               root. Does not bootstrap Docker, create a local
                               Pollinator account, or reinitialize durable
                               state. Fails closed when the recorded posture
                               is not remote-git.
  --pollinator-user <account>  Ordinary Pollinator-hosting account. Required
                               for --governed unless sudo already set SUDO_USER
                               to a non-root ordinary account. Required for
                               --governed-upgrade; the named account is the
                               only Pollinator whose tendril-mcp is considered.
                               Not accepted by the remote-git posture.
  -h, --help                   Show this help.

Local platforms (default; no --governed):
  linux/amd64, linux/arm64 (including WSL2)
  darwin/amd64, darwin/arm64
  Installs only tendril to ~/.local/bin/tendril. Does not install tendril-mcp
  or establish the governed P1-P5 boundary.

Governed platform (--governed):
  Ubuntu 24.04 LTS (apt suite noble) and Ubuntu 26.04 LTS (apt suite resolute),
  linux/amd64, systemd, and rootless Docker. A present VERSION_CODENAME or
  UBUNTU_CODENAME must match that suite, and at least one must be present.
  The codename does not select the suite. Ubuntu 26.04 LTS is not qualified
  until a fresh-host record exists. WSL, macOS, other Linux distributions,
  other Ubuntu releases, and arm64 are not admitted. Installs protected
  tendril for the tendril principal and tendril-mcp for the Pollinator
  account. Does not start the Stem.

Governed upgrade (--governed-upgrade):
  Existing governed Ubuntu linux/amd64 host with systemd and rootless Docker.
  Fresh governed installation admits Ubuntu 24.04 LTS and Ubuntu 26.04 LTS.
  Upgrade may proceed on another Ubuntu release only after a read-only proof
  of the existing governed posture. Upgrade does not qualify a release, and
  it fails closed when that posture cannot be established.

Remote-git (--governed-remote-git):
  Ubuntu 24.04 LTS and Ubuntu 26.04 LTS, linux/amd64, systemd. No Docker and
  no local Pollinator-hosting account. The protected tendril principal still
  owns the binary, control plane, and Git configuration. Ubuntu 26.04 LTS is
  not qualified until a fresh-host record exists. The installer refuses a
  release whose tendril binary does not enforce remote-git execution denial.

Remote-git upgrade (--governed-remote-git-upgrade):
  An existing remote-git Ubuntu linux/amd64 host. The posture file and the
  installed unit must both say remote-git. Upgrade preserves credentials,
  grants, managed Substrates, workspaces, and the Git configuration.
EOF
}

is_hex64() {
  [ "${#1}" -eq 64 ] || return 1
  case "$1" in
    *[!0-9a-fA-F]*) return 1 ;;
  esac
  return 0
}

to_lower_hex() {
  printf '%s' "$1" | tr 'A-F' 'a-f'
}

normalize_tag() {
  _tag=$1
  [ -n "$_tag" ] || die "--version / OPENTENDRIL_VERSION must not be empty"
  case "$_tag" in
    v*) ;;
    *) _tag="v${_tag}" ;;
  esac
  case "$_tag" in
    *[!A-Za-z0-9._-]*) die "invalid release tag: ${_tag}" ;;
  esac
  printf '%s' "$_tag"
}

require_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "$1 is required"
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --)
        shift
        break
        ;;
      -h|--help)
        want_help=1
        shift
        ;;
      --governed)
        governed=1
        shift
        ;;
      --governed-upgrade)
        governed_upgrade=1
        shift
        ;;
      --governed-remote-git)
        governed_remote_git=1
        shift
        ;;
      --governed-remote-git-upgrade)
        governed_remote_git_upgrade=1
        shift
        ;;
      --recover-upgrade)
        [ $# -ge 2 ] || die "--recover-upgrade requires a transaction path"
        recovery_transaction_path=$2
        shift 2
        ;;
      --recover-upgrade-active)
        recovery_transaction_path=__ACTIVE__
        shift
        ;;
      --recovery-contract)
        recovery_contract=1
        shift
        ;;
      --pollinator-user)
        [ $# -ge 2 ] || die "--pollinator-user requires an account name"
        pollinator_user=$2
        shift 2
        ;;
      --pollinator-user=*)
        pollinator_user=${1#--pollinator-user=}
        shift
        ;;
      --version)
        [ $# -ge 2 ] || die "--version requires a release tag"
        version=$2
        shift 2
        ;;
      --version=*)
        version=${1#--version=}
        shift
        ;;
      -*)
        die "unknown option: $1 (try --help)"
        ;;
      *)
        die "unexpected argument: $1 (try --help)"
        ;;
    esac
  done
  [ $# -eq 0 ] || die "unexpected argument: $1 (try --help)"
}

detect_platform() {
  raw_os=$(uname -s)
  raw_arch=$(uname -m)
  wsl=0

  case "$raw_os" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *)
      die "unsupported operating system: ${raw_os} (supported: linux, darwin)"
      ;;
  esac

  case "$raw_arch" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *)
      die "unsupported architecture: ${raw_arch} (supported: amd64, arm64)"
      ;;
  esac

  if [ "$os" = linux ]; then
    if [ -n "${WSL_DISTRO_NAME:-}" ]; then
      wsl=1
    else
      osrelease=$(cat /proc/sys/kernel/osrelease 2>/dev/null) || osrelease=
      case "$osrelease" in
        *[Mm]icrosoft*) wsl=1 ;;
      esac
    fi
  fi
}

release_base() {
  if [ -n "$version" ]; then
    tag=$(normalize_tag "$version")
    printf '%s/download/%s' "$RELEASE_ROOT" "$tag"
  else
    printf '%s/latest/download' "$RELEASE_ROOT"
  fi
}

download() {
  _url=$1
  _dest=$2
  case "$_url" in
    https://github.com/opentendril/opentendril/releases/*) ;;
    *) die "refusing download from ${_url}" ;;
  esac
  command -v curl >/dev/null 2>&1 || die "curl is required"
  curl -fsSL --proto '=https' --proto-redir '=https' --max-redirs 5 --connect-timeout 5 --max-time 180 \
    -o "$_dest" "$_url" </dev/null || die "failed to download ${_url}"
  [ -f "$_dest" ] || die "download produced no file: ${_dest}"
}

download_docker_gpg() {
  _dest=$1
  case "$DOCKER_GPG_URL" in
    https://download.docker.com/linux/ubuntu/gpg) ;;
    *) die "refusing Docker bootstrap URL ${DOCKER_GPG_URL}" ;;
  esac
  command -v curl >/dev/null 2>&1 || die "curl is required"
  curl -fsSL --proto '=https' --proto-redir '=https' --max-redirs 5 --connect-timeout 5 --max-time 180 \
    -o "$_dest" "$DOCKER_GPG_URL" </dev/null || die "failed to download Docker repository key"
  [ -f "$_dest" ] || die "Docker repository key download produced no file"
}

expected_hash=""
match_count=0

ingest_checksum_line() {
  _line=$1
  case "$_line" in
    ''|'#'*) return 0 ;;
  esac
  _hash=${_line%% *}
  _rest=${_line#"$_hash"}
  while :; do
    case "$_rest" in
      ' '*) _rest=${_rest# } ;;
      *) break ;;
    esac
  done
  _name=$_rest
  case "$_name" in
    '*'*) _name=${_name#\*} ;;
  esac
  [ "$_name" = "$archive" ] || return 0
  match_count=$((match_count + 1))
  expected_hash=$_hash
}

verify_archive() {
  match_count=0
  expected_hash=""
  while IFS= read -r line || [ -n "$line" ]; do
    ingest_checksum_line "$line"
  done <"$checksums_path"

  if [ "$match_count" -eq 0 ]; then
    die "checksums.txt has no entry for ${archive}"
  fi
  if [ "$match_count" -gt 1 ]; then
    die "checksums.txt has ${match_count} entries for ${archive} (exactly one required)"
  fi
  is_hex64 "$expected_hash" || die "checksums.txt entry for ${archive} is not a SHA-256 hex digest"

  if command -v sha256sum >/dev/null 2>&1; then
    hash_out=$(sha256sum "$archive_path") || die "failed to hash ${archive}"
  elif command -v shasum >/dev/null 2>&1; then
    hash_out=$(shasum -a 256 "$archive_path") || die "failed to hash ${archive}"
  else
    die "checksum verification requires sha256sum or shasum -a 256"
  fi
  actual_hash=$(to_lower_hex "${hash_out%% *}")
  want_hash=$(to_lower_hex "$expected_hash")
  is_hex64 "$actual_hash" || die "computed digest for ${archive} is not a SHA-256 hex digest"
  if [ "$actual_hash" != "$want_hash" ]; then
    die "SHA-256 mismatch for ${archive} (refusing to extract or install)"
  fi
}

verify_named_asset() {
  _asset_name=$1
  _asset_path=$2
  _asset_hash=
  _asset_count=0
  while IFS= read -r _asset_line || [ -n "$_asset_line" ]; do
    case "$_asset_line" in ''|'#'*) continue ;; esac
    _asset_candidate=${_asset_line%% *}
    _asset_rest=${_asset_line#"$_asset_candidate"}
    while :; do
      case "$_asset_rest" in ' '*) _asset_rest=${_asset_rest# } ;; *) break ;; esac
    done
    case "$_asset_rest" in '*'*) _asset_rest=${_asset_rest#\*} ;; esac
    [ "$_asset_rest" = "$_asset_name" ] || continue
    _asset_count=$((_asset_count + 1))
    _asset_hash=$_asset_candidate
  done <"$checksums_path"
  [ "$_asset_count" -eq 1 ] || die "checksums.txt must contain exactly one entry for ${_asset_name}"
  is_hex64 "$_asset_hash" || die "checksums.txt entry for ${_asset_name} is not a SHA-256 digest"
  if command -v sha256sum >/dev/null 2>&1; then
    _asset_actual=$(sha256sum "$_asset_path") || die "failed to hash ${_asset_name}"
  elif command -v shasum >/dev/null 2>&1; then
    _asset_actual=$(shasum -a 256 "$_asset_path") || die "failed to hash ${_asset_name}"
  else
    die "checksum verification requires sha256sum or shasum -a 256"
  fi
  [ "$(to_lower_hex "${_asset_actual%% *}")" = "$(to_lower_hex "$_asset_hash")" ] ||
    die "SHA-256 mismatch for ${_asset_name} (refusing to install)"
}

obtain_upgrade_entrypoint() {
  [ -n "${pinned_release_base:-}" ] || die "native upgrade entrypoint requires a pinned governed release"
  upgrade_entrypoint_path="${workdir}/tendril-upgrade.sh"
  download "${pinned_release_base}/tendril-upgrade.sh" "$upgrade_entrypoint_path"
  verify_named_asset tendril-upgrade.sh "$upgrade_entrypoint_path"
  [ -s "$upgrade_entrypoint_path" ] || die "verified native upgrade entrypoint is empty"
}

install_native_upgrade_entrypoint() {
  require_cmd install
  require_cmd mv
  for _dir in /usr /usr/local /usr/local/sbin; do
    [ ! -L "$_dir" ] || die "native upgrade resolution path contains symlink ${_dir}"
    fs_is_dir "$_dir" || die "native upgrade resolution path is missing: ${_dir}"
    [ "$(fs_owner "$_dir")" = root ] || die "native upgrade resolution directory ${_dir} is not root-owned"
    _permissions=$(fs_mode "$_dir") || die "cannot read permissions of ${_dir}"
    case "$_permissions" in *[2367][0-7]|*[0-7][2367]) die "native upgrade resolution directory ${_dir} is group/world writable" ;; esac
  done
  if fs_exists "$ADMIN_UPGRADE_PATH"; then
    ! fs_is_symlink "$ADMIN_UPGRADE_PATH" || die "${ADMIN_UPGRADE_PATH} is a symlink"
    fs_is_file "$ADMIN_UPGRADE_PATH" || die "${ADMIN_UPGRADE_PATH} is not a regular file"
    [ "$(fs_owner "$ADMIN_UPGRADE_PATH")" = root ] && [ "$(fs_group "$ADMIN_UPGRADE_PATH")" = root ] ||
      die "${ADMIN_UPGRADE_PATH} is not root-controlled; refusing to replace it"
  fi
  _staged="/usr/local/sbin/.tendril-upgrade.new.$$"
  if fs_exists "$_staged"; then
    die "staging path ${_staged} already exists"
  fi
  install -o root -g root -m 0755 "$upgrade_entrypoint_path" "$_staged" </dev/null || die "failed to stage ${ADMIN_UPGRADE_PATH}"
  [ "$(fs_owner "$_staged")" = root ] && [ "$(fs_group "$_staged")" = root ] && [ "$(fs_mode "$_staged")" = 755 ] ||
    die "staged native upgrade entrypoint is not root-owned mode 0755"
  mv -f "$_staged" "$ADMIN_UPGRADE_PATH" || {
    rm -f "$_staged"
    die "failed to install ${ADMIN_UPGRADE_PATH}"
  }
  ! fs_is_symlink "$ADMIN_UPGRADE_PATH" && fs_is_file "$ADMIN_UPGRADE_PATH" || die "installed native upgrade entrypoint is not a regular file"
  [ "$(fs_owner "$ADMIN_UPGRADE_PATH")" = root ] && [ "$(fs_group "$ADMIN_UPGRADE_PATH")" = root ] && [ "$(fs_mode "$ADMIN_UPGRADE_PATH")" = 755 ] ||
    die "installed native upgrade entrypoint is not root-owned mode 0755"
}

record_pollinator_account() {
  [ "$governed" -eq 1 ] || [ "$governed_upgrade" -eq 1 ] || return 0
  [ -n "$pollinator_user" ] || die "cannot record an unidentified Pollinator-hosting account"
  require_cmd install
  if fs_exists "$POLLINATOR_ACCOUNT_PATH"; then
    ! fs_is_symlink "$POLLINATOR_ACCOUNT_PATH" || die "${POLLINATOR_ACCOUNT_PATH} is a symlink"
    fs_is_file "$POLLINATOR_ACCOUNT_PATH" || die "${POLLINATOR_ACCOUNT_PATH} is not a regular file"
    [ "$(fs_owner "$POLLINATOR_ACCOUNT_PATH")" = root ] && [ "$(fs_group "$POLLINATOR_ACCOUNT_PATH")" = root ] && [ "$(fs_mode "$POLLINATOR_ACCOUNT_PATH")" = 600 ] ||
      die "${POLLINATOR_ACCOUNT_PATH} is not a protected root-owned account record"
    _recorded_user=$(cat "$POLLINATOR_ACCOUNT_PATH") || die "cannot read ${POLLINATOR_ACCOUNT_PATH}"
    [ "$_recorded_user" = "$pollinator_user" ] || die "the existing full governed Pollinator account evidence conflicts with --pollinator-user"
    return 0
  fi
  if fs_exists /etc/opentendril; then
    ! fs_is_symlink /etc/opentendril || die "/etc/opentendril is a symlink"
    fs_is_dir /etc/opentendril || die "/etc/opentendril is not a directory"
    [ "$(fs_owner /etc/opentendril)" = root ] && [ "$(fs_group /etc/opentendril)" = root ] || die "/etc/opentendril is not root-controlled"
    _dir_mode=$(fs_mode /etc/opentendril) || die "cannot inspect /etc/opentendril permissions"
    case "$_dir_mode" in *[2367][0-7]) die "/etc/opentendril is group/world writable" ;; esac
  fi
  install -d -o root -g root -m 0700 /etc/opentendril </dev/null || die "failed to create /etc/opentendril"
  printf '%s\n' "$pollinator_user" >"${workdir}/pollinator-account" || die "failed to stage the Pollinator account record"
  install -o root -g root -m 0600 "${workdir}/pollinator-account" "$POLLINATOR_ACCOUNT_PATH" </dev/null || die "failed to record the established Pollinator-hosting account"
  [ "$(fs_owner "$POLLINATOR_ACCOUNT_PATH")" = root ] && [ "$(fs_group "$POLLINATOR_ACCOUNT_PATH")" = root ] && [ "$(fs_mode "$POLLINATOR_ACCOUNT_PATH")" = 600 ] ||
    die "Pollinator account record is not root-owned mode 0600"
}

write_full_posture_file() {
  [ "$governed" -eq 1 ] || [ "$governed_upgrade" -eq 1 ] || return 0
  printf '%s\n' "$POSTURE_FULL" >"${workdir}/deployment-posture" || die "failed to stage the full deployment posture"
  install -o "$STEM_USER" -g "$STEM_USER" -m 0600 "${workdir}/deployment-posture" "$POSTURE_FILE" </dev/null || die "failed to record the full deployment posture"
  [ "$(fs_owner "$POSTURE_FILE")" = "$STEM_USER" ] && [ "$(fs_group "$POSTURE_FILE")" = "$STEM_USER" ] && [ "$(fs_mode "$POSTURE_FILE")" = 600 ] ||
    die "full deployment posture evidence is not protected by the Stem principal"
}

verify_health_response() {
	_health_path=$1
	_http_status=$2
	_expected_posture=$3
	_expected_version=$4
	_verification_mode=$5
	python3 - "$_health_path" "$_http_status" "$_expected_posture" "$_expected_version" "$_verification_mode" <<'PY'
import json
import sys

path, status, posture, version, mode = sys.argv[1:]
known = {"docker-daemon", "api-key", "disk-space", "memory", "workspace"}
optional = {"docker-daemon", "api-key"} if posture == "remote-git" else set()

try:
    with open(path, "r", encoding="utf-8") as response_file:
        report = json.load(response_file)
except Exception as error:
    print("health response is not valid JSON: " + str(error), file=sys.stderr)
    raise SystemExit(1)

if not isinstance(report, dict):
    print("health response is not an object", file=sys.stderr)
    raise SystemExit(1)
if report.get("overall") is not True and report.get("overall") is not False:
    print("health response has no boolean overall result", file=sys.stderr)
    raise SystemExit(1)
results = report.get("results")
if not isinstance(results, dict) or not known.issubset(results):
    print("health response is missing structured check results", file=sys.stderr)
    raise SystemExit(1)

all_healthy = True
required_healthy = True
for name, result in results.items():
    if not isinstance(result, dict) or (result.get("healthy") is not True and result.get("healthy") is not False):
        print("health response has a malformed check result", file=sys.stderr)
        raise SystemExit(1)
    if not result["healthy"]:
        all_healthy = False
        if name not in optional:
            required_healthy = False

if report["overall"] is not all_healthy:
    print("health aggregate contradicts its check results", file=sys.stderr)
    raise SystemExit(1)
if ("deploymentPosture" in report) != ("requiredHealthy" in report):
    print("health response has incomplete required-health evidence", file=sys.stderr)
    raise SystemExit(1)

has_required_evidence = "deploymentPosture" in report and "requiredHealthy" in report
if mode == "candidate" and not has_required_evidence:
    print("candidate Stem omitted posture-aware required-health evidence", file=sys.stderr)
    raise SystemExit(1)
if mode == "rollback" and not has_required_evidence:
    if not version.startswith("tendril "):
        print("rollback Stem version is not available for legacy health qualification", file=sys.stderr)
        raise SystemExit(1)
    legacy_version = version.removeprefix("tendril ")
    try:
        legacy_parts = tuple(int(part) for part in legacy_version.split("."))
    except Exception:
        legacy_parts = ()
    if len(legacy_parts) != 3 or legacy_parts > (0, 5, 7):
        print("rollback Stem does not implement a recognized legacy health contract", file=sys.stderr)
        raise SystemExit(1)
if has_required_evidence:
    if report.get("deploymentPosture") != posture:
        print("health response deployment posture does not match the protected posture", file=sys.stderr)
        raise SystemExit(1)
    if report.get("requiredHealthy") is not required_healthy:
        print("health response required-health evidence contradicts its checks", file=sys.stderr)
        raise SystemExit(1)

if status not in ("200", "503"):
    print("health endpoint returned an unexpected HTTP status", file=sys.stderr)
    raise SystemExit(1)
expected_status = "200" if all_healthy else "503"
if status != expected_status:
    print("health HTTP status contradicts its aggregate result", file=sys.stderr)
    raise SystemExit(1)
if not required_healthy:
    print("a mandatory health check failed", file=sys.stderr)
    raise SystemExit(1)

# Only a structured remote-git report may carry HTTP 503 through this gate,
# and only when every failed result is one of the two posture-exempt checks.
if status == "503" and (posture != "remote-git" or all_healthy or not optional):
    print("HTTP 503 is not explained by remote-git optional health checks", file=sys.stderr)
    raise SystemExit(1)
PY
}

verify_stem_health() {
  require_cmd curl
  require_cmd python3
  require_cmd rm
  _health_path=${workdir}/stem-health.json
  _health_error=${workdir}/stem-health-error
  _attempt=0
  while [ "$_attempt" -lt 30 ]; do
    rm -f "$_health_path" || return 1
    if _status=$(curl --proto '=http' --unix-socket "$GREENHOUSE_SOCKET" --connect-timeout 2 --max-time 5 \
      -sS -o "$_health_path" -w '%{http_code}' http://localhost/health 2>/dev/null); then
      if verify_health_response "$_health_path" "$_status" "$1" "$2" "$3" 2>"$_health_error"; then
        return 0
      fi
    else
      _status=
    fi
    _attempt=$((_attempt + 1))
    sleep 1
  done
  if [ -s "$_health_error" ]; then
    printf 'Stem health evidence rejected: ' >&2
    cat "$_health_error" >&2
  fi
  return 1
}

verify_required_stem_ingress() {
  require_cmd curl
  require_cmd python3
  require_cmd rm
  _readiness_path=${workdir}/stem-readiness.json
  _attempt=0
  while [ "$_attempt" -lt 30 ]; do
    rm -f "$_readiness_path" || return 1
    if _status=$(curl --proto '=http' --unix-socket "$GREENHOUSE_SOCKET" --connect-timeout 2 --max-time 5 \
      -sS -o "$_readiness_path" -w '%{http_code}' http://localhost/ready 2>/dev/null); then
      if [ "$_status" = 200 ] && python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); a=d.get("transportAvailability"); required=["localHttp"] + (["remoteHttps"] if sys.argv[2] == "remote-git" else []); sys.exit(0 if isinstance(a,dict) and d.get("coreLive") is True and d.get("ready") is True and all(a.get(k) == "available" for k in required) else 1)' "$_readiness_path" "$1" 2>/dev/null; then
        return 0
      fi
      if [ "$_status" = 404 ] && [ "$1" = full ] && [ "$2" = rollback ]; then
        _legacy_version=${3#tendril }
        case "$_legacy_version" in
          0.[0-4].*|0.5.[0-4])
          _legacy_port=${upgrade_port:-}
          if [ -z "$_legacy_port" ]; then
            _legacy_port=$(resolve_upgrade_port 2>/dev/null || true)
          fi
          case "$_legacy_port" in ''|*[!0-9]*) return 1 ;; esac
          if _legacy_status=$(curl --proto '=http' --connect-timeout 2 --max-time 5 -sS -o /dev/null -w '%{http_code}' \
            "http://127.0.0.1:${_legacy_port}/health" 2>/dev/null); then
            [ "$_legacy_status" = 200 ] && return 0
          fi
          ;;
        esac
      fi
    fi
    _attempt=$((_attempt + 1))
    sleep 1
  done
  return 1
}

verify_stem_runtime_identity() {
  _expected_posture=$1
  _expected_version=$2
  _posture_file_state=$3
  _require_active=$4
  _expected_artifact=$5
  require_cmd runuser
  require_cmd readlink
  require_cmd systemctl
  require_cmd cmp
  [ ! -L "$_expected_artifact" ] && fs_is_file "$_expected_artifact" || return 1
  [ ! -L "$STEM_BIN" ] && fs_is_file "$STEM_BIN" &&
    [ "$(fs_owner "$STEM_BIN")" = "$STEM_USER" ] && [ "$(fs_group "$STEM_BIN")" = "$STEM_USER" ] && [ "$(fs_mode "$STEM_BIN")" = 750 ] || return 1
  cmp -s "$_expected_artifact" "$STEM_BIN" || return 1
  _installed_version=$(runuser -u "$STEM_USER" -- env -i HOME="$STEM_HOME" USER="$STEM_USER" LOGNAME="$STEM_USER" PATH=/usr/bin:/bin \
    "$STEM_BIN" --version 2>/dev/null) || return 1
  [ "$_installed_version" = "$_expected_version" ] || return 1

  case "$_expected_posture" in
    "$POSTURE_REMOTE")
      [ ! -L "$POSTURE_FILE" ] && fs_is_file "$POSTURE_FILE" &&
        [ "$(fs_owner "$POSTURE_FILE")" = "$STEM_USER" ] && [ "$(fs_group "$POSTURE_FILE")" = "$STEM_USER" ] && [ "$(fs_mode "$POSTURE_FILE")" = 600 ] &&
        [ "$(cat "$POSTURE_FILE" 2>/dev/null || true)" = "$POSTURE_REMOTE" ] || return 1
      ;;
    "$POSTURE_FULL")
      case "$_posture_file_state" in
        present)
          [ ! -L "$POSTURE_FILE" ] && fs_is_file "$POSTURE_FILE" &&
            [ "$(fs_owner "$POSTURE_FILE")" = "$STEM_USER" ] && [ "$(fs_group "$POSTURE_FILE")" = "$STEM_USER" ] && [ "$(fs_mode "$POSTURE_FILE")" = 600 ] &&
            [ "$(cat "$POSTURE_FILE" 2>/dev/null || true)" = "$POSTURE_FULL" ] || return 1
          ;;
        absent)
          fs_exists "$POSTURE_FILE" && return 1
          ;;
        *) return 1 ;;
      esac
      ;;
    *) return 1 ;;
  esac

  _effective=$(systemctl show tendril.service --property=User,Group,WorkingDirectory,ExecStart,Environment </dev/null 2>/dev/null) || return 1
  printf '%s\n' "$_effective" | grep -Fq 'User=tendril' || return 1
  printf '%s\n' "$_effective" | grep -Fq 'Group=tendril' || return 1
  printf '%s\n' "$_effective" | grep -Fq 'WorkingDirectory=/home/tendril' || return 1
  if ! printf '%s\n' "$_effective" | grep -Fq 'path=/home/tendril/.local/bin/tendril' &&
    ! printf '%s\n' "$_effective" | grep -Fq 'argv[]=/home/tendril/.local/bin/tendril serve' &&
    ! printf '%s\n' "$_effective" | grep -Fxq 'ExecStart=/home/tendril/.local/bin/tendril serve'; then
    return 1
  fi
  case "$_expected_posture" in
    "$POSTURE_REMOTE")
      printf '%s\n' "$_effective" | grep -Fq "${POSTURE_ENV}=${POSTURE_REMOTE}" || return 1
      ;;
    "$POSTURE_FULL")
      printf '%s\n' "$_effective" | grep -Fq "${POSTURE_ENV}=" && return 1
      ;;
  esac

  if [ "$_require_active" -eq 0 ]; then
    if systemctl is-active --quiet tendril.service; then return 1; fi
    return 0
  fi
  systemctl is-active --quiet tendril.service || return 1
  _main_pid=$(systemctl show tendril.service --property=MainPID --value </dev/null 2>/dev/null) || return 1
  case "$_main_pid" in ''|*[!0-9]*|0) return 1 ;; esac
  _running_executable=$(readlink -e "/proc/${_main_pid}/exe" 2>/dev/null) || return 1
  [ "$_running_executable" = "$STEM_BIN" ] || return 1
  cmp -s "$_expected_artifact" "/proc/${_main_pid}/exe" || return 1
  _running_version=$(runuser -u "$STEM_USER" -- env -i HOME="$STEM_HOME" USER="$STEM_USER" LOGNAME="$STEM_USER" PATH=/usr/bin:/bin \
    "/proc/${_main_pid}/exe" --version 2>/dev/null) || return 1
  [ "$_running_version" = "$_expected_version" ]
}

verify_post_restart() {
  _posture=$1
  _expected_version=$2
  _mode=$3
  _posture_file_state=$4
  _require_active=$5
  _expected_artifact=$6
  stem_verification_failure=identity
  verify_stem_runtime_identity "$_posture" "$_expected_version" "$_posture_file_state" "$_require_active" "$_expected_artifact" || return 1
  if [ "$_require_active" -eq 1 ]; then
    stem_verification_failure=health
    verify_stem_health "$_posture" "$_expected_version" "$_mode" || return 1
    stem_verification_failure=ingress
    verify_required_stem_ingress "$_posture" "$_mode" "$_expected_version" || return 1
    stem_verification_failure=connectivity
    verify_pollinator_connectivity || return 1
  fi
  stem_verification_failure=identity
  verify_stem_runtime_identity "$_posture" "$_expected_version" "$_posture_file_state" "$_require_active" "$_expected_artifact" || return 1
  stem_verification_failure=
  return 0
}

verify_pollinator_connectivity() {
  [ "${upgrade_mcp:-0}" -eq 1 ] || return 0
  require_cmd runuser
  runuser -u "$pollinator_user" -- env -i \
    HOME="$pollinator_home" USER="$pollinator_user" LOGNAME="$pollinator_user" PATH=/usr/bin:/bin \
    "$mcp_dest" diagnose || return 1
}

capture_upgrade_administration_state() {
  mkdir -p "${workdir}/rollback" || die "failed to create rollback directory"
  chmod 0700 "${workdir}/rollback" || die "failed to protect rollback directory"
  if fs_exists "$ADMIN_UPGRADE_PATH"; then
    ! fs_is_symlink "$ADMIN_UPGRADE_PATH" && fs_is_file "$ADMIN_UPGRADE_PATH" || die "cannot safely capture existing ${ADMIN_UPGRADE_PATH}"
    [ "$(fs_owner "$ADMIN_UPGRADE_PATH")" = root ] && [ "$(fs_group "$ADMIN_UPGRADE_PATH")" = root ] || die "existing ${ADMIN_UPGRADE_PATH} is not root-controlled"
    cp -a "$ADMIN_UPGRADE_PATH" "${workdir}/rollback/admin-upgrade" || die "failed to capture ${ADMIN_UPGRADE_PATH} for rollback"
    rollback_had_admin_upgrade=1
  fi
}

capture_pollinator_account_state() {
  if fs_exists "$POLLINATOR_ACCOUNT_PATH"; then
    ! fs_is_symlink "$POLLINATOR_ACCOUNT_PATH" && fs_is_file "$POLLINATOR_ACCOUNT_PATH" || die "cannot safely capture existing ${POLLINATOR_ACCOUNT_PATH}"
    [ "$(fs_owner "$POLLINATOR_ACCOUNT_PATH")" = root ] && [ "$(fs_group "$POLLINATOR_ACCOUNT_PATH")" = root ] && [ "$(fs_mode "$POLLINATOR_ACCOUNT_PATH")" = 600 ] || die "existing ${POLLINATOR_ACCOUNT_PATH} is not protected root-owned state"
    cp -a "$POLLINATOR_ACCOUNT_PATH" "${workdir}/rollback/pollinator-account" || die "failed to capture ${POLLINATOR_ACCOUNT_PATH} for rollback"
    rollback_had_pollinator_account=1
  fi
}

capture_full_posture_state() {
  if fs_exists "$POSTURE_FILE"; then
    ! fs_is_symlink "$POSTURE_FILE" && fs_is_file "$POSTURE_FILE" || die "cannot safely capture existing deployment posture evidence"
    cp -a "$POSTURE_FILE" "${workdir}/rollback/deployment-posture" || die "failed to capture deployment posture evidence for rollback"
    rollback_had_posture_file=1
  fi
}

extract_member() {
  _member=$1
  command -v tar >/dev/null 2>&1 || die "tar is required"
  tar -C "$workdir" -xzf "$archive_path" "$_member" </dev/null || die "failed to extract ${_member} from ${archive}"
  if [ -L "${workdir}/${_member}" ] || [ ! -f "${workdir}/${_member}" ]; then
    die "archive member ${_member} is not a regular file"
  fi
  [ -s "${workdir}/${_member}" ] || die "extracted ${_member} is empty"
}

extract_tendril() {
  extract_member tendril
  if [ -e "${workdir}/tendril-mcp" ]; then
    die "tendril-mcp was extracted; local mode installs only tendril"
  fi
  extracted="${workdir}/tendril"
  staged_tendril_version=$(verify_binary_version "$extracted" tendril)
}

verify_binary_version() {
  _binary=$1
  _name=$2
  _reported=$("$_binary" --version </dev/null 2>/dev/null) || die "${_name} binary could not report its version"
  _expected=${version#v}
  if [ -n "$version" ] && [ "$_reported" != "${_name} ${_expected}" ]; then
    die "${_name} binary reports '${_reported}', expected '${_name} ${_expected}'"
  fi
  [ -n "$_reported" ] || die "${_name} binary reported an empty version"
  printf '%s' "$_reported"
}

query_tendril_version() {
  _source_binary=$1
  require_cmd runuser
  require_cmd install
  require_cmd mkdir
  require_cmd cmp
  require_cmd rm
  _probe_dir=/run/opentendril-version-probe.$$
  mkdir "$_probe_dir" || return 1
  if ! chmod 0711 "$_probe_dir"; then
    rm -rf "$_probe_dir" 2>/dev/null || true
    return 1
  fi
  _probe_binary=${_probe_dir}/tendril
  if ! install -o "$STEM_USER" -g "$STEM_USER" -m 0700 "$_source_binary" "$_probe_binary" </dev/null; then
    rm -rf "$_probe_dir" 2>/dev/null || true
    return 1
  fi
  if ! cmp -s "$_source_binary" "$_probe_binary"; then
    rm -rf "$_probe_dir" 2>/dev/null || true
    return 1
  fi
  _reported=$(runuser -u "$STEM_USER" -- env -i HOME="$STEM_HOME" USER="$STEM_USER" LOGNAME="$STEM_USER" PATH=/usr/bin:/bin \
    "$_probe_binary" --version </dev/null 2>/dev/null) || {
      rm -rf "$_probe_dir" 2>/dev/null || true
      return 1
    }
  rm -rf "$_probe_dir" || return 1
  case "$_reported" in 'tendril '*) _version=${_reported#tendril } ;; *) return 1 ;; esac
  printf '%s\n' "$_version" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' || return 1
  printf '%s' "$_reported"
}

post_restart_failure_message() {
	case "${stem_verification_failure:-unknown}" in
		identity) printf '%s' 'Stem executable or deployment posture verification failed after restart' ;;
		health) printf '%s' 'Stem application health check failed after restart' ;;
		ingress) printf '%s' 'Stem required ingress readiness check failed after restart' ;;
		connectivity) printf '%s' 'Pollinator MCP connectivity or authentication verification failed after restart' ;;
		*) printf '%s' 'Stem post-restart verification failed' ;;
	esac
}

install_tendril() {
  mkdir -p "$dest_dir" || die "cannot create ${dest_dir}"
  if command -v install >/dev/null 2>&1; then
    install -m 0755 "$extracted" "$dest_path" </dev/null || die "failed to install ${dest_path}"
  else
    cp "$extracted" "$dest_path" </dev/null || die "failed to copy ${dest_path}"
    chmod 0755 "$dest_path" || die "failed to chmod ${dest_path}"
  fi
  [ -f "$dest_path" ] || die "install produced no file: ${dest_path}"
}

path_has_dest() {
  case ":${PATH}:" in
    *":${dest_dir}:"*) return 0 ;;
  esac
  return 1
}

print_success() {
  platform="${os}/${arch}"
  if [ "$wsl" -eq 1 ]; then
    platform="${platform} (WSL follows the Linux LOCAL path)"
  fi
  printf '\n'
  printf 'Installed: %s\n' "$dest_path"
  printf 'Version:   %s\n' "$staged_tendril_version"
  printf 'Platform:  %s\n' "$platform"
  printf 'Posture:   LOCAL / SINGLE-PRINCIPAL\n'
  printf '\n'
  printf 'This installation does NOT establish the governed P1-P5 boundary.\n'
  printf 'The Stem will run as this account. That is a legitimate local posture;\n'
  printf 'it is not a governed installation.\n'
  printf '\n'
  printf 'Next:\n'
  printf '  tendril hardiness\n'
  printf '  tendril init\n'
  printf '\n'
  printf 'First-use documentation:\n'
  printf '  https://github.com/opentendril/opentendril/blob/main/docs/GUIDE-INSTALL.md\n'
  printf '  https://github.com/opentendril/opentendril/blob/main/docs/GUIDE-QUICKSTART.md\n'
  if ! path_has_dest; then
    printf '\n'
    printf '%s is not on PATH. Add it for this shell:\n' "$dest_dir"
    printf '  export PATH="%s:$PATH"\n' "$dest_dir"
  fi
}

prepare_workdir() {
  trap "$1" EXIT
  trap "$1; exit 1" INT HUP TERM
  workdir=$(mktemp -d "${TMPDIR:-/tmp}/opentendril-install.XXXXXX") || die "cannot create a temporary directory"
  checksums_path="${workdir}/checksums.txt"
  archive_path="${workdir}/${archive}"
}

prepare_upgrade_workdir() {
  trap 'governed_upgrade_cleanup; release_upgrade_transaction_lock' EXIT
  trap 'governed_upgrade_cleanup; release_upgrade_transaction_lock; exit 1' INT HUP TERM
  for _dir in /var /var/lib; do
    [ ! -L "$_dir" ] && fs_is_dir "$_dir" && [ "$(fs_owner "$_dir")" = root ] && [ "$(fs_group "$_dir")" = root ] ||
      die "upgrade transaction parent ${_dir} is not a root-controlled directory"
    _parent_mode=$(fs_mode "$_dir") || die "cannot inspect ${_dir} permissions"
    case "$_parent_mode" in *[2367][0-7]) die "upgrade transaction parent ${_dir} is group/world writable" ;; esac
  done
  if fs_exists "$UPGRADE_STATE_DIR"; then
    ! fs_is_symlink "$UPGRADE_STATE_DIR" && fs_is_dir "$UPGRADE_STATE_DIR" || die "${UPGRADE_STATE_DIR} is not a protected directory"
    [ "$(fs_owner "$UPGRADE_STATE_DIR")" = root ] && [ "$(fs_group "$UPGRADE_STATE_DIR")" = root ] && [ "$(fs_mode "$UPGRADE_STATE_DIR")" = 700 ] ||
      die "${UPGRADE_STATE_DIR} must be root-owned mode 0700"
  else
    install -d -o root -g root -m 0700 "$UPGRADE_STATE_DIR" </dev/null || die "cannot create ${UPGRADE_STATE_DIR}"
  fi
  workdir=$(mktemp -d "${UPGRADE_STATE_DIR}/transaction.XXXXXX") || die "cannot create a protected upgrade transaction directory"
  chmod 0700 "$workdir" || die "cannot protect the upgrade transaction directory"
  checksums_path="${workdir}/checksums.txt"
  archive_path="${workdir}/${archive}"
}

refuse_pending_upgrade() {
  if fs_exists "$UPGRADE_ACTIVE_MARKER"; then
    _pending=$(cat "$UPGRADE_ACTIVE_MARKER" 2>/dev/null || true)
    die "an interrupted upgrade transaction requires recovery before another upgrade; recovery material: ${_pending:-${UPGRADE_STATE_DIR}}"
  fi
}

write_upgrade_journal() {
  refuse_pending_upgrade
  case "$workdir" in
    "${UPGRADE_STATE_DIR}"/transaction.*|*/hostfs"${UPGRADE_STATE_DIR}"/transaction.*) ;;
    *) die "upgrade transaction directory is outside ${UPGRADE_STATE_DIR}" ;;
  esac
  [ -f "$0" ] || die "cannot retain the verified installer for interrupted-upgrade recovery"
  verify_named_asset install.sh "$0"
  cp -p "$0" "${workdir}/recovery-install.sh" || die "cannot retain the verified installer for interrupted-upgrade recovery"
  {
    printf 'recoveryVersion=1\n'
    printf 'posture=%s\n' "${posture_class:-}"
    printf 'pollinatorUser=%s\n' "${pollinator_user:-}"
    printf 'wasActive=%s\n' "$was_active"
    printf 'upgradeMcp=%s\n' "$upgrade_mcp"
    printf 'rollbackHadBaseline=%s\n' "$rollback_had_baseline"
    printf 'rollbackHadLegacy=%s\n' "$rollback_had_legacy"
    printf 'rollbackHadAdminUpgrade=%s\n' "$rollback_had_admin_upgrade"
    printf 'rollbackHadPollinatorAccount=%s\n' "$rollback_had_pollinator_account"
    printf 'rollbackHadPostureFile=%s\n' "$rollback_had_posture_file"
    printf 'rollbackGreenhouseStateCaptured=%s\n' "$rollback_greenhouse_state_captured"
    printf 'rollbackHadGreenhouseWrapper=%s\n' "${rollback_had_greenhouse_wrapper:-0}"
    printf 'rollbackHadGreenhouseTag=%s\n' "${rollback_had_greenhouse_tag:-0}"
    printf 'rollbackGreenhouseImageId=%s\n' "${rollback_greenhouse_image_id:-}"
    printf 'expectedImage=%s\n' "${expected_image:-}"
  } >"${workdir}/recovery-state" || die "cannot write upgrade recovery state"
  chmod 0600 "${workdir}/recovery-state" "${workdir}/recovery-install.sh" || die "cannot protect upgrade recovery files"
  printf '%s\n' "$workdir" >"${workdir}/active.new" || die "cannot write upgrade transaction pointer"
  chmod 0600 "${workdir}/active.new" || die "cannot protect upgrade transaction pointer"
  mv "${workdir}/active.new" "$UPGRADE_ACTIVE_MARKER" || die "cannot record active upgrade transaction"
}

clear_upgrade_journal() {
  if fs_exists "$UPGRADE_ACTIVE_MARKER"; then
    _pending=$(cat "$UPGRADE_ACTIVE_MARKER" 2>/dev/null || true)
    [ "$_pending" = "$workdir" ] || die "active upgrade marker points at a different transaction; preserving recovery evidence"
    rm -f "$UPGRADE_ACTIVE_MARKER" || die "cannot clear the completed upgrade transaction marker"
  fi
}

obtain_verified_archive() {
  base=$(release_base)
  download "${base}/checksums.txt" "$checksums_path"
  download "${base}/${archive}" "$archive_path"
  verify_archive
}

is_hex40() {
  [ "${#1}" -eq 40 ] || return 1
  case "$1" in
    *[!0-9a-fA-F]*) return 1 ;;
  esac
  return 0
}

resolve_release_source_sha() {
  _tag=$1
  require_cmd env
  require_cmd git
  require_cmd awk
  _refs=$(env -i PATH="$PATH" GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_TERMINAL_PROMPT=0 \
    git ls-remote "$RELEASE_GIT_URL" "refs/tags/${_tag}" "refs/tags/${_tag}^{}" </dev/null) ||
    die "cannot resolve source revision for release tag ${_tag}"
  _source_sha=$(printf '%s\n' "$_refs" | awk -v direct="refs/tags/${_tag}" -v peeled="refs/tags/${_tag}^{}" '
    NF != 2 || length($1) != 40 || $1 ~ /[^0-9a-fA-F]/ { invalid = 1; next }
    $2 == direct { direct_count++; direct_sha = $1; next }
    $2 == peeled { peeled_count++; peeled_sha = $1; next }
    { invalid = 1 }
    END {
      if (invalid || direct_count != 1 || peeled_count > 1) exit 1
      if (peeled_count == 1) print peeled_sha
      else print direct_sha
    }
  ') || die "release tag ${_tag} did not resolve to one valid Git source revision"
  is_hex40 "$_source_sha" || die "release tag ${_tag} resolved to an invalid source revision"
  release_source_sha=$(to_lower_hex "$_source_sha")
}

download_source_version() {
  _dest=$1
  _url="${SOURCE_RAW_ROOT}/${release_source_sha}/VERSION"
  case "$_url" in
    https://raw.githubusercontent.com/opentendril/opentendril/[0-9a-f]*/VERSION) ;;
    *) die "refusing canonical VERSION download from ${_url}" ;;
  esac
  command -v curl >/dev/null 2>&1 || die "curl is required"
  curl -fsSL --proto '=https' --proto-redir '=https' --max-redirs 5 --connect-timeout 5 --max-time 120 \
    -o "$_dest" "$_url" </dev/null || die "failed to download canonical VERSION for release source ${release_source_sha}"
  [ -f "$_dest" ] && [ -s "$_dest" ] || die "canonical VERSION download produced no file"
}

pin_governed_release() {
  _reported_version=${staged_tendril_version#tendril }
  if [ -z "$version" ]; then
    case "$_reported_version" in
      ''|*[!0-9.]*|.*|*.|*..*) die "tendril binary reports a non-canonical release version: ${_reported_version}" ;;
    esac
    printf '%s\n' "$_reported_version" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' ||
      die "tendril binary reports a non-canonical release version: ${_reported_version}"
    version=$_reported_version
  fi

  release_tag=$(normalize_tag "$version")
  version=$release_tag
  expected_release_version=${release_tag#v}
  pinned_release_base="${RELEASE_ROOT}/download/${release_tag}"

  download "${pinned_release_base}/checksums.txt" "$checksums_path"
  verify_archive

  resolve_release_source_sha "$release_tag"
  canonical_version_path="${workdir}/release-VERSION"
  download_source_version "$canonical_version_path"
  canonical_release_version=$(cat "$canonical_version_path") || die "cannot read canonical VERSION for ${release_tag}"
  _canonical_bytes=$(wc -c <"$canonical_version_path" | tr -d '[:space:]')
  if [ "$_canonical_bytes" -ne "${#canonical_release_version}" ] &&
    [ "$_canonical_bytes" -ne $((${#canonical_release_version} + 1)) ]; then
    die "canonical VERSION for ${release_tag} must contain only MAJOR.MINOR.PATCH"
  fi
  printf '%s\n' "$canonical_release_version" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' ||
    die "canonical VERSION for ${release_tag} is not a stable MAJOR.MINOR.PATCH version"
  [ "$canonical_release_version" = "$expected_release_version" ] ||
    die "canonical VERSION ${canonical_release_version} does not match release tag ${release_tag}"
}

# require_remote_git_binary_compat runs after the release pin and before any
# protected host change. A checksum-valid historical binary that does not
# implement execution denial is refused. The refusal text does not include
# the probe path or the binary's own output.
require_remote_git_binary_compat() {
  _binary=$1
  require_cmd env
  _probe="${workdir}/remote-git-compat"
  rm -rf "$_probe"
  mkdir -p "$_probe" || die "cannot create a remote-git compatibility probe directory"
  printf '%s\n' "$POSTURE_REMOTE" >"${_probe}/deployment-posture" || die "cannot write the remote-git compatibility probe"
  _output=$(
    env -i PATH="$PATH" HOME="${workdir}" TMPDIR="${workdir}" LC_ALL=C \
      "${POSTURE_ENV}=${POSTURE_REMOTE}" \
      "$_binary" remote-git-compat "$_probe" </dev/null 2>"${_probe}/stderr"
  ) || die "tendril binary does not enforce remote-git execution denial"
  [ "$_output" = "remote-git-compat: execution-denied git-admitted" ] ||
    die "tendril binary does not enforce remote-git execution denial"
}

verify_greenhouse_archive_metadata() {
  require_cmd python3
  expected_image="opentendril-greenhouse:${canonical_release_version}"
  python3 - "$archive_path" "$expected_image" "$canonical_release_version" "$release_source_sha" <<'PY'
import gzip
import json
import pathlib
import re
import sys
import tarfile


def fail(message):
    raise SystemExit("install.sh: Greenhouse archive metadata is invalid: " + message)


archive_path = pathlib.Path(sys.argv[1])
expected_tag = sys.argv[2]
expected_version = sys.argv[3]
expected_revision = sys.argv[4]
if not re.fullmatch(r"[0-9a-f]{40}", expected_revision):
    fail("bound source revision is not a full Git commit SHA")
try:
    with gzip.open(archive_path, "rb") as compressed:
        with tarfile.open(fileobj=compressed, mode="r:") as archive:
            members = archive.getmembers()
            member_map = {}
            for member in members:
                path = pathlib.PurePosixPath(member.name)
                if path.is_absolute() or ".." in path.parts or not (member.isfile() or member.isdir()):
                    fail("archive contains an unsafe or unsupported member")
                if member.name in member_map:
                    fail("archive contains duplicate members")
                member_map[member.name] = member

            manifest_member = member_map.get("manifest.json")
            if manifest_member is None or not manifest_member.isfile():
                fail("archive has no regular manifest.json")
            manifest = json.load(archive.extractfile(manifest_member))
            if not isinstance(manifest, list) or len(manifest) != 1:
                fail("archive must contain exactly one image")
            image = manifest[0]
            if image.get("RepoTags") != [expected_tag]:
                fail("image tag does not match the pinned release identity")
            config_name = image.get("Config")
            config_member = member_map.get(config_name)
            if config_member is None or not config_member.isfile():
                fail("archive is missing its regular image config")
            config = json.load(archive.extractfile(config_member))
            if config.get("os") != "linux" or config.get("architecture") != "amd64":
                fail("image is not linux/amd64")
            labels = (config.get("config") or {}).get("Labels") or {}
            if labels.get("org.opencontainers.image.version") != expected_version:
                fail("OCI version label does not match canonical VERSION")
            if labels.get("org.opencontainers.image.revision") != expected_revision:
                fail("OCI source revision label does not match the pinned release tag")
            layers = image.get("Layers")
            if not isinstance(layers, list) or not layers or any(layer not in member_map for layer in layers):
                fail("archive is missing a referenced image layer")
except (OSError, EOFError, tarfile.TarError, json.JSONDecodeError, TypeError, AttributeError) as error:
    fail("archive is malformed: " + str(error))

print("PASS Greenhouse image tag, linux/amd64, canonical VERSION, and source revision")
PY
}

obtain_verified_greenhouse_archive() {
  archive=$GREENHOUSE_ARCHIVE
  archive_path="${workdir}/${archive}"
  download "${pinned_release_base}/${archive}" "$archive_path"
  verify_archive
  verify_greenhouse_archive_metadata
}

tendril_docker() {
  _docker_path=$(command -v docker) || die "docker CLI is required for the ${STEM_USER} rootless daemon"
  case "$_docker_path" in
    */*) _docker_path_dir=${_docker_path%/*} ;;
    *) die "cannot determine the Docker CLI directory" ;;
  esac
  _runtime="/run/user/${tendril_uid}"
  _host="unix://${_runtime}/docker.sock"
  sudo -u "$STEM_USER" -H env -i \
    PATH="${_docker_path_dir}:/usr/bin:/bin" \
    HOME="$STEM_HOME" USER="$STEM_USER" LOGNAME="$STEM_USER" \
    XDG_RUNTIME_DIR="$_runtime" DOCKER_HOST="$_host" \
    docker --host="$_host" "$@" </dev/null
}

tendril_docker_load_verified_archive() {
  _docker_path=$(command -v docker) || die "docker CLI is required for the ${STEM_USER} rootless daemon"
  case "$_docker_path" in
    */*) _docker_path_dir=${_docker_path%/*} ;;
    *) die "cannot determine the Docker CLI directory" ;;
  esac
  _runtime="/run/user/${tendril_uid}"
  _host="unix://${_runtime}/docker.sock"
  sudo -u "$STEM_USER" -H env -i \
    PATH="${_docker_path_dir}:/usr/bin:/bin" \
    HOME="$STEM_HOME" USER="$STEM_USER" LOGNAME="$STEM_USER" \
    XDG_RUNTIME_DIR="$_runtime" DOCKER_HOST="$_host" \
    docker --host="$_host" load <"$archive_path"
}

load_verified_greenhouse_image() {
  require_cmd sudo
  require_cmd env
  require_cmd docker
  _opts=$(tendril_docker info --format '{{.SecurityOptions}}') ||
    die "cannot query the ${STEM_USER} rootless Docker daemon before loading Greenhouse"
  case "$_opts" in
    *rootless*) ;;
    *) die "refusing Greenhouse image load: ${STEM_USER} Docker daemon is not rootless (SecurityOptions: ${_opts})" ;;
  esac
  tendril_docker_load_verified_archive || die "failed to load the verified Greenhouse image into the ${STEM_USER} rootless Docker daemon"
  _loaded_metadata=$(tendril_docker image inspect --format '{{.Id}}|{{.Os}}/{{.Architecture}}|{{index .Config.Labels "org.opencontainers.image.version"}}|{{index .Config.Labels "org.opencontainers.image.revision"}}' "$expected_image") ||
    die "verified Greenhouse image ${expected_image} is missing from the ${STEM_USER} rootless Docker daemon after load"
  IFS='|' read -r greenhouse_image_id _loaded_platform _loaded_version _loaded_revision <<EOF
$_loaded_metadata
EOF
  case "$greenhouse_image_id" in
    sha256:*) is_hex64 "${greenhouse_image_id#sha256:}" || die "loaded Greenhouse image has an invalid immutable image ID: ${greenhouse_image_id}" ;;
    *) die "loaded Greenhouse image has no immutable sha256 image ID: ${greenhouse_image_id}" ;;
  esac
  _expected_metadata="linux/amd64|${canonical_release_version}|${release_source_sha}"
  _actual_metadata="${_loaded_platform}|${_loaded_version}|${_loaded_revision}"
  [ "$_actual_metadata" = "$_expected_metadata" ] ||
    die "loaded Greenhouse image metadata is incoherent: ${_actual_metadata} (expected ${_expected_metadata})"
  printf 'PASS Greenhouse image loaded into tendril rootless Docker: %s (%s)\n' "$expected_image" "$greenhouse_image_id"
}

read_greenhouse_tag_state() {
  _tag_rows=$(tendril_docker image ls --format '{{.Repository}}:{{.Tag}}' --filter "reference=${expected_image}") || return 1
  greenhouse_tag_present=0
  greenhouse_tag_image_id=""
  [ -n "$_tag_rows" ] || return 0
  case "$_tag_rows" in
    *'
'*) return 1 ;;
  esac
  [ "$_tag_rows" = "$expected_image" ] || return 1
  greenhouse_tag_image_id=$(tendril_docker image inspect --format '{{.Id}}' "$expected_image") || return 1
  case "$greenhouse_tag_image_id" in
    sha256:*) is_hex64 "${greenhouse_tag_image_id#sha256:}" || return 1 ;;
    *) return 1 ;;
  esac
  greenhouse_tag_present=1
}

capture_greenhouse_rollback_state() {
  rollback_had_greenhouse_wrapper=0
  rollback_had_greenhouse_tag=0
  rollback_greenhouse_image_id=""
  if fs_exists "$GREENHOUSE_WRAPPER"; then
    ! fs_is_symlink "$GREENHOUSE_WRAPPER" || die "${GREENHOUSE_WRAPPER} is a symlink; cannot capture it for governed-upgrade rollback"
    fs_is_file "$GREENHOUSE_WRAPPER" || die "${GREENHOUSE_WRAPPER} is not a regular file; cannot capture it for governed-upgrade rollback"
    cp -a "$GREENHOUSE_WRAPPER" "${workdir}/rollback/greenhouse-wrapper" || die "failed to capture ${GREENHOUSE_WRAPPER} for rollback"
    rollback_had_greenhouse_wrapper=1
  fi

  read_greenhouse_tag_state || die "cannot capture the prior Greenhouse release-tag mapping from the ${STEM_USER} rootless Docker daemon"
  if [ "$greenhouse_tag_present" -eq 1 ]; then
    rollback_had_greenhouse_tag=1
    rollback_greenhouse_image_id=$greenhouse_tag_image_id
  fi
  rollback_greenhouse_state_captured=1
}

write_greenhouse_wrapper() {
  wrapper_source="${workdir}/opentendril-greenhouse"
  cat >"$wrapper_source" <<EOF
#!/bin/sh
set -eu

CONTAINER='${GREENHOUSE_CONTAINER}'
IMAGE='${expected_image}'
IMAGE_ID='${greenhouse_image_id}'
STEM_UID='${tendril_uid}'
STEM_SOCKET='${GREENHOUSE_SOCKET}'
SOCKET_CHECK_PATH='${GREENHOUSE_SOCKET}'
TRANSPORT_DIR='/var/lib/opentendril-transport'
DOCKER_HOST="unix:///run/user/\${STEM_UID}/docker.sock"
DOCKER_BIN='/usr/bin/docker'
RUNUSER_BIN='/usr/sbin/runuser'
ENV_BIN='/usr/bin/env'
ID_BIN='/usr/bin/id'

fail() {
  printf 'opentendril-greenhouse: %s\n' "\$*" >&2
  exit 1
}

usage() {
  printf 'Usage: sudo %s {start|stop|restart|status|check|address}\n' "\$0" >&2
}

[ "\$#" -eq 1 ] || { usage; fail 'exactly one supported verb is required'; }
verb=\$1
case "\$verb" in
  start|stop|restart|status|check|address) ;;
  *) usage; fail "unsupported verb: \$verb" ;;
esac
caller_uid=\$("\$ID_BIN" -u)
[ "\$caller_uid" = 0 ] || fail "requires an explicit administrator invocation, for example: sudo \$0 \$verb"

EOF
  # Identical bytes to scripts/greenhouse-lifecycle.sh. A published
  # install.sh carries this copy and does not read a checkout.
  # scripts/dev-deploy-test.sh rejects drift between the two.
  cat >>"$wrapper_source" <<'END_GREENHOUSE_LIFECYCLE'
rootless_docker() {
  "$RUNUSER_BIN" -u tendril -- "$ENV_BIN" -i \
    PATH=/usr/bin:/bin \
    HOME=/home/tendril USER=tendril LOGNAME=tendril \
    XDG_RUNTIME_DIR="/run/user/${STEM_UID}" DOCKER_HOST="${DOCKER_HOST}" \
    "$DOCKER_BIN" --host="${DOCKER_HOST}" "$@"
}

verify_rootless_daemon() {
  _options=$(rootless_docker info --format '{{.SecurityOptions}}' 2>&1) ||
    fail "the tendril rootless Docker daemon is unavailable at ${DOCKER_HOST}: ${_options}"
  case "$_options" in
    *rootless*) ;;
    *) fail "refusing lifecycle operation: tendril Docker is not rootless (SecurityOptions: ${_options})" ;;
  esac
}

require_stem_socket() {
  [ -S "${SOCKET_CHECK_PATH}" ] || fail "the governed Stem Unix socket is missing or not a socket: ${STEM_SOCKET}; start the configured Stem first (TCP is never selected)"
}

get_image_id() {
  _image_id=$(rootless_docker image inspect --format '{{.Id}}' "${IMAGE}" 2>/dev/null) ||
    fail "verified installed Greenhouse image is unavailable in tendril rootless Docker: ${IMAGE}"
  [ "$_image_id" = "${IMAGE_ID}" ] || fail "installed Greenhouse tag no longer identifies the verified release image (expected ${IMAGE_ID}, found $_image_id)"
  printf '%s\n' "${IMAGE_ID}"
}

get_container_image_id() {
  rootless_docker container inspect --format '{{.Image}}' "${CONTAINER}"
}

get_container_row() {
  rootless_docker container inspect --format '{{.State.Status}}|{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}|{{.Image}}' "${CONTAINER}"
}

container_present() {
  _names=$(rootless_docker container ls --all --filter "name=^/${CONTAINER}$" --format '{{.Names}}') ||
    fail 'could not query tendril rootless Docker for the Greenhouse container'
  [ "$_names" = "${CONTAINER}" ]
}

run_fixed_container() {
  rootless_docker run --pull=never --detach \
    --name "${CONTAINER}" \
    --restart unless-stopped \
    --publish 127.0.0.1:4173:8080 \
    --read-only \
    --tmpfs /tmp \
    --tmpfs /etc/nginx/conf.d:uid=101,gid=101,mode=0755 \
    --cap-drop ALL \
    --security-opt no-new-privileges:true \
    --health-cmd 'wget -q -O /dev/null http://127.0.0.1:8080/' \
    --health-interval 30s \
    --health-timeout 5s \
    --health-retries 3 \
    --mount type=bind,source=${TRANSPORT_DIR},target=${TRANSPORT_DIR},readonly \
    --env STEM_TRANSPORT=unix \
    --env STEM_SOCKET=${STEM_SOCKET} \
    "${IMAGE_ID}" >/dev/null || fail 'failed to create the fixed Greenhouse container'
}

remove_old_container() {
  rootless_docker container rm --force "${CONTAINER}" >/dev/null || fail 'failed to replace the existing Greenhouse container'
}

start_greenhouse() {
  require_stem_socket
  verify_rootless_daemon
  _desired_id=$(get_image_id)
  if container_present; then
    _current_id=$(get_container_image_id) || fail 'could not inspect the existing Greenhouse container'
    if [ "$_current_id" != "$_desired_id" ]; then
      remove_old_container
    else
      _row=$(get_container_row) || fail 'could not read the existing Greenhouse lifecycle state'
      _state=${_row%%|*}
      if [ "$_state" = running ]; then
        printf 'Greenhouse is already running at http://127.0.0.1:4173\n'
        return 0
      fi
      rootless_docker container start "${CONTAINER}" >/dev/null || fail 'failed to start the installed Greenhouse container'
      printf 'Greenhouse started at http://127.0.0.1:4173\n'
      return 0
    fi
  fi
  run_fixed_container
  printf 'Greenhouse started at http://127.0.0.1:4173\n'
}

restart_greenhouse() {
  require_stem_socket
  verify_rootless_daemon
  _desired_id=$(get_image_id)
  if container_present; then
    _current_id=$(get_container_image_id) || fail 'could not inspect the existing Greenhouse container'
    if [ "$_current_id" != "$_desired_id" ]; then
      remove_old_container
      run_fixed_container
    else
      rootless_docker container restart "${CONTAINER}" >/dev/null || fail 'failed to restart the installed Greenhouse container'
    fi
  else
    run_fixed_container
  fi
  printf 'Greenhouse restarted at http://127.0.0.1:4173\n'
}

stop_greenhouse() {
  verify_rootless_daemon
  if ! container_present; then
    printf 'Greenhouse is absent; Stem was not changed\n'
    return 0
  fi
  _row=$(get_container_row) || fail 'could not read the existing Greenhouse lifecycle state'
  _state=${_row%%|*}
  if [ "$_state" = running ] || [ "$_state" = paused ]; then
    rootless_docker container stop "${CONTAINER}" >/dev/null || fail 'failed to stop the Greenhouse container'
    printf 'Greenhouse stopped; Stem was not changed\n'
  else
    printf 'Greenhouse is already %s; Stem was not changed\n' "$_state"
  fi
}

status_greenhouse() {
  verify_rootless_daemon
  if ! container_present; then
    printf 'Greenhouse: absent\n'
    return 0
  fi
  _row=$(get_container_row) || fail 'could not read the Greenhouse lifecycle state'
  _state=${_row%%|*}
  _rest=${_row#*|}
  _health=${_rest%%|*}
  _image=${_rest#*|}
  printf 'Greenhouse: %s (health: %s; image: %s)\n' "$_state" "$_health" "$_image"
}

check_greenhouse() {
  require_stem_socket
  verify_rootless_daemon
  _desired_id=$(get_image_id)
  container_present || fail 'no installed Greenhouse container exists; run start after the Stem socket is ready'
  _current_id=$(get_container_image_id) || fail 'could not inspect the Greenhouse image identity'
  [ "$_current_id" = "$_desired_id" ] || fail 'Greenhouse container is not using the currently installed verified image; run restart to reconcile it'
  _row=$(get_container_row) || fail 'could not read the Greenhouse lifecycle state'
  _state=${_row%%|*}
  _rest=${_row#*|}
  _health=${_rest%%|*}
  [ "$_state" = running ] || fail "Greenhouse container is not running (state: ${_state})"
  [ "$_health" = healthy ] || fail "Greenhouse container is not healthy (health: ${_health}); no Botanist authority is acquired by check"
  printf 'Greenhouse lifecycle check passed: healthy on local Unix transport\n'
}

END_GREENHOUSE_LIFECYCLE
  cat >>"$wrapper_source" <<'END_GREENHOUSE_DISPATCH'
case "$verb" in
  address)
    printf 'http://127.0.0.1:4173\n'
    ;;
  start)
    start_greenhouse
    ;;
  stop)
    stop_greenhouse
    ;;
  restart)
    restart_greenhouse
    ;;
  status)
    status_greenhouse
    ;;
  check)
    check_greenhouse
    ;;
esac
END_GREENHOUSE_DISPATCH
  chmod 0755 "$wrapper_source" || die "failed to set the Greenhouse wrapper mode"
}

install_greenhouse_wrapper() {
  require_cmd install
  require_cmd mv
  wrapper_parent=${GREENHOUSE_WRAPPER%/*}
  wrapper_staged="${wrapper_parent}/.opentendril-greenhouse.new"
  for _dir in /usr /usr/local "$wrapper_parent"; do
    fs_is_dir "$_dir" || die "${_dir} is missing or is not a directory; cannot install ${GREENHOUSE_WRAPPER} safely"
    ! fs_is_symlink "$_dir" || die "${_dir} is a symlink; cannot install ${GREENHOUSE_WRAPPER} safely"
    [ "$(fs_owner "$_dir")" = root ] || die "${_dir} is not root-owned; cannot install ${GREENHOUSE_WRAPPER} safely"
    [ "$(fs_group "$_dir")" = root ] || die "${_dir} is not root-group-owned; cannot install ${GREENHOUSE_WRAPPER} safely"
    [ "$(fs_mode "$_dir")" = 755 ] || die "${_dir} must have mode 0755; cannot install ${GREENHOUSE_WRAPPER} safely"
  done
  if fs_exists "$GREENHOUSE_WRAPPER"; then
    ! fs_is_symlink "$GREENHOUSE_WRAPPER" || die "${GREENHOUSE_WRAPPER} is a symlink; refusing to replace it"
    fs_is_file "$GREENHOUSE_WRAPPER" || die "${GREENHOUSE_WRAPPER} is not a regular file; refusing to replace it"
    [ "$(fs_owner "$GREENHOUSE_WRAPPER")" = root ] || die "${GREENHOUSE_WRAPPER} is not root-owned; refusing to replace it"
    [ "$(fs_group "$GREENHOUSE_WRAPPER")" = root ] || die "${GREENHOUSE_WRAPPER} is not root-group-owned; refusing to replace it"
    [ "$(fs_mode "$GREENHOUSE_WRAPPER")" = 755 ] || die "${GREENHOUSE_WRAPPER} must have mode 0755; refusing to replace it"
  fi
  write_greenhouse_wrapper
  install -o root -g root -m 0755 "$wrapper_source" "$wrapper_staged" </dev/null || die "failed to stage ${GREENHOUSE_WRAPPER}"
  [ "$(fs_owner "$wrapper_staged")" = root ] &&
    [ "$(fs_group "$wrapper_staged")" = root ] &&
    [ "$(fs_mode "$wrapper_staged")" = 755 ] || die "staged ${GREENHOUSE_WRAPPER} is not root-owned mode 0755"
  mv -f "$wrapper_staged" "$GREENHOUSE_WRAPPER" || {
    rm -f "$wrapper_staged"
    die "failed to install ${GREENHOUSE_WRAPPER}"
  }
  ! fs_is_symlink "$GREENHOUSE_WRAPPER" && fs_is_file "$GREENHOUSE_WRAPPER" || die "installed ${GREENHOUSE_WRAPPER} is not a regular file"
  [ "$(fs_owner "$GREENHOUSE_WRAPPER")" = root ] &&
    [ "$(fs_group "$GREENHOUSE_WRAPPER")" = root ] &&
    [ "$(fs_mode "$GREENHOUSE_WRAPPER")" = 755 ] || die "installed ${GREENHOUSE_WRAPPER} is not root-owned mode 0755"
  printf 'PASS installed fixed Greenhouse lifecycle wrapper: %s\n' "$GREENHOUSE_WRAPPER"
}

# --- governed helpers -------------------------------------------------------

fs_exists() {
  stat "$1" >/dev/null 2>&1
}

fs_is_dir() {
  _kind=$(stat -c '%F' "$1" 2>/dev/null) || return 1
  [ "$_kind" = directory ]
}

fs_is_file() {
  _kind=$(stat -c '%F' "$1" 2>/dev/null) || return 1
  [ "$_kind" = "regular file" ]
}

fs_is_symlink() {
  _kind=$(stat -c '%F' "$1" 2>/dev/null) || return 1
  [ "$_kind" = "symbolic link" ]
}

fs_owner() {
  stat -c '%U' "$1" 2>/dev/null || return 1
}

fs_group() {
  stat -c '%G' "$1" 2>/dev/null || return 1
}

fs_mode() {
  stat -c '%a' "$1" 2>/dev/null || return 1
}

parse_passwd_line() {
  _pwline=$1
  IFS=: read -r pw_name pw_x pw_uid pw_gid pw_gecos pw_home pw_shell <<EOF
${_pwline}
EOF
}

passwd_entry() {
  getent passwd "$1" 2>/dev/null
}

shadow_hash() {
  _shline=$(getent shadow "$1" 2>/dev/null) || return 1
  IFS=: read -r _sh_name _sh_hash _rest <<EOF
${_shline}
EOF
  printf '%s' "$_sh_hash"
}

password_is_locked() {
  case "$1" in
    '!'*|'*') return 0 ;;
  esac
  return 1
}

parse_os_release() {
  os_id=
  os_version_id=
  os_version_codename=
  os_ubuntu_codename=
  os_release_text=$(cat /etc/os-release) || die "cannot read /etc/os-release"
  [ -n "$os_release_text" ] || die "/etc/os-release is empty"
  while IFS= read -r line || [ -n "$line" ]; do
    case "$line" in
      ID=*|VERSION_ID=*|VERSION_CODENAME=*|UBUNTU_CODENAME=*)
        _key=${line%%=*}
        _val=${line#*=}
        _val=${_val#\"}
        _val=${_val%\"}
        _val=${_val#\'}
        _val=${_val%\'}
        case "$_key" in
          ID) os_id=$_val ;;
          VERSION_ID) os_version_id=$_val ;;
          VERSION_CODENAME) os_version_codename=$_val ;;
          UBUNTU_CODENAME) os_ubuntu_codename=$_val ;;
        esac
        ;;
    esac
  done <<EOF
${os_release_text}
EOF
  [ -n "$os_id" ] || die "/etc/os-release does not contain ID"
  [ -n "$os_version_id" ] || die "/etc/os-release does not contain VERSION_ID"
}

pkg_installed() {
  _st=$(dpkg-query -W -f='${Status}' "$1" 2>/dev/null) || return 1
  case "$_st" in
    *"install ok installed"*) return 0 ;;
  esac
  return 1
}

unit_is_active() {
  systemctl is-active "$1" </dev/null >/dev/null 2>&1
}

unit_is_enabled() {
  _en=$(systemctl is-enabled "$1" </dev/null 2>/dev/null) || return 1
  case "$_en" in
    enabled|enabled-runtime) return 0 ;;
  esac
  return 1
}

unit_is_masked() {
  _en=$(systemctl is-enabled "$1" </dev/null 2>/dev/null) || true
  [ "$_en" = masked ]
}

mask_rootful_docker() {
  require_cmd systemctl
  systemctl mask docker.service docker.socket </dev/null || die "failed to mask rootful Docker units (docker.service, docker.socket); refusing to install Docker Engine packages"
  docker_units_guarded=1
  if ! unit_is_masked docker.service; then
    die "docker.service is not masked; refusing to install Docker Engine packages"
  fi
  if ! unit_is_masked docker.socket; then
    die "docker.socket is not masked; refusing to install Docker Engine packages"
  fi
}

rootful_cli_usable() {
  command -v docker >/dev/null 2>&1 || return 1
  _opts=$(DOCKER_HOST= docker info --format '{{.SecurityOptions}}' </dev/null 2>/dev/null) || return 1
  case "$_opts" in
    *rootless*) return 1 ;;
  esac
  return 0
}

docker_engine_stack_installed() {
  pkg_installed docker-ce || return 1
  pkg_installed docker-ce-cli || return 1
  pkg_installed containerd.io || return 1
  pkg_installed docker-ce-rootless-extras || return 1
}

classify_docker() {
  docker_class=absent
  if pkg_installed docker.io; then
    docker_class=unsafe
    docker_reason="package docker.io is installed. Ubuntu docker.io starts a rootful daemon and does not ship dockerd-rootless-setuptool.sh. Governed installation will not remove or replace it. Use a clean Ubuntu 24.04 LTS or Ubuntu 26.04 LTS host."
    return 0
  fi
  if unit_is_active docker.service; then
    docker_class=unsafe
    docker_reason="system docker.service is active (rootful). Governed installation will not disable, remove, or repurpose a foreign rootful Docker daemon."
    return 0
  fi
  if unit_is_active docker.socket; then
    docker_class=unsafe
    docker_reason="system docker.socket is active (rootful). Governed installation will not disable, remove, or repurpose a foreign rootful Docker socket."
    return 0
  fi
  if unit_is_enabled docker.service || unit_is_enabled docker.socket; then
    docker_class=unsafe
    docker_reason="system docker.service or docker.socket is enabled. That is a rootful boot path. Governed installation will not disable or repurpose it."
    return 0
  fi
  if rootful_cli_usable; then
    docker_class=unsafe
    docker_reason="a usable rootful Docker daemon answered docker info. Governed installation will not take over a foreign rootful Docker posture."
    return 0
  fi
  if docker_engine_stack_installed; then
    docker_class=compatible
    docker_reason="Docker Engine packages are present and the system rootful daemon is not active; this is installer-compatible package state."
    return 0
  fi
  if pkg_installed docker-ce || pkg_installed docker-ce-cli || pkg_installed containerd.io || pkg_installed docker-ce-rootless-extras; then
    docker_class=unsafe
    docker_reason="a partial Docker Engine package set is present without the required rootless extras stack, and the state cannot be classified as a clean host. Refusing to guess."
    return 0
  fi
  docker_class=absent
  docker_reason="no Docker Engine or docker.io installation detected"
}

require_ordinary_name() {
  _n=$1
  _what=$2
  case "$_n" in
    ''|*[!a-zA-Z0-9._-]*)
      die "invalid ${_what} name: ${_n}"
      ;;
  esac
}

resolve_pollinator() {
  if [ -z "$pollinator_user" ]; then
    if [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != root ]; then
      pollinator_user=$SUDO_USER
    else
      die "governed installation requires --pollinator-user <account>. Direct root execution cannot identify the Pollinator-hosting account. SUDO_USER is accepted only when it names a non-root ordinary account."
    fi
  fi
  require_ordinary_name "$pollinator_user" "Pollinator-hosting account"
  if [ "$pollinator_user" = root ]; then
    die "Pollinator-hosting account cannot be root"
  fi
  if [ "$pollinator_user" = "$STEM_USER" ]; then
    die "Pollinator-hosting account cannot be ${STEM_USER} (the Stem principal)"
  fi
  _pw=$(passwd_entry "$pollinator_user") || die "Pollinator-hosting account '${pollinator_user}' does not exist"
  parse_passwd_line "$_pw"
  pollinator_uid=$pw_uid
  pollinator_gid=$pw_gid
  pollinator_home=$pw_home
  case "$pollinator_uid" in
    ''|*[!0-9]*) die "Pollinator-hosting account '${pollinator_user}' has an unusable uid" ;;
  esac
  if [ "$pollinator_uid" -eq 0 ]; then
    die "Pollinator-hosting account cannot be uid 0"
  fi
  if [ "$pollinator_uid" -lt 1000 ]; then
    die "Pollinator-hosting account '${pollinator_user}' is a system account (uid ${pollinator_uid}); an ordinary login account is required"
  fi
  [ -n "$pollinator_home" ] || die "Pollinator-hosting account '${pollinator_user}' has no home directory"
  fs_is_dir "$pollinator_home" || die "Pollinator home ${pollinator_home} is missing"
}

subid_has_user() {
  _file=$1
  _user=$2
  _found=0
  while IFS=: read -r _n _rest || [ -n "${_n:-}" ]; do
    if [ "$_n" = "$_user" ]; then
      _found=1
    fi
    _n=
  done <<EOF
$(cat "$_file")
EOF
  [ "$_found" -eq 1 ]
}

ensure_tendril_principal() {
  _pw=$(passwd_entry "$STEM_USER" || true)
  if [ -n "$_pw" ]; then
    parse_passwd_line "$_pw"
    if [ "$pw_home" != "$STEM_HOME" ]; then
      die "existing ${STEM_USER} account has home ${pw_home}, expected ${STEM_HOME}; refusing to rewrite it"
    fi
    case "$pw_uid" in
      ''|*[!0-9]*) die "existing ${STEM_USER} account has an unusable uid" ;;
    esac
    if [ "$pw_uid" -lt 1000 ]; then
      die "existing ${STEM_USER} account has uid ${pw_uid} (system account); refusing to rewrite it"
    fi
    _hash=$(shadow_hash "$STEM_USER") || die "cannot read the ${STEM_USER} shadow entry"
    if ! password_is_locked "$_hash"; then
      die "existing ${STEM_USER} account has an interactive password; refusing to rewrite it"
    fi
    fs_is_dir "$STEM_HOME" || die "existing ${STEM_USER} account is missing home ${STEM_HOME}; refusing to create it by rewriting the account"
    _owner=$(fs_owner "$STEM_HOME") || die "cannot determine owner of ${STEM_HOME}"
    if [ "$_owner" != "$STEM_USER" ]; then
      die "existing ${STEM_HOME} is owned by ${_owner}, expected ${STEM_USER}; refusing to take ownership"
    fi
    tendril_uid=$pw_uid
  else
    require_cmd adduser
    adduser --disabled-password --gecos "OpenTendril Stem" "$STEM_USER" </dev/null || die "failed to create the ${STEM_USER} account"
    _pw=$(passwd_entry "$STEM_USER") || die "adduser did not create ${STEM_USER}"
    parse_passwd_line "$_pw"
    if [ "$pw_home" != "$STEM_HOME" ]; then
      die "created ${STEM_USER} account has home ${pw_home}, expected ${STEM_HOME}"
    fi
    if [ "$pw_uid" -lt 1000 ]; then
      die "created ${STEM_USER} account has uid ${pw_uid}; an ordinary login uid (>= 1000) is required"
    fi
    tendril_uid=$pw_uid
    fs_is_dir "$STEM_HOME" || die "created ${STEM_USER} account is missing home ${STEM_HOME}"
  fi
  chmod 0750 "$STEM_HOME" || die "failed to chmod ${STEM_HOME}"
  _groups=$(id -Gn "$pollinator_user") || die "cannot read groups for ${pollinator_user}"
  for _g in $_groups; do
    if [ "$_g" = "$STEM_USER" ]; then
      die "Pollinator-hosting account ${pollinator_user} is in group ${STEM_USER}, so it can write the Stem resolution path. Remove that group membership."
    fi
  done
  require_cmd usermod
  if ! subid_has_user /etc/subuid "$STEM_USER" || ! subid_has_user /etc/subgid "$STEM_USER"; then
    usermod --add-subuids 165536-231071 --add-subgids 165536-231071 "$STEM_USER" </dev/null || die "failed to add subordinate uid/gid ranges for ${STEM_USER}"
  fi
  if ! subid_has_user /etc/subuid "$STEM_USER" || ! subid_has_user /etc/subgid "$STEM_USER"; then
    die "${STEM_USER} still has no subordinate uid/gid ranges after usermod"
  fi
  require_cmd loginctl
  loginctl enable-linger "$STEM_USER" </dev/null || die "failed to enable linger for ${STEM_USER}"
}

apt_lock_contention() {
  grep -Eq \
    'Could not get lock .*lock.*(held by process|another process using it|Resource temporarily unavailable)|Unable to acquire .*lock.*(held by process|another process using it|Resource temporarily unavailable)|Unable to lock the administration directory.*(held by process|another process using it|Resource temporarily unavailable)' \
    "$1"
}

apt_run() {
  _apt_failure=$1
  _apt_action=$2
  _apt_revalidate_docker=$3
  shift 3
  require_cmd cat
  require_cmd grep
  _apt_error_path="${workdir}/apt-error"
  _apt_retry=0
  while :; do
    : >"${_apt_error_path}" || die "cannot create temporary APT error output"
    if LC_ALL=C DEBIAN_FRONTEND=noninteractive apt-get "$@" -o DPkg::Lock::Timeout=0 </dev/null 2>"${_apt_error_path}"; then
      cat "${_apt_error_path}" >&2
      return 0
    fi
    cat "${_apt_error_path}" >&2
    if ! apt_lock_contention "${_apt_error_path}"; then
      die "${_apt_failure}"
    fi
    if [ "${_apt_retry}" -ge "${APT_LOCK_MAX_RETRIES}" ]; then
      die "${_apt_failure}; package manager remained busy with another operation after waiting ${APT_LOCK_MAX_WAIT_SECONDS} seconds. Wait for it to finish, then rerun the governed installer"
    fi
    _apt_retry=$((_apt_retry + 1))
    require_cmd sleep
    printf 'install.sh: another package-manager operation is active; waiting before retrying apt-get %s (%s/%s)\n' \
      "${_apt_action}" "${_apt_retry}" "${APT_LOCK_MAX_RETRIES}" >&2
    sleep "${APT_LOCK_RETRY_DELAY_SECONDS}" || die "failed while waiting for the package manager lock"
    if [ "${_apt_revalidate_docker}" -eq 1 ]; then
      refuse_unsafe_docker
    fi
  done
}

refuse_unsafe_docker() {
  classify_docker
  if [ "$docker_class" = unsafe ]; then
    die "$docker_reason"
  fi
}

apt_install() {
  apt_run "apt-get install failed: $*" "install" 0 install -y "$@"
}

install_prereq_packages() {
  require_cmd apt-get
  apt_run "apt-get update failed" "update" 0 update
  apt_install ca-certificates curl git uidmap slirp4netns dbus-user-session kmod iptables
  require_cmd curl
  require_cmd modprobe
  require_cmd iptables
}

# Rootless Docker's setup tool requires nf_tables unless iptables --version
# reports the legacy backend, in which case it requires ip_tables.
select_rootless_netfilter_module() {
  require_cmd iptables
  _ipt_ver=$(iptables --version </dev/null 2>/dev/null) || die "cannot read iptables --version; refusing to guess the rootless Docker netfilter module"
  [ -n "$_ipt_ver" ] || die "iptables --version produced no output; refusing to guess the rootless Docker netfilter module"
  netfilter_module=nf_tables
  case "$_ipt_ver" in
    *legacy*) netfilter_module=ip_tables ;;
  esac
}

kernel_module_is_present() {
  _km=$1
  [ -n "$_km" ] || return 1
  _proc_mods=$(cat /proc/modules 2>/dev/null) || _proc_mods=
  if [ -n "$_proc_mods" ]; then
    while IFS= read -r _kmline || [ -n "${_kmline:-}" ]; do
      _kmname=${_kmline%% *}
      if [ "$_kmname" = "$_km" ]; then
        return 0
      fi
      _kmline=
    done <<EOF
${_proc_mods}
EOF
  fi
  if fs_exists "/sys/module/${_km}"; then
    return 0
  fi
  _krel=$(uname -r 2>/dev/null) || _krel=
  if [ -n "$_krel" ]; then
    _builtin_text=$(cat "/lib/modules/${_krel}/modules.builtin" 2>/dev/null) || _builtin_text=
    if [ -n "$_builtin_text" ]; then
      _kmsuffix="/${_km}.ko"
      while IFS= read -r _bline || [ -n "${_bline:-}" ]; do
        case "$_bline" in
          *"${_kmsuffix}")
            return 0
            ;;
        esac
        _bline=
      done <<EOF
${_builtin_text}
EOF
    fi
  fi
  return 1
}

ensure_rootless_netfilter() {
  require_cmd cat
  require_cmd uname
  require_cmd modprobe
  select_rootless_netfilter_module
  case "$netfilter_module" in
    nf_tables|ip_tables) ;;
    *)
      die "internal error: unexpected netfilter module ${netfilter_module}"
      ;;
  esac
  if kernel_module_is_present "$netfilter_module"; then
    return 0
  fi
  if ! modprobe "$netfilter_module" </dev/null; then
    die "failed to load kernel module ${netfilter_module} required for rootless Docker. Governed installation will not skip iptables checks or continue without it."
  fi
  if ! kernel_module_is_present "$netfilter_module"; then
    die "modprobe ${netfilter_module} returned success but the module is not loaded or built-in; refusing to continue"
  fi
}

install_docker_engine() {
  require_cmd apt-get
  require_cmd systemctl
  refuse_unsafe_docker
  mask_rootful_docker
  install -m 0755 -d /etc/apt/keyrings </dev/null || die "failed to create /etc/apt/keyrings"
  download_docker_gpg "${workdir}/docker.asc"
  install -m 0644 "${workdir}/docker.asc" /etc/apt/keyrings/docker.asc </dev/null || die "failed to install the Docker repository key"
  chmod a+r /etc/apt/keyrings/docker.asc || die "failed to chmod /etc/apt/keyrings/docker.asc"
  _arch=$(dpkg --print-architecture) || die "dpkg --print-architecture failed"
  case "$governed_docker_suite" in
    noble|resolute) ;;
    *)
      die "internal error: Docker apt suite was not resolved from the Ubuntu release map"
      ;;
  esac
  cat >"${workdir}/docker.sources" <<EOF
Types: deb
URIs: https://download.docker.com/linux/ubuntu
Suites: ${governed_docker_suite}
Components: stable
Architectures: ${_arch}
Signed-By: /etc/apt/keyrings/docker.asc
EOF
  install -m 0644 "${workdir}/docker.sources" /etc/apt/sources.list.d/docker.sources </dev/null || die "failed to install the Docker apt source"
  apt_run "apt-get update failed after adding the Docker repository" "update" 0 update
  refuse_unsafe_docker
  apt_run "apt-get install failed: docker-ce docker-ce-cli containerd.io docker-ce-rootless-extras" \
    "install" 1 install -y docker-ce docker-ce-cli containerd.io docker-ce-rootless-extras
  systemctl disable --now docker.service docker.socket </dev/null || true
  if unit_is_active docker.service || unit_is_active docker.socket; then
    systemctl disable --now docker.service docker.socket </dev/null || true
    die "Docker Engine installation left a rootful docker.service or docker.socket active"
  fi
}

ensure_user_runtime() {
  if ! fs_exists "/run/user/${tendril_uid}"; then
    systemctl start "user@${tendril_uid}.service" </dev/null || true
  fi
  if ! fs_exists "/run/user/${tendril_uid}"; then
    install -d -o "$STEM_USER" -g "$STEM_USER" -m 0700 "/run/user/${tendril_uid}" </dev/null || die "failed to create /run/user/${tendril_uid} for the ${STEM_USER} rootless daemon"
  fi
}

tendril_docker_opts() {
  tendril_docker info --format '{{.SecurityOptions}}'
}

establish_rootless_docker() {
  command -v dockerd-rootless-setuptool.sh >/dev/null 2>&1 || die "dockerd-rootless-setuptool.sh is missing; Docker Engine docker-ce-rootless-extras is required"
  ensure_user_runtime
  if ! sudo -u "$STEM_USER" -H \
    XDG_RUNTIME_DIR="/run/user/${tendril_uid}" \
    dockerd-rootless-setuptool.sh install </dev/null; then
    systemctl disable --now docker.service docker.socket </dev/null || true
    die "dockerd-rootless-setuptool.sh install failed"
  fi
  if ! sudo -u "$STEM_USER" -H \
    XDG_RUNTIME_DIR="/run/user/${tendril_uid}" \
    systemctl --user enable --now docker </dev/null; then
    systemctl disable --now docker.service docker.socket </dev/null || true
    die "failed to enable the ${STEM_USER} rootless Docker user unit"
  fi
  if unit_is_active docker.service || unit_is_active docker.socket; then
    systemctl disable --now docker.service docker.socket </dev/null || true
    die "rootful Docker became active while establishing the rootless daemon"
  fi
  _opts=$(tendril_docker_opts) || {
    systemctl disable --now docker.service docker.socket </dev/null || true
    die "failed to query the ${STEM_USER} Docker daemon after rootless setup"
  }
  case "$_opts" in
    *rootless*) ;;
    *)
      systemctl disable --now docker.service docker.socket </dev/null || true
      die "tendril Docker daemon is not rootless (SecurityOptions: ${_opts})"
      ;;
  esac
}

install_governed_binaries() {
  _pollinator_tendril="${pollinator_home}/.local/bin/tendril"
  if fs_exists "$_pollinator_tendril"; then
    die "refusing to proceed: ${_pollinator_tendril} already exists. Governed mode will not place the full tendril executable on the Pollinator account, and will not delete the existing file."
  fi
  install -d -o "$STEM_USER" -g "$STEM_USER" -m 0750 "${STEM_HOME}/.local" </dev/null || die "failed to create ${STEM_HOME}/.local"
  install -d -o "$STEM_USER" -g "$STEM_USER" -m 0750 "${STEM_HOME}/.local/bin" </dev/null || die "failed to create ${STEM_HOME}/.local/bin"
  install -o "$STEM_USER" -g "$STEM_USER" -m 0750 "${workdir}/tendril" "$STEM_BIN" </dev/null || die "failed to install ${STEM_BIN}"
  _pgrp=$(id -gn "$pollinator_user") || _pgrp=$pollinator_user
  install -d -o "$pollinator_user" -g "$_pgrp" -m 0755 "${pollinator_home}/.local" </dev/null || die "failed to create ${pollinator_home}/.local"
  install -d -o "$pollinator_user" -g "$_pgrp" -m 0755 "${pollinator_home}/.local/bin" </dev/null || die "failed to create ${pollinator_home}/.local/bin"
  install -o "$pollinator_user" -g "$_pgrp" -m 0755 "${workdir}/tendril-mcp" "${pollinator_home}/.local/bin/tendril-mcp" </dev/null || die "failed to install tendril-mcp"
  if fs_exists "$_pollinator_tendril"; then
    die "governed installation placed tendril on the Pollinator account; refusing to continue"
  fi
}

ensure_control_plane() {
  if fs_exists "${STEM_HOME}/.tendril"; then
    fs_is_dir "${STEM_HOME}/.tendril" || die "${STEM_HOME}/.tendril exists and is not a directory; refusing to replace it"
    _owner=$(fs_owner "${STEM_HOME}/.tendril") || die "cannot determine owner of ${STEM_HOME}/.tendril"
    [ "$_owner" = "$STEM_USER" ] || die "${STEM_HOME}/.tendril is owned by ${_owner}, expected ${STEM_USER}; refusing to take ownership"
  else
    install -d -o "$STEM_USER" -g "$STEM_USER" -m 0700 "${STEM_HOME}/.tendril" </dev/null || die "failed to create ${STEM_HOME}/.tendril"
  fi
  for _sub in substrates workspaces run-workspaces; do
    _d="${STEM_HOME}/.tendril/${_sub}"
    if fs_exists "$_d"; then
      fs_is_dir "$_d" || die "${_d} exists and is not a directory; refusing to replace it"
    else
      install -d -o "$STEM_USER" -g "$STEM_USER" -m 0700 "$_d" </dev/null || die "failed to create ${_d}"
    fi
  done
  if fs_exists "${STEM_HOME}/.env"; then
    _owner=$(fs_owner "${STEM_HOME}/.env") || die "cannot determine owner of ${STEM_HOME}/.env"
    [ "$_owner" = "$STEM_USER" ] || die "${STEM_HOME}/.env is owned by ${_owner}, expected ${STEM_USER}; refusing to replace it"
  else
    : >"${workdir}/empty.env"
    install -o "$STEM_USER" -g "$STEM_USER" -m 0600 "${workdir}/empty.env" "${STEM_HOME}/.env" </dev/null || die "failed to create ${STEM_HOME}/.env"
  fi
}

install_tendril_unit() {
  if fs_exists "$LEGACY_UNIT_PATH"; then
    die "cannot install: ${LEGACY_UNIT_PATH} already exists. Use --governed-upgrade to reconcile an existing installation."
  fi
  mkdir -p "/usr/local/lib/systemd/system"
  render_release_tendril_unit "${workdir}/tendril.service" 18881
  install -m 0644 "${workdir}/tendril.service" "$UNIT_PATH" </dev/null || die "failed to install ${UNIT_PATH}"
  systemctl daemon-reload </dev/null || die "systemctl daemon-reload failed"
}

nopasswd_runas_is_privileged() {
  _runas=$1
  _runas_user=${_runas%%:*}
  while :; do
    case "$_runas_user" in
      ' '*) _runas_user=${_runas_user# } ;;
      *) break ;;
    esac
  done
  while :; do
    case "$_runas_user" in
      *' ') _runas_user=${_runas_user% } ;;
      *) break ;;
    esac
  done
  _runas_user=$(printf '%s' "$_runas_user" | tr 'A-Z' 'a-z')
  case "$_runas_user" in
    ''|all|root|"$STEM_USER"|*','*|*'%'*|*'/'*|*'!'*)
      return 0
      ;;
  esac
  return 1
}

sudo_listing_has_passwordless_privilege() {
  _listing=$1
  while IFS= read -r _line || [ -n "$_line" ]; do
    case "$_line" in
      *NOPASSWD*)
        case "$_line" in
          *'('*)
            _after=${_line#*(}
            _runas=${_after%%)*}
            if nopasswd_runas_is_privileged "$_runas"; then
              return 0
            fi
            ;;
          *)
            return 0
            ;;
        esac
        ;;
    esac
  done <<EOF
${_listing}
EOF
  return 1
}

observe_pollinator_privilege() {
  require_cmd sudo
  _listing_status=0
  _listing=$(sudo -l -U "$pollinator_user" </dev/null 2>&1) || _listing_status=$?
  if [ "$_listing_status" -ne 0 ]; then
    case "$_listing" in
      *'not allowed to run sudo'*)
        ;;
      *)
        return 1
        ;;
    esac
  fi
  sudo_posture_weak=0
  if sudo_listing_has_passwordless_privilege "$_listing"; then
    sudo_posture_weak=1
  fi
  if sudo -u "$pollinator_user" sudo -n -u "$STEM_USER" true </dev/null 2>/dev/null; then
    sudo_posture_weak=1
  fi
  if [ "$sudo_posture_weak" -eq 1 ]; then
    printf '\n'
    printf 'Boundary warning: passwordless or cached sudo escalation was detected for Pollinator-hosting account %s.\n' "$pollinator_user"
    printf 'This administrator-owned host policy was not changed by OpenTendril. Review it with tendril hardiness.\n'
    printf '\n'
  fi
  return 0
}

enforce_p2() {
  observe_pollinator_privilege || die "failed to read sudo policy for ${pollinator_user}; refusing to classify the P2 posture"
}

print_governed_success() {
  printf '\n'
  printf 'Posture:     GOVERNED\n'
  printf 'Platform:    Ubuntu %s LTS (%s) linux/amd64 (systemd, rootless Docker)\n' "$os_version_id" "$governed_docker_suite"
  printf 'Stem:        %s\n' "$STEM_USER"
  printf 'Pollinator:  %s\n' "$pollinator_user"
  printf 'Protected:   %s\n' "$STEM_BIN"
  printf 'MCP client:  %s/.local/bin/tendril-mcp\n' "$pollinator_home"
  printf 'Versions:    %s; %s\n' "$staged_tendril_version" "$staged_mcp_version"
  printf 'Rootless:    verified (docker info SecurityOptions contains rootless)\n'
  printf 'systemd:     %s installed; not enabled; not started\n' "$UNIT_PATH"
  printf 'Greenhouse:  optional image %s installed; wrapper %s\n' "$expected_image" "$GREENHOUSE_WRAPPER"
  printf '             not started; use explicit administrator invocation after Stem configuration\n'
  printf '\n'
  printf 'Interactive login as %s is not required.\n' "$STEM_USER"
  printf 'This installer did not run tendril init and did not start the Stem.\n'
  printf 'It did not create provider credentials, Pollinator credentials, grants, or Substrates.\n'
  printf '\n'
  printf 'Next, complete configuration as the Stem from %s:\n' "$STEM_HOME"
  printf '\n'
  printf "  sudo -u %s -H bash -lc 'cd %s && export DOCKER_HOST=unix:///run/user/%s/docker.sock && %s init'\n" \
    "$STEM_USER" "$STEM_HOME" "$tendril_uid" "$STEM_BIN"
  printf '\n'
  printf "  sudo -u %s -H bash -lc 'cd %s && %s hardiness'\n" \
    "$STEM_USER" "$STEM_HOME" "$STEM_BIN"
  printf '\n'
  printf 'Then follow Stage 5 (Git connection) and Stage 6 (Pollinator credentials):\n'
  printf '  https://github.com/opentendril/opentendril/blob/main/docs/GUIDE-INSTALL.md\n'
  printf '\n'
  printf 'When configuration is complete, start the Stem:\n'
  printf '\n'
  printf '  systemctl enable --now tendril\n'
}

require_governed_root() {
  _op=$1
  require_cmd id
  _uid=$(id -u) || die "id -u failed"
  if [ "$_uid" != 0 ]; then
    die "${_op} requires root (effective uid 0). Re-run as root, for example: sudo sh install.sh --governed --pollinator-user <account>"
  fi
}

require_governed_fresh_platform() {
  require_governed_root "governed installation"
  detect_platform
  if [ "$os" != linux ]; then
    die "governed installation requires Linux; ${raw_os} is not an admitted governed platform (Ubuntu 24.04 LTS or Ubuntu 26.04 LTS, linux/amd64)"
  fi
  if [ "$wsl" -eq 1 ]; then
    die "governed installation does not support WSL. The admitted governed platform is Ubuntu 24.04 LTS or Ubuntu 26.04 LTS, linux/amd64, with systemd and rootless Docker."
  fi
  if [ "$arch" != amd64 ]; then
    die "governed installation requires linux/amd64; linux/${arch} is not admitted"
  fi
  parse_os_release
  if [ "$os_id" != ubuntu ]; then
    die "governed installation requires Ubuntu; /etc/os-release ID=${os_id} is not admitted (Ubuntu 24.04 LTS or Ubuntu 26.04 LTS)"
  fi
  resolve_governed_fresh_suite
}

resolve_governed_fresh_suite() {
  case "$os_version_id" in
    24.04) governed_docker_suite=noble ;;
    26.04) governed_docker_suite=resolute ;;
    *)
      die "governed installation requires Ubuntu 24.04 LTS or Ubuntu 26.04 LTS; VERSION_ID=${os_version_id} is not admitted"
      ;;
  esac
  if [ -n "$os_version_codename" ] && [ -n "$os_ubuntu_codename" ] && [ "$os_version_codename" != "$os_ubuntu_codename" ]; then
    die "governed installation requires VERSION_CODENAME and UBUNTU_CODENAME to agree for Ubuntu ${os_version_id}; VERSION_CODENAME=${os_version_codename} and UBUNTU_CODENAME=${os_ubuntu_codename} disagree"
  fi
  if [ -z "$os_version_codename" ] && [ -z "$os_ubuntu_codename" ]; then
    die "governed installation requires VERSION_CODENAME or UBUNTU_CODENAME ${governed_docker_suite} for Ubuntu ${os_version_id}; neither codename is present"
  fi
  if [ -n "$os_version_codename" ] && [ "$os_version_codename" != "$governed_docker_suite" ]; then
    die "governed installation requires Ubuntu ${os_version_id} codename ${governed_docker_suite}; VERSION_CODENAME=${os_version_codename} does not match"
  fi
  if [ -n "$os_ubuntu_codename" ] && [ "$os_ubuntu_codename" != "$governed_docker_suite" ]; then
    die "governed installation requires Ubuntu ${os_version_id} codename ${governed_docker_suite}; UBUNTU_CODENAME=${os_ubuntu_codename} does not match"
  fi
}

require_governed_upgrade_platform() {
  require_governed_root "governed upgrade"
  detect_platform
  if [ "$os" != linux ]; then
    die "governed upgrade requires Linux; ${raw_os} is not a governed-upgrade host"
  fi
  if [ "$wsl" -eq 1 ]; then
    die "governed upgrade does not support WSL"
  fi
  if [ "$arch" != amd64 ]; then
    die "governed upgrade requires linux/amd64; linux/${arch} is not a governed-upgrade host"
  fi
  parse_os_release
  if [ "$os_id" != ubuntu ]; then
    die "governed upgrade requires Ubuntu; /etc/os-release ID=${os_id} is not a governed-upgrade host"
  fi
}

posture_file_class() {
  posture_class=absent
  if ! fs_exists "$POSTURE_FILE"; then
    return 0
  fi
  if ! fs_is_file "$POSTURE_FILE"; then
    posture_class=ambiguous
    return 0
  fi
  _raw=$(cat "$POSTURE_FILE") || {
    posture_class=ambiguous
    return 0
  }
  while :; do
    case "$_raw" in
      *"$(printf '\r')") _raw=${_raw%"$(printf '\r')"} ;;
      *) break ;;
    esac
  done
  case "$_raw" in
    "$POSTURE_REMOTE") posture_class=$POSTURE_REMOTE ;;
    "$POSTURE_FULL") posture_class=$POSTURE_FULL ;;
    *) posture_class=ambiguous ;;
  esac
}

unit_contains() {
  _needle=$1
  for _unit_path in "$UNIT_PATH" "$LEGACY_UNIT_PATH"; do
    if fs_exists "$_unit_path" && fs_is_file "$_unit_path"; then
      _unit_body=$(cat "$_unit_path") || return 1
      case "$_unit_body" in
        *"$_needle"*) return 0 ;;
      esac
    fi
  done
  return 1
}

refuse_full_posture_change() {
  posture_file_class
  if [ "$posture_class" = ambiguous ]; then
    die "deployment posture is ambiguous. Refusing to continue before changing host state."
  fi
  if [ "$posture_class" = "$POSTURE_REMOTE" ] || unit_contains "${POSTURE_ENV}=${POSTURE_REMOTE}"; then
    die "this host records the remote-git deployment posture. Refusing to change it into the full governed posture. Use --governed-remote-git-upgrade."
  fi
}

refuse_remote_fresh_conflict() {
  posture_file_class
  if [ "$posture_class" = ambiguous ]; then
    die "deployment posture is ambiguous. Refusing to install remote-git before changing host state."
  fi
  if [ "$posture_class" = "$POSTURE_REMOTE" ] || unit_contains "${POSTURE_ENV}=${POSTURE_REMOTE}"; then
    die "remote-git is already installed. Use --governed-remote-git-upgrade."
  fi
  if [ "$posture_class" = "$POSTURE_FULL" ] || unit_contains "DOCKER_HOST"; then
    die "this host records the full governed posture. Refusing to change it into remote-git."
  fi
  if fs_exists "$UNIT_PATH" || fs_exists "$LEGACY_UNIT_PATH"; then
    die "an existing Stem unit is not a remote-git unit. Refusing to change posture."
  fi
}

require_remote_git_upgrade_posture() {
  posture_file_class
  if [ "$posture_class" != "$POSTURE_REMOTE" ]; then
    die "cannot upgrade remote-git: deployment posture is ${posture_class}. Refusing to change posture."
  fi
  if fs_exists "$LEGACY_UNIT_PATH"; then
    die "cannot upgrade remote-git: ${LEGACY_UNIT_PATH} is present. Refusing to change posture."
  fi
  if ! fs_exists "$UNIT_PATH" || ! fs_is_file "$UNIT_PATH"; then
    die "cannot upgrade remote-git: ${UNIT_PATH} is missing. Refusing to change posture."
  fi
  if ! unit_contains "${POSTURE_ENV}=${POSTURE_REMOTE}"; then
    die "cannot upgrade remote-git: ${UNIT_PATH} is not the remote-git unit. Refusing to change posture."
  fi
  if unit_contains "DOCKER_HOST"; then
    die "cannot upgrade remote-git: the installed unit contains DOCKER_HOST. Refusing to change posture."
  fi
}

require_remote_git_platform() {
  require_governed_root "remote-git installation"
  detect_platform
  if [ "$os" != linux ]; then
    die "remote-git installation requires Linux; ${raw_os} is not an admitted platform (Ubuntu 24.04 LTS or Ubuntu 26.04 LTS, linux/amd64)"
  fi
  if [ "$wsl" -eq 1 ]; then
    die "remote-git installation does not support WSL. The admitted platform is Ubuntu 24.04 LTS or Ubuntu 26.04 LTS, linux/amd64, with systemd."
  fi
  if [ "$arch" != amd64 ]; then
    die "remote-git installation requires linux/amd64; linux/${arch} is not admitted"
  fi
  parse_os_release
  if [ "$os_id" != ubuntu ]; then
    die "remote-git installation requires Ubuntu; /etc/os-release ID=${os_id} is not admitted (Ubuntu 24.04 LTS or Ubuntu 26.04 LTS)"
  fi
  resolve_governed_fresh_suite
}

ensure_remote_stem_principal() {
  _pw=$(passwd_entry "$STEM_USER" || true)
  if [ -n "$_pw" ]; then
    parse_passwd_line "$_pw"
    if [ "$pw_home" != "$STEM_HOME" ]; then
      die "existing ${STEM_USER} account has home ${pw_home}, expected ${STEM_HOME}; refusing to rewrite it"
    fi
    case "$pw_uid" in
      ''|*[!0-9]*) die "existing ${STEM_USER} account has an unusable uid" ;;
    esac
    if [ "$pw_uid" -lt 1000 ]; then
      die "existing ${STEM_USER} account has uid ${pw_uid} (system account); refusing to rewrite it"
    fi
    _hash=$(shadow_hash "$STEM_USER") || die "cannot read the ${STEM_USER} shadow entry"
    if ! password_is_locked "$_hash"; then
      die "existing ${STEM_USER} account has an interactive password; refusing to rewrite it"
    fi
    fs_is_dir "$STEM_HOME" || die "existing ${STEM_USER} account is missing home ${STEM_HOME}; refusing to create it by rewriting the account"
    _owner=$(fs_owner "$STEM_HOME") || die "cannot determine owner of ${STEM_HOME}"
    if [ "$_owner" != "$STEM_USER" ]; then
      die "existing ${STEM_HOME} is owned by ${_owner}, expected ${STEM_USER}; refusing to take ownership"
    fi
    tendril_uid=$pw_uid
  else
    require_cmd adduser
    adduser --disabled-password --gecos "OpenTendril Stem" "$STEM_USER" </dev/null || die "failed to create the ${STEM_USER} account"
    _pw=$(passwd_entry "$STEM_USER") || die "adduser did not create ${STEM_USER}"
    parse_passwd_line "$_pw"
    if [ "$pw_home" != "$STEM_HOME" ]; then
      die "created ${STEM_USER} account has home ${pw_home}, expected ${STEM_HOME}"
    fi
    if [ "$pw_uid" -lt 1000 ]; then
      die "created ${STEM_USER} account has uid ${pw_uid}; an ordinary login uid (>= 1000) is required"
    fi
    tendril_uid=$pw_uid
    fs_is_dir "$STEM_HOME" || die "created ${STEM_USER} account is missing home ${STEM_HOME}"
  fi
  chmod 0750 "$STEM_HOME" || die "failed to chmod ${STEM_HOME}"
}

install_remote_stem_binary() {
  install -d -o "$STEM_USER" -g "$STEM_USER" -m 0750 "${STEM_HOME}/.local" </dev/null || die "failed to create ${STEM_HOME}/.local"
  install -d -o "$STEM_USER" -g "$STEM_USER" -m 0750 "${STEM_HOME}/.local/bin" </dev/null || die "failed to create ${STEM_HOME}/.local/bin"
  install -o "$STEM_USER" -g "$STEM_USER" -m 0750 "${workdir}/tendril" "$STEM_BIN" </dev/null || die "failed to install ${STEM_BIN}"
}

require_empty_dir() {
  _empty_dir=$1
  if fs_exists "$_empty_dir"; then
    fs_is_dir "$_empty_dir" || die "${_empty_dir} exists and is not a directory"
    _owner=$(fs_owner "$_empty_dir") || die "cannot determine owner of ${_empty_dir}"
    [ "$_owner" = "$STEM_USER" ] || die "${_empty_dir} is owned by ${_owner}, expected ${STEM_USER}"
    _listing=$(ls -A "$_empty_dir") || die "cannot list ${_empty_dir}"
    [ -z "$_listing" ] || die "${_empty_dir} is not empty; refusing to replace it"
  else
    install -d -o "$STEM_USER" -g "$STEM_USER" -m 0750 "$_empty_dir" </dev/null || die "failed to create ${_empty_dir}"
  fi
}

install_remote_git_safety() {
  if fs_exists "${STEM_HOME}/.gitconfig"; then
    die "refusing to replace existing ${STEM_HOME}/.gitconfig"
  fi
  install -d -o "$STEM_USER" -g "$STEM_USER" -m 0750 "${STEM_HOME}/.config" </dev/null || die "failed to create ${STEM_HOME}/.config"
  install -d -o "$STEM_USER" -g "$STEM_USER" -m 0750 "$GIT_CONFIG_DIR" </dev/null || die "failed to create ${GIT_CONFIG_DIR}"
  require_empty_dir "$GIT_HOOKS_DIR"
  require_empty_dir "$GIT_TEMPLATE_DIR"
  cat >"${workdir}/gitconfig" <<EOF
[core]
	hooksPath = ${GIT_HOOKS_DIR}
[init]
	templateDir = ${GIT_TEMPLATE_DIR}
EOF
  install -o "$STEM_USER" -g "$STEM_USER" -m 0600 "${workdir}/gitconfig" "${STEM_HOME}/.gitconfig" </dev/null || die "failed to install ${STEM_HOME}/.gitconfig"
}

write_remote_posture_file() {
  if fs_exists "$POSTURE_FILE"; then
    die "refusing to replace existing ${POSTURE_FILE}"
  fi
  printf '%s\n' "$POSTURE_REMOTE" >"${workdir}/deployment-posture"
  install -o "$STEM_USER" -g "$STEM_USER" -m 0600 "${workdir}/deployment-posture" "$POSTURE_FILE" </dev/null || die "failed to install ${POSTURE_FILE}"
}

resolve_upgrade_port() {
  _effective_environment=$(systemctl show tendril.service --property=Environment </dev/null 2>/dev/null) || return 1
  [ -n "$_effective_environment" ] || return 1
  _existing_port=
  _port_seen=0
  while IFS= read -r _line || [ -n "${_line:-}" ]; do
    case "$_line" in
      Environment=*)
        _assignments=${_line#Environment=}
        for _assignment in $_assignments; do
          case "$_assignment" in
            PORT=*) _port_seen=1; _existing_port=${_assignment#PORT=} ;;
          esac
        done
        ;;
    esac
  done <<EOF
${_effective_environment}
EOF
  if [ "$_port_seen" -eq 0 ]; then
    if [ "${admin_override:-0}" -eq 1 ]; then
      printf '%s\n' \
        "administrator-owned full-unit override relies on the old implicit PORT=8080; add Environment=PORT=8080 to ${LEGACY_UNIT_PATH}, run systemctl daemon-reload, and retry" >&2
      return 1
    fi
    printf '%s\n' 8080
    return 0
  fi
  case "$_existing_port" in ''|*[!0-9]*) return 1 ;; esac
  [ "$_existing_port" -gt 0 ] 2>/dev/null && [ "$_existing_port" -le 65535 ] 2>/dev/null || return 1
  printf '%s\n' "$_existing_port"
}

render_remote_git_unit() {
  _out=$1
  _port=$2
  cat >"$_out" <<EOF
[Unit]
Description=OpenTendril Stem
After=network-online.target
StartLimitIntervalSec=5min
StartLimitBurst=5

[Service]
User=tendril
Group=tendril
WorkingDirectory=/home/tendril
StateDirectory=opentendril-transport
StateDirectoryMode=0755
Environment=TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock
Environment=${POSTURE_ENV}=${POSTURE_REMOTE}
Environment=PORT=${_port}
ExecStart=/home/tendril/.local/bin/tendril serve
Restart=on-failure
RestartSec=5s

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

validate_remote_effective_service() {
  _eff=$(systemctl show tendril.service --property=User,Group,WorkingDirectory,ExecStart,Environment,StateDirectory,StateDirectoryMode,NoNewPrivileges,PrivateTmp,ProtectSystem,ProtectKernelTunables,ProtectControlGroups,RestrictSUIDSGID,ReadWritePaths </dev/null 2>/dev/null) || _eff=
  [ -n "$_eff" ] || die_effective "systemctl show produced no properties"
  case "$_eff" in
    *DOCKER_HOST*) die_effective "remote-git unit must not set DOCKER_HOST" ;;
  esac
  case "$_eff" in
    *XDG_RUNTIME_DIR*|*/run/user/*) die_effective "remote-git unit must not grant a user runtime directory" ;;
  esac
  require_eff User tendril
  require_eff Group tendril
  require_eff WorkingDirectory /home/tendril
  if ! eff_execstart_is_canonical; then
    die_effective "ExecStart must be exactly /home/tendril/.local/bin/tendril serve"
  fi
  require_eff Environment "${POSTURE_ENV}=${POSTURE_REMOTE}"
  require_eff Environment "TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock"
  require_eff Environment "PORT=${upgrade_port}"
  require_eff StateDirectory opentendril-transport
  require_eff StateDirectoryMode 0755
  require_eff NoNewPrivileges yes
  require_eff PrivateTmp yes
  require_eff ProtectSystem strict
  require_eff ProtectKernelTunables yes
  require_eff ProtectControlGroups yes
  require_eff RestrictSUIDSGID yes
  require_eff ReadWritePaths /home/tendril
}

install_remote_git_unit() {
  if fs_exists "$LEGACY_UNIT_PATH"; then
    die "cannot install: ${LEGACY_UNIT_PATH} already exists. Use --governed-remote-git-upgrade to reconcile an existing remote-git installation."
  fi
  mkdir -p "/usr/local/lib/systemd/system" || die "failed to create /usr/local/lib/systemd/system"
  render_remote_git_unit "${workdir}/tendril.service" 18881
  install -m 0644 "${workdir}/tendril.service" "$UNIT_PATH" </dev/null || die "failed to install ${UNIT_PATH}"
  systemctl daemon-reload </dev/null || die "systemctl daemon-reload failed"
}

install_remote_git_packages() {
  require_cmd apt-get
  apt_run "apt-get update failed" "update" 0 update
  apt_install ca-certificates curl git
  require_cmd curl
  require_cmd git
}

print_remote_git_success() {
  printf '\n'
  printf 'Posture:     remote-git\n'
  printf 'Platform:    Ubuntu %s LTS (%s) linux/amd64 (systemd)\n' "$os_version_id" "$governed_docker_suite"
  printf 'Stem:        %s\n' "$STEM_USER"
  printf 'Pollinator:  none on this host\n'
  printf 'Protected:   %s\n' "$STEM_BIN"
  printf 'Version:     %s\n' "$staged_tendril_version"
  printf 'Docker:      not installed by this posture\n'
  printf 'Greenhouse:  not installed by this posture\n'
  printf 'systemd:     %s installed; not enabled; not started\n' "$UNIT_PATH"
  printf '\n'
  printf 'This installer did not create a local Pollinator-hosting account.\n'
  printf 'This installer did not run tendril init and did not start the Stem.\n'
  printf 'Ubuntu 26.04 LTS is admitted by the same release map and is not qualified until a fresh-host record exists.\n'
  printf '\n'
  printf 'Next, configure remote HTTPS with TENDRIL_REMOTE_LISTEN_ADDR, TENDRIL_REMOTE_TLS_CERT, and TENDRIL_REMOTE_TLS_KEY.\n'
  printf 'Place Stem-owned Git credentials and a DelegationGrant for the remote Pollinator.\n'
  printf 'Git capabilities remain the existing Stem Core capabilities.\n'
  printf 'See https://github.com/opentendril/opentendril/blob/main/docs/GUIDE-GIT-CONNECTION.md\n'
  printf '\n'
  printf 'When configuration is complete, start the Stem:\n'
  printf '\n'
  printf '  systemctl enable --now tendril\n'
}

install_remote_git() {
  require_remote_git_platform
  require_cmd cat
  require_cmd stat
  if [ -n "$pollinator_user" ]; then
    die "--pollinator-user is not valid with the remote-git posture. Remote-git does not create or use a local Pollinator-hosting account."
  fi
  refuse_remote_fresh_conflict
  require_cmd getent
  require_cmd install
  require_cmd systemctl
  require_cmd ls
  archive="${ARCHIVE_PREFIX}-${os}-${arch}.tar.gz"
  prepare_workdir cleanup
  install_remote_git_packages
  obtain_verified_archive
  extract_member tendril
  staged_tendril_version=$(verify_binary_version "${workdir}/tendril" tendril)
  pin_governed_release
  obtain_upgrade_entrypoint
  require_remote_git_binary_compat "${workdir}/tendril"
  ensure_remote_stem_principal
  install_remote_stem_binary
  ensure_control_plane
  install_remote_git_safety
  write_remote_posture_file
  upgrade_port=18881
  install_remote_git_unit
  validate_remote_effective_service
  install_native_upgrade_entrypoint
  print_remote_git_success
}

install_remote_git_upgrade() {
  require_governed_upgrade_platform
  acquire_upgrade_transaction_lock
  if [ -n "$pollinator_user" ]; then
    die "--pollinator-user is not valid with the remote-git posture. Remote-git does not create or use a local Pollinator-hosting account."
  fi
  require_cmd cat
  require_cmd stat
  require_cmd getent
  require_cmd install
  require_cmd systemctl
  require_cmd cmp
  require_cmd git
  require_cmd python3

  governed_upgrade_started=0
  governed_upgrade_finished=0
  governed_upgrade_rolled_back=0
  rollback_failed=0
  rollback_had_baseline=0
  rollback_had_legacy=0
  rollback_had_admin_upgrade=0
  rollback_had_pollinator_account=0
  rollback_had_posture_file=0
  rollback_greenhouse_state_captured=0
  was_active=0
  stem_work_admission_attempted=0
  stem_work_admission_token=""
  upgrade_mcp=0
  mcp_dest=""
  upgrade_failed_msg=""

  require_existing_tendril_principal
  require_protected_stem_binary
  require_remote_git_upgrade_posture
  refuse_pending_upgrade
  upgrade_port=$(resolve_upgrade_port) || die "cannot preserve the existing effective Stem port"

  archive="${ARCHIVE_PREFIX}-${os}-${arch}.tar.gz"
  prepare_upgrade_workdir
  obtain_verified_archive
  extract_member tendril
  staged_tendril_version=$(verify_binary_version "${workdir}/tendril" tendril)
  pin_governed_release
  obtain_upgrade_entrypoint
  require_remote_git_binary_compat "${workdir}/tendril"

  capture_upgrade_administration_state
  cp -a "$STEM_BIN" "${workdir}/rollback/tendril" || die "failed to capture the protected Stem binary for rollback"
	rollback_tendril_version=$(query_tendril_version "${workdir}/rollback/tendril") || die "protected rollback Stem binary has no stable version identity"
  if fs_exists "$UNIT_PATH"; then
    cp -a "$UNIT_PATH" "${workdir}/rollback/baseline.service" || die "failed to capture the release-owned unit for rollback"
    rollback_had_baseline=1
  fi

  if systemctl is-active --quiet tendril.service; then
    was_active=1
  fi

  if [ "$was_active" -eq 1 ]; then
    stem_work_admission_attempted=1
    request_stem_work_admission close || die "active work prevents upgrade or Stem work admission could not be quiesced"
  fi

  governed_upgrade_started=1
  write_upgrade_journal
  if [ "$was_active" -eq 1 ]; then
    systemctl stop tendril.service </dev/null || rollback_and_die "failed to stop tendril.service"
  fi
  mkdir -p "/usr/local/lib/systemd/system" || rollback_and_die "failed to create /usr/local/lib/systemd/system"
  render_remote_git_unit "${workdir}/tendril.service" "$upgrade_port"
  install -m 0644 "${workdir}/tendril.service" "$UNIT_PATH" </dev/null || rollback_and_die "failed to install ${UNIT_PATH}"
  systemctl daemon-reload </dev/null || rollback_and_die "systemctl daemon-reload failed"
  validate_remote_effective_service
  install -o "$STEM_USER" -g "$STEM_USER" -m 0750 "${workdir}/tendril" "$STEM_BIN" </dev/null || rollback_and_die "failed to replace the protected Stem binary"
  if [ "$was_active" -eq 1 ]; then
    systemctl start tendril.service </dev/null || rollback_and_die "failed to restart tendril.service"
  fi
	_remote_posture_file_state=present
	if ! verify_post_restart "$POSTURE_REMOTE" "$staged_tendril_version" candidate "$_remote_posture_file_state" "$was_active" "${workdir}/tendril"; then
		rollback_and_die "$(post_restart_failure_message)"
	fi
  install_native_upgrade_entrypoint || rollback_and_die "failed to install the root-controlled native upgrade entrypoint"
  clear_upgrade_journal || rollback_and_die "failed to clear the completed upgrade transaction marker"
  governed_upgrade_finished=1

  printf '\n'
  printf 'OpenTendril remote-git upgrade completed.\n'
  printf '\n'
  printf 'Installed:\n'
  printf '  %s (%s)\n' "$STEM_BIN" "$staged_tendril_version"
  printf '\n'
  printf 'Release-owned baseline:\n'
  printf '  %s\n' "$UNIT_PATH"
  printf 'Posture:     remote-git\n'
  if fs_is_dir "/etc/systemd/system/tendril.service.d"; then
    printf '\n'
    printf 'Administrator drop-ins preserved:\n'
    printf '  /etc/systemd/system/tendril.service.d\n'
  fi
  printf '\n'
  printf 'This upgrade did not run tendril init and did not reinitialize durable Stem state.\n'
  printf 'Credentials, grants, managed Substrates, workspaces, and Git configuration were left in place.\n'
  printf 'The host remains the remote-git posture. It was not changed into the full governed posture.\n'
  printf 'Ubuntu 26.04 LTS is not qualified until a fresh-host record exists.\n'
}

install_governed() {
  require_governed_fresh_platform
  require_cmd cat
  require_cmd stat
  refuse_full_posture_change
  require_cmd getent
  require_cmd install
  require_cmd systemctl
  require_cmd dpkg
  require_cmd dpkg-query
  resolve_pollinator
  if fs_exists "$LEGACY_UNIT_PATH"; then
    die "cannot install: ${LEGACY_UNIT_PATH} already exists. Use --governed-upgrade to reconcile an existing installation."
  fi
  refuse_unsafe_docker
  archive="${ARCHIVE_PREFIX}-${os}-${arch}.tar.gz"
  prepare_workdir governed_cleanup
  install_prereq_packages
  refuse_unsafe_docker
  require_cmd git
  require_cmd python3
  ensure_rootless_netfilter
  obtain_verified_archive
  extract_member tendril
  staged_tendril_version=$(verify_binary_version "${workdir}/tendril" tendril)
  extract_member tendril-mcp
  staged_mcp_version=$(verify_binary_version "${workdir}/tendril-mcp" tendril-mcp)
  pin_governed_release
  obtain_upgrade_entrypoint
  obtain_verified_greenhouse_archive
  mask_rootful_docker
  ensure_tendril_principal
  install_docker_engine
  establish_rootless_docker
  install_governed_binaries
  ensure_control_plane
  install_tendril_unit
  validate_effective_service
  enforce_p2
  load_verified_greenhouse_image
  install_greenhouse_wrapper
  write_full_posture_file
  record_pollinator_account
  install_native_upgrade_entrypoint
  governed_finished=1
  print_governed_success
}

install_local() {
  [ -n "${HOME:-}" ] || die "HOME is not set"
  detect_platform
  archive="${ARCHIVE_PREFIX}-${os}-${arch}.tar.gz"
  dest_dir="${HOME}/${DEST_SUBDIR}"
  dest_path="${dest_dir}/${DEST_NAME}"
  prepare_workdir cleanup
  obtain_verified_archive
  extract_tendril
  install_tendril
  print_success
}


governed_upgrade_cleanup() {
  if [ "${governed_upgrade_finished:-0}" -eq 1 ]; then
    restore_stem_work_admission
    cleanup
    return
  fi
  if [ "${governed_upgrade_started:-0}" -eq 1 ] && [ "${governed_upgrade_rolled_back:-0}" -ne 1 ]; then
    rollback_upgrade
  fi
  restore_stem_work_admission
  if [ "${rollback_failed:-0}" -eq 1 ]; then
    return 0
  fi
  cleanup
}

rollback_upgrade() {
  if [ "${governed_upgrade_rolled_back:-0}" -eq 1 ]; then
    return
  fi
  governed_upgrade_rolled_back=1
  rollback_failed=0
  printf 'Attempting rollback...\n' >&2

  if systemctl is-active --quiet tendril.service; then
    systemctl stop tendril.service </dev/null || rollback_failed=1
  fi

  if [ "${rollback_had_baseline:-0}" -eq 1 ]; then
    mkdir -p "/usr/local/lib/systemd/system" || rollback_failed=1
    cp -a "${workdir}/rollback/baseline.service" "$UNIT_PATH" || rollback_failed=1
  else
    if fs_exists "$UNIT_PATH"; then
      rm -f "$UNIT_PATH" || rollback_failed=1
    fi
  fi

  if [ "${rollback_had_legacy:-0}" -eq 1 ]; then
    mkdir -p "/etc/systemd/system" || rollback_failed=1
    cp -a "${workdir}/rollback/legacy.service" "$LEGACY_UNIT_PATH" || rollback_failed=1
  fi

  if [ "${rollback_had_admin_upgrade:-0}" -eq 1 ]; then
    cp -a "${workdir}/rollback/admin-upgrade" "$ADMIN_UPGRADE_PATH" || rollback_failed=1
  elif fs_exists "$ADMIN_UPGRADE_PATH"; then
    rm -f "$ADMIN_UPGRADE_PATH" || rollback_failed=1
  fi
  if [ "${rollback_had_pollinator_account:-0}" -eq 1 ]; then
    cp -a "${workdir}/rollback/pollinator-account" "$POLLINATOR_ACCOUNT_PATH" || rollback_failed=1
  elif [ "${governed_upgrade_started:-0}" -eq 1 ] && [ "${posture_class:-}" = "$POSTURE_FULL" ] && fs_exists "$POLLINATOR_ACCOUNT_PATH"; then
    rm -f "$POLLINATOR_ACCOUNT_PATH" || rollback_failed=1
  fi
  if [ "${rollback_had_posture_file:-0}" -eq 1 ]; then
    cp -a "${workdir}/rollback/deployment-posture" "$POSTURE_FILE" || rollback_failed=1
  elif [ "${governed_upgrade_started:-0}" -eq 1 ] && fs_exists "$POSTURE_FILE" && [ "${posture_class:-}" != "$POSTURE_REMOTE" ]; then
    rm -f "$POSTURE_FILE" || rollback_failed=1
  fi

  if fs_exists "${workdir}/rollback/tendril"; then
    cp -a "${workdir}/rollback/tendril" "$STEM_BIN" || rollback_failed=1
  else
    rollback_failed=1
  fi
  if [ -n "${mcp_dest:-}" ] && fs_exists "${workdir}/rollback/tendril-mcp"; then
    cp -a "${workdir}/rollback/tendril-mcp" "$mcp_dest" || rollback_failed=1
  fi

  if [ "${rollback_greenhouse_state_captured:-0}" -eq 1 ]; then
    if [ "${rollback_had_greenhouse_wrapper:-0}" -eq 1 ]; then
      cp -a "${workdir}/rollback/greenhouse-wrapper" "$GREENHOUSE_WRAPPER" || rollback_failed=1
    elif fs_exists "$GREENHOUSE_WRAPPER"; then
      rm -f "$GREENHOUSE_WRAPPER" || rollback_failed=1
    fi

    _greenhouse_rollback_opts=$(tendril_docker info --format '{{.SecurityOptions}}' 2>/dev/null) || _greenhouse_rollback_opts=""
    case "$_greenhouse_rollback_opts" in
      *rootless*)
        if [ "${rollback_had_greenhouse_tag:-0}" -eq 1 ]; then
          tendril_docker image tag "$rollback_greenhouse_image_id" "$expected_image" || rollback_failed=1
        elif read_greenhouse_tag_state; then
          if [ "$greenhouse_tag_present" -eq 1 ]; then
            tendril_docker image rm "$expected_image" || rollback_failed=1
          fi
        else
          rollback_failed=1
        fi
        ;;
      *) rollback_failed=1 ;;
    esac
  fi

  systemctl daemon-reload </dev/null || rollback_failed=1
  if [ "${was_active:-0}" -eq 1 ]; then
    systemctl start tendril.service </dev/null || rollback_failed=1
  fi

  rollback_tendril_version=$(query_tendril_version "${workdir}/rollback/tendril" 2>/dev/null) || rollback_failed=1
  _rollback_posture_file_state=absent
  if [ "${posture_class:-}" = "$POSTURE_REMOTE" ] || [ "${rollback_had_posture_file:-0}" -eq 1 ]; then
    _rollback_posture_file_state=present
  fi
  if [ "${posture_class:-}" != "$POSTURE_REMOTE" ] && [ "${posture_class:-}" != "$POSTURE_FULL" ]; then
    rollback_failed=1
  elif ! verify_post_restart "$posture_class" "${rollback_tendril_version:-}" rollback "$_rollback_posture_file_state" "${was_active:-0}" "${workdir}/rollback/tendril"; then
    printf 'Rollback verification failed (%s).\n' "$(post_restart_failure_message)" >&2
    rollback_failed=1
  fi

  if fs_exists "$UPGRADE_ACTIVE_MARKER"; then
    _pending=$(cat "$UPGRADE_ACTIVE_MARKER" 2>/dev/null || true)
    if [ "$_pending" = "$workdir" ]; then
      if [ "$rollback_failed" -eq 0 ]; then
        rm -f "$UPGRADE_ACTIVE_MARKER" || rollback_failed=1
      fi
    else
      rollback_failed=1
    fi
  fi

  if [ "$rollback_failed" -eq 1 ]; then
    printf 'Rollback failed while recovering from: %s\n' "${upgrade_failed_msg:-unknown upgrade failure}" >&2
    printf 'Protected recovery material remains at %s/rollback; do not delete it before manual recovery.\n' "$workdir" >&2
  else
    printf 'Rollback completed.\n' >&2
  fi
}

rollback_and_die() {
  upgrade_failed_msg=$1
  printf 'Upgrade failed: %s\n' "$upgrade_failed_msg" >&2
  rollback_upgrade
  if [ "${rollback_failed:-0}" -eq 1 ]; then
    die "upgrade aborted; original failure: ${upgrade_failed_msg}; rollback failed"
  fi
  die "upgrade aborted; original failure: ${upgrade_failed_msg}"
}

recovery_file_is_safe() {
  _recovery_file=$1
  _recovery_owner=$2
  _recovery_group=$3
  _recovery_mode=$4
  [ ! -L "$_recovery_file" ] && fs_is_file "$_recovery_file" &&
    [ "$(fs_owner "$_recovery_file")" = "$_recovery_owner" ] || return 1
  if [ -n "$_recovery_group" ]; then
    [ "$(fs_group "$_recovery_file")" = "$_recovery_group" ] || return 1
  fi
  if [ -n "$_recovery_mode" ]; then
    [ "$(fs_mode "$_recovery_file")" = "$_recovery_mode" ] || return 1
  fi
}

recovery_backup_is_safe() {
  _backup_path=$1
  _backup_owner=$2
  _backup_group=$3
  _backup_mode=$4
  recovery_file_is_safe "$_backup_path" "$_backup_owner" "$_backup_group" "$_backup_mode" ||
    die "interrupted upgrade backup is missing or unsafe: ${_backup_path}"
}

verify_recovery_protection() {
  [ ! -L "$UPGRADE_STATE_DIR" ] && fs_is_dir "$UPGRADE_STATE_DIR" &&
    [ "$(fs_owner "$UPGRADE_STATE_DIR")" = root ] && [ "$(fs_group "$UPGRADE_STATE_DIR")" = root ] &&
    [ "$(fs_mode "$UPGRADE_STATE_DIR")" = 700 ] || die "upgrade recovery state directory is missing or unsafe"
  recovery_file_is_safe "$UPGRADE_ACTIVE_MARKER" root root 600 ||
    die "interrupted upgrade marker is missing or unsafe"
  [ ! -L "$workdir" ] && fs_is_dir "$workdir" &&
    [ "$(fs_owner "$workdir")" = root ] && [ "$(fs_group "$workdir")" = root ] && [ "$(fs_mode "$workdir")" = 700 ] ||
    die "recovery transaction directory is not root-owned mode 0700"
  case "$workdir" in
    "${UPGRADE_STATE_DIR}"/transaction.*)
      _transaction_name=${workdir#"${UPGRADE_STATE_DIR}"/}
      ;;
    */hostfs"${UPGRADE_STATE_DIR}"/transaction.*)
      _transaction_name=${workdir##*/}
      ;;
    *) die "recovery transaction path is outside ${UPGRADE_STATE_DIR}" ;;
  esac
  case "$_transaction_name" in ''|*/*) die "recovery transaction path is outside ${UPGRADE_STATE_DIR}" ;; esac
  [ "$(cat "$UPGRADE_ACTIVE_MARKER" 2>/dev/null || true)" = "$workdir" ] ||
    die "active upgrade marker does not match the requested recovery transaction"
  [ ! -L "${workdir}/rollback" ] && fs_is_dir "${workdir}/rollback" &&
    [ "$(fs_owner "${workdir}/rollback")" = root ] && [ "$(fs_group "${workdir}/rollback")" = root ] ||
    die "interrupted upgrade rollback directory is missing or unsafe"
  _rollback_mode=$(fs_mode "${workdir}/rollback") || die "cannot inspect interrupted upgrade rollback directory"
  case "$_rollback_mode" in *[2367][0-7]) die "interrupted upgrade rollback directory is writable by group or world" ;; esac
  recovery_state=${workdir}/recovery-state
  checksums_path=${workdir}/checksums.txt
  recovery_file_is_safe "$recovery_state" root root 600 ||
    die "protected recovery state is missing or unsafe"
  recovery_file_is_safe "$checksums_path" root root "" ||
    die "pinned release checksums are missing or unsafe"
  recovery_file_is_safe "${workdir}/recovery-install.sh" root root 600 ||
    die "retained recovery installer is missing or unsafe"
  verify_named_asset install.sh "${workdir}/recovery-install.sh"
}

recover_pending_upgrade() {
  require_governed_root "upgrade recovery"
  acquire_upgrade_transaction_lock
  if [ "$#" -eq 0 ]; then
    [ ! -L "$UPGRADE_STATE_DIR" ] && fs_is_dir "$UPGRADE_STATE_DIR" &&
      [ "$(fs_owner "$UPGRADE_STATE_DIR")" = root ] && [ "$(fs_group "$UPGRADE_STATE_DIR")" = root ] &&
      [ "$(fs_mode "$UPGRADE_STATE_DIR")" = 700 ] || die "upgrade recovery state directory is missing or unsafe"
    recovery_file_is_safe "$UPGRADE_ACTIVE_MARKER" root root 600 ||
      die "interrupted upgrade marker is missing or unsafe"
    workdir=$(cat "$UPGRADE_ACTIVE_MARKER") || die "cannot read interrupted upgrade marker"
  else
    workdir=$1
  fi
  verify_recovery_protection

  . "$recovery_state"
  [ "${recoveryVersion:-}" = 1 ] || die "unsupported upgrade recovery state version"
  case "${posture:-}" in "$POSTURE_REMOTE"|"$POSTURE_FULL") posture_class=$posture ;; *) die "recovery posture evidence is invalid" ;; esac
  for _flag in "${wasActive:-}" "${upgradeMcp:-}" "${rollbackHadBaseline:-}" "${rollbackHadLegacy:-}" \
    "${rollbackHadAdminUpgrade:-}" "${rollbackHadPollinatorAccount:-}" "${rollbackHadPostureFile:-}" \
    "${rollbackGreenhouseStateCaptured:-}" "${rollbackHadGreenhouseWrapper:-}" "${rollbackHadGreenhouseTag:-}"; do
    case "$_flag" in 0|1) ;; *) die "recovery state contains an invalid flag" ;; esac
  done
  expected_image=${expectedImage:-}
  rollback_greenhouse_image_id=${rollbackGreenhouseImageId:-}
  was_active=$wasActive
  upgrade_mcp=$upgradeMcp
  rollback_had_baseline=$rollbackHadBaseline
  rollback_had_legacy=$rollbackHadLegacy
  rollback_had_admin_upgrade=$rollbackHadAdminUpgrade
  rollback_had_pollinator_account=$rollbackHadPollinatorAccount
  rollback_had_posture_file=$rollbackHadPostureFile
  rollback_greenhouse_state_captured=$rollbackGreenhouseStateCaptured
  rollback_had_greenhouse_wrapper=$rollbackHadGreenhouseWrapper
  rollback_had_greenhouse_tag=$rollbackHadGreenhouseTag
  governed_upgrade_started=1
  governed_upgrade_rolled_back=0
  rollback_failed=0
  upgrade_failed_msg="interrupted ${posture_class} upgrade"
  if [ "$posture_class" = "$POSTURE_FULL" ]; then
    _stem_passwd=$(getent passwd "$STEM_USER") || die "cannot resolve the Stem principal for interrupted-upgrade recovery"
    _stem_uid=$(printf '%s\n' "$_stem_passwd" | awk -F: 'NR == 1 {print $3}')
    case "$_stem_uid" in ''|*[!0-9]*) die "Stem UID is invalid during interrupted-upgrade recovery" ;; esac
    tendril_uid=$_stem_uid
    pollinator_user=${pollinatorUser:-}
    case "$pollinator_user" in ''|*[!a-zA-Z0-9_.-]*) die "Pollinator identity is invalid in upgrade recovery state" ;; esac
    resolve_pollinator
    if [ "$upgrade_mcp" -eq 1 ]; then
      mcp_dest="${pollinator_home}/.local/bin/tendril-mcp"
    fi
    if [ "$rollback_had_greenhouse_tag" -eq 1 ]; then
      case "$rollback_greenhouse_image_id" in sha256:*) is_hex64 "${rollback_greenhouse_image_id#sha256:}" || die "Greenhouse rollback identity is invalid" ;; *) die "Greenhouse rollback identity is invalid" ;; esac
    fi
  fi
  recovery_backup_is_safe "${workdir}/rollback/tendril" "$STEM_USER" "$STEM_USER" 750
  if [ "$upgrade_mcp" -eq 1 ]; then
    recovery_backup_is_safe "${workdir}/rollback/tendril-mcp" "$pollinator_user" "" 755
  fi
  if [ "$rollback_had_baseline" -eq 1 ]; then
    recovery_backup_is_safe "${workdir}/rollback/baseline.service" root root ""
  fi
  if [ "$rollback_had_legacy" -eq 1 ]; then
    recovery_backup_is_safe "${workdir}/rollback/legacy.service" root root ""
  fi
  if [ "$rollback_had_admin_upgrade" -eq 1 ]; then
    recovery_backup_is_safe "${workdir}/rollback/admin-upgrade" root root ""
  fi
  if [ "$rollback_had_pollinator_account" -eq 1 ]; then
    recovery_backup_is_safe "${workdir}/rollback/pollinator-account" root root 600
  fi
  if [ "$rollback_had_posture_file" -eq 1 ]; then
    recovery_backup_is_safe "${workdir}/rollback/deployment-posture" "$STEM_USER" "$STEM_USER" 600
  fi
  if [ "$rollback_greenhouse_state_captured" -eq 1 ] && [ "$rollback_had_greenhouse_wrapper" -eq 1 ]; then
    recovery_backup_is_safe "${workdir}/rollback/greenhouse-wrapper" root root 755
  fi

  rollback_upgrade
  if [ "$rollback_failed" -eq 1 ]; then
    die "interrupted upgrade recovery failed; protected recovery material remains at ${workdir}/rollback"
  fi
  printf 'Interrupted upgrade recovered to its prior service and executable state.\n'
  cleanup
}

die_effective() {
  _reason=$1
  _msg="effective service validation failed: ${_reason}"
  if [ "${governed_upgrade_started:-0}" -eq 1 ]; then
    rollback_and_die "$_msg"
  fi
  die "$_msg"
}

eff_has_assignment() {
  _k=$1
  _v=$2
  _found=0
  while IFS= read -r _line || [ -n "${_line:-}" ]; do
    if [ "$_line" = "${_k}=${_v}" ]; then
      _found=1
      break
    fi
    case "$_line" in
      "${_k}="*)
        _rest=${_line#${_k}=}
        for _tok in $_rest; do
          if [ "$_tok" = "$_v" ]; then
            _found=1
          fi
        done
        ;;
    esac
  done <<EOF
${_eff}
EOF
  [ "$_found" -eq 1 ]
}

eff_execstart_is_canonical() {
  _found=0
  while IFS= read -r _line || [ -n "${_line:-}" ]; do
    case "$_line" in
      'ExecStart=/home/tendril/.local/bin/tendril serve')
        _found=1
        break
        ;;
      'ExecStart={ path=/home/tendril/.local/bin/tendril ; argv[]=/home/tendril/.local/bin/tendril serve ;'*)
        _found=1
        break
        ;;
    esac
  done <<EOF
${_eff}
EOF
  [ "$_found" -eq 1 ]
}

require_eff() {
  _k=$1
  _v=$2
  if ! eff_has_assignment "$_k" "$_v"; then
    die_effective "missing or weakened ${_k}=${_v}"
  fi
}

validate_effective_port() {
  _eff=$(systemctl show tendril.service --property=Environment </dev/null 2>/dev/null) || _eff=
  [ -n "$_eff" ] || die_effective "systemctl show produced no environment properties"
  if eff_has_assignment Environment "PORT=${upgrade_port}"; then
    return 0
  fi
  # Missing PORT now uses the new binary default, not the legacy 8080 endpoint.
  die_effective "effective Stem port does not match preserved PORT=${upgrade_port}"
}

validate_effective_service() {
  _eff=$(systemctl show tendril.service --property=User,Group,WorkingDirectory,ExecStart,Environment,StateDirectory,StateDirectoryMode,NoNewPrivileges,PrivateTmp,ProtectSystem,ProtectKernelTunables,ProtectControlGroups,RestrictSUIDSGID </dev/null 2>/dev/null) || _eff=
  [ -n "$_eff" ] || die_effective "systemctl show produced no properties"
  if eff_has_assignment Environment "${POSTURE_ENV}=${POSTURE_REMOTE}"; then
    die_effective "full governed unit must not set ${POSTURE_ENV}=${POSTURE_REMOTE}"
  fi

  require_eff User tendril
  require_eff Group tendril
  require_eff WorkingDirectory /home/tendril
  if ! eff_execstart_is_canonical; then
    die_effective "ExecStart must be exactly /home/tendril/.local/bin/tendril serve"
  fi
  require_eff Environment "DOCKER_HOST=unix:///run/user/${tendril_uid}/docker.sock"
  require_eff Environment "XDG_RUNTIME_DIR=/run/user/${tendril_uid}"
  require_eff Environment "TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock"
  require_eff StateDirectory opentendril-transport
  require_eff StateDirectoryMode 0755
  require_eff NoNewPrivileges yes
  require_eff PrivateTmp yes
  require_eff ProtectSystem strict
  require_eff ProtectKernelTunables yes
  require_eff ProtectControlGroups yes
  require_eff RestrictSUIDSGID yes

  _rwp=$(systemctl show tendril.service --property=ReadWritePaths </dev/null 2>/dev/null) || _rwp=
  _rwp_found=0
  while IFS= read -r _line || [ -n "${_line:-}" ]; do
    if [ "$_line" = "ReadWritePaths=/home/tendril /run/user/${tendril_uid}" ]; then
      _rwp_found=1
    fi
  done <<EOF
${_rwp}
EOF
  if [ "$_rwp_found" -ne 1 ]; then
    die_effective "ReadWritePaths must be exactly /home/tendril and /run/user/${tendril_uid}"
  fi
}

# Historical OpenTendril-generated unit previously installed at
# /etc/systemd/system/tendril.service. Used only for exact recognition.
render_legacy_tendril_unit() {
  _out=$1
  cat >"$_out" <<EOF
[Unit]
Description=OpenTendril Stem
After=network-online.target

[Service]
User=tendril
Group=tendril
WorkingDirectory=/home/tendril
Environment=DOCKER_HOST=unix:///run/user/${tendril_uid}/docker.sock
Environment=XDG_RUNTIME_DIR=/run/user/${tendril_uid}
StateDirectory=opentendril-transport
StateDirectoryMode=0755
Environment=TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock
ExecStart=/home/tendril/.local/bin/tendril serve
Restart=on-failure

NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ReadWritePaths=/home/tendril /run/user/${tendril_uid}
ProtectKernelTunables=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes

[Install]
WantedBy=multi-user.target
EOF
}

# Canonical current release-owned unit. Shared by fresh install and upgrade.
render_release_tendril_unit() {
  _out=$1
  _port=$2
  cat >"$_out" <<EOF
[Unit]
Description=OpenTendril Stem
After=network-online.target
StartLimitIntervalSec=5min
StartLimitBurst=5

[Service]
User=tendril
Group=tendril
WorkingDirectory=/home/tendril
Environment=DOCKER_HOST=unix:///run/user/${tendril_uid}/docker.sock
Environment=XDG_RUNTIME_DIR=/run/user/${tendril_uid}
StateDirectory=opentendril-transport
StateDirectoryMode=0755
Environment=TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock
Environment=PORT=${_port}
ExecStart=/home/tendril/.local/bin/tendril serve
Restart=on-failure
RestartSec=5s

NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ReadWritePaths=/home/tendril /run/user/${tendril_uid}
ProtectKernelTunables=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes

[Install]
WantedBy=multi-user.target
EOF
}

classify_upgrade_service_layout() {
  legacy_migration=0
  admin_override=0
  if fs_exists "$UNIT_PATH"; then
    if fs_exists "$LEGACY_UNIT_PATH"; then
      admin_override=1
    fi
    return 0
  fi
  if fs_exists "$LEGACY_UNIT_PATH"; then
    _legacy_expected=$(mktemp "${TMPDIR:-/tmp}/opentendril-legacy-unit.XXXXXX") || die "cannot create a temporary legacy-unit comparison"
    render_legacy_tendril_unit "$_legacy_expected"
    if cmp -s "$LEGACY_UNIT_PATH" "$_legacy_expected"; then
      rm -f "$_legacy_expected"
      legacy_migration=1
      return 0
    fi
    rm -f "$_legacy_expected"
    die "cannot upgrade: ${LEGACY_UNIT_PATH} is present but is not a known OpenTendril legacy unit. Ambiguous or modified administrator state fails closed before mutation."
  fi
  die "cannot upgrade: neither ${UNIT_PATH} nor ${LEGACY_UNIT_PATH} exists. This does not appear to be a governed host."
}

require_existing_tendril_principal() {
  _pw=$(passwd_entry "$STEM_USER" || true)
  if [ -z "$_pw" ]; then
    die "cannot upgrade: ${STEM_USER} account does not exist. Is this a governed host?"
  fi
  parse_passwd_line "$_pw"
  tendril_uid=$pw_uid
  case "$tendril_uid" in
    ''|*[!0-9]*) die "cannot upgrade: ${STEM_USER} account has an unusable uid" ;;
  esac
  if [ "$tendril_uid" -eq 0 ]; then
    die "cannot upgrade: ${STEM_USER} uid is 0. The Stem must remain an unprivileged principal."
  fi
  if [ "$tendril_uid" -lt 1000 ]; then
    die "cannot upgrade: ${STEM_USER} uid ${tendril_uid} is a system account. Is this a governed host?"
  fi
  if [ "$pw_home" != "$STEM_HOME" ]; then
    die "cannot upgrade: ${STEM_USER} account has home ${pw_home}, expected ${STEM_HOME}"
  fi
  fs_is_dir "$STEM_HOME" || die "cannot upgrade: ${STEM_HOME} is missing"
  _owner=$(fs_owner "$STEM_HOME") || die "cannot determine owner of ${STEM_HOME}"
  if [ "$_owner" != "$STEM_USER" ]; then
    die "cannot upgrade: ${STEM_HOME} is owned by ${_owner}, expected ${STEM_USER}"
  fi
  _hash=$(shadow_hash "$STEM_USER") || die "cannot upgrade: cannot read the ${STEM_USER} shadow entry"
  if ! password_is_locked "$_hash"; then
    die "cannot upgrade: ${STEM_USER} account has an interactive password; the Stem principal must remain locked and non-interactive"
  fi
}

require_pollinator_separated_from_stem() {
  _groups=$(id -Gn "$pollinator_user") || die "cannot read groups for ${pollinator_user}"
  for _g in $_groups; do
    if [ "$_g" = "$STEM_USER" ]; then
      die "cannot upgrade: Pollinator-hosting account ${pollinator_user} is in group ${STEM_USER}, so it can write the Stem resolution path. Remove that group membership. Governed upgrade will not rewrite group membership."
    fi
  done
}

require_protected_stem_binary() {
  fs_exists "$STEM_BIN" || die "cannot upgrade: protected Stem binary ${STEM_BIN} is missing"
  _kind=$(stat -c '%F' "$STEM_BIN" 2>/dev/null) || die "cannot upgrade: cannot stat ${STEM_BIN}"
  [ "$_kind" = "regular file" ] || die "cannot upgrade: protected Stem binary ${STEM_BIN} is not a regular file"
  _owner=$(fs_owner "$STEM_BIN") || die "cannot determine owner of ${STEM_BIN}"
  [ "$_owner" = "$STEM_USER" ] || die "cannot upgrade: ${STEM_BIN} is owned by ${_owner}, expected ${STEM_USER}"
  _group=$(fs_group "$STEM_BIN") || die "cannot determine group of ${STEM_BIN}"
  [ "$_group" = "$STEM_USER" ] || die "cannot upgrade: ${STEM_BIN} group is ${_group}, expected ${STEM_USER}"
  _mode=$(fs_mode "$STEM_BIN") || die "cannot determine mode of ${STEM_BIN}"
  case "$_mode" in
    750|0750) ;;
    *)
      die "cannot upgrade: ${STEM_BIN} mode is ${_mode}, expected 0750"
      ;;
  esac
}

inspect_pollinator_privilege_readonly() {
  observe_pollinator_privilege || die "cannot upgrade: failed to read sudo policy for ${pollinator_user}; refusing to classify the P2 posture"
}

verify_existing_tendril_rootless_docker() {
  _runtime="/run/user/${tendril_uid}"
  if ! fs_exists "$_runtime"; then
    die "cannot upgrade: ${STEM_USER} runtime directory ${_runtime} is missing. Governed upgrade will not create it or start a user session."
  fi
  fs_is_dir "$_runtime" || die "cannot upgrade: ${_runtime} is not a directory"
  _runtime_owner=$(fs_owner "$_runtime") || die "cannot upgrade: cannot determine owner of ${_runtime}"
  if [ "$_runtime_owner" != "$STEM_USER" ]; then
    die "cannot upgrade: ${_runtime} is owned by ${_runtime_owner}, expected ${STEM_USER}. Governed upgrade will not take ownership of the runtime directory."
  fi
  if unit_is_active docker.service; then
    die "cannot upgrade: system docker.service is active (rootful). Governed upgrade will not disable, remove, or repurpose a foreign rootful Docker daemon."
  fi
  if unit_is_active docker.socket; then
    die "cannot upgrade: system docker.socket is active (rootful). Governed upgrade will not disable, remove, or repurpose a foreign rootful Docker socket."
  fi
  if unit_is_enabled docker.service || unit_is_enabled docker.socket; then
    die "cannot upgrade: system docker.service or docker.socket is enabled. That is a rootful boot path. Governed upgrade will not disable or repurpose it."
  fi
  if rootful_cli_usable; then
    die "cannot upgrade: a usable rootful Docker daemon answered docker info. Governed upgrade will not take over a foreign rootful Docker posture."
  fi
  command -v docker >/dev/null 2>&1 || die "cannot upgrade: docker CLI is missing; cannot prove the ${STEM_USER} rootless daemon. Governed upgrade will not install Docker."
  _opts=$(tendril_docker_opts) || die "cannot upgrade: failed to query the ${STEM_USER} Docker daemon at unix://${_runtime}/docker.sock. Governed upgrade will not install, start, or repair Docker."
  case "$_opts" in
    *rootless*) ;;
    *)
      die "cannot upgrade: ${STEM_USER} Docker daemon is not rootless (SecurityOptions: ${_opts}). Governed upgrade will not reconfigure Docker."
      ;;
  esac
}

install_governed_upgrade() {
  require_governed_upgrade_platform
  acquire_upgrade_transaction_lock
  require_cmd cat
  require_cmd stat
  require_cmd getent
  require_cmd install
  require_cmd systemctl
  require_cmd cmp
  require_cmd id
  require_cmd sudo
  require_cmd env
  require_cmd git
  require_cmd python3

  governed_upgrade_started=0
  governed_upgrade_finished=0
  governed_upgrade_rolled_back=0
  rollback_failed=0
  rollback_had_baseline=0
  rollback_had_legacy=0
  rollback_had_admin_upgrade=0
  rollback_had_pollinator_account=0
  rollback_had_posture_file=0
  rollback_greenhouse_state_captured=0
  legacy_migration=0
  admin_override=0
  was_active=0
  stem_work_admission_attempted=0
  stem_work_admission_token=""
  upgrade_mcp=0
  mcp_dest=""
  upgrade_failed_msg=""

  require_existing_tendril_principal
  require_protected_stem_binary
  refuse_full_posture_change
  if [ -z "$pollinator_user" ]; then
    die "--governed-upgrade requires --pollinator-user <account>. Direct root execution cannot identify the Pollinator-hosting account."
  fi
  resolve_pollinator
  require_pollinator_separated_from_stem
  inspect_pollinator_privilege_readonly
  refuse_pending_upgrade

  mcp_dest="${pollinator_home}/.local/bin/tendril-mcp"
  if fs_exists "$mcp_dest"; then
    _mcp_kind=$(stat -c '%F' "$mcp_dest" 2>/dev/null) || die "cannot upgrade: cannot stat ${mcp_dest}"
    [ "$_mcp_kind" = "regular file" ] || die "cannot upgrade: ${mcp_dest} exists and is not a regular file"
    upgrade_mcp=1
  fi

  archive="${ARCHIVE_PREFIX}-${os}-${arch}.tar.gz"
  classify_upgrade_service_layout
  validate_effective_service
  upgrade_port=$(resolve_upgrade_port) || die "cannot preserve the existing effective Stem port"
  verify_existing_tendril_rootless_docker
  prepare_upgrade_workdir

  obtain_verified_archive
  extract_member tendril
  staged_tendril_version=$(verify_binary_version "${workdir}/tendril" tendril)
  if [ "$upgrade_mcp" -eq 1 ]; then
    extract_member tendril-mcp
    staged_mcp_version=$(verify_binary_version "${workdir}/tendril-mcp" tendril-mcp)
  fi
  pin_governed_release
  obtain_upgrade_entrypoint
  obtain_verified_greenhouse_archive

  capture_upgrade_administration_state
  capture_pollinator_account_state
  capture_full_posture_state
  cp -a "$STEM_BIN" "${workdir}/rollback/tendril" || die "failed to capture the protected Stem binary for rollback"
	rollback_tendril_version=$(query_tendril_version "${workdir}/rollback/tendril") || die "protected rollback Stem binary has no stable version identity"
  if [ "$upgrade_mcp" -eq 1 ]; then
    cp -a "$mcp_dest" "${workdir}/rollback/tendril-mcp" || die "failed to capture tendril-mcp for rollback"
  fi
  if fs_exists "$UNIT_PATH"; then
    cp -a "$UNIT_PATH" "${workdir}/rollback/baseline.service" || die "failed to capture the release-owned unit for rollback"
    rollback_had_baseline=1
  fi
  if fs_exists "$LEGACY_UNIT_PATH"; then
    cp -a "$LEGACY_UNIT_PATH" "${workdir}/rollback/legacy.service" || die "failed to capture ${LEGACY_UNIT_PATH} for rollback"
    rollback_had_legacy=1
  fi
  capture_greenhouse_rollback_state

  if systemctl is-active --quiet tendril.service; then
    was_active=1
  fi

  if [ "$was_active" -eq 1 ]; then
    stem_work_admission_attempted=1
    request_stem_work_admission close || die "active work prevents upgrade or Stem work admission could not be quiesced"
  fi

  posture_class=$POSTURE_FULL
  governed_upgrade_started=1
  write_upgrade_journal
  load_verified_greenhouse_image
  if [ "$was_active" -eq 1 ]; then
    systemctl stop tendril.service </dev/null || rollback_and_die "failed to stop tendril.service"
  fi

  mkdir -p "/usr/local/lib/systemd/system" || rollback_and_die "failed to create /usr/local/lib/systemd/system"
  render_release_tendril_unit "${workdir}/tendril.service" "$upgrade_port"
  install -m 0644 "${workdir}/tendril.service" "$UNIT_PATH" </dev/null || rollback_and_die "failed to install ${UNIT_PATH}"
  if [ "$legacy_migration" -eq 1 ]; then
    rm -f "$LEGACY_UNIT_PATH" || rollback_and_die "failed to remove the migrated ${LEGACY_UNIT_PATH}"
  fi

  systemctl daemon-reload </dev/null || rollback_and_die "systemctl daemon-reload failed"
  validate_effective_service
  validate_effective_port

  install -o "$STEM_USER" -g "$STEM_USER" -m 0750 "${workdir}/tendril" "$STEM_BIN" </dev/null || rollback_and_die "failed to replace the protected Stem binary"
  if [ "$upgrade_mcp" -eq 1 ]; then
    _pgrp=$(id -gn "$pollinator_user") || _pgrp=$pollinator_user
    install -o "$pollinator_user" -g "$_pgrp" -m 0755 "${workdir}/tendril-mcp" "$mcp_dest" </dev/null || rollback_and_die "failed to replace tendril-mcp"
  fi

  write_full_posture_file || rollback_and_die "failed to record the full deployment posture"

  if [ "$was_active" -eq 1 ]; then
    systemctl start tendril.service </dev/null || rollback_and_die "failed to restart tendril.service"
  fi
	if ! verify_post_restart "$POSTURE_FULL" "$staged_tendril_version" candidate present "$was_active" "${workdir}/tendril"; then
		rollback_and_die "$(post_restart_failure_message)"
	fi

  install_greenhouse_wrapper
  record_pollinator_account
  install_native_upgrade_entrypoint || rollback_and_die "failed to install the root-controlled native upgrade entrypoint"

  clear_upgrade_journal || rollback_and_die "failed to clear the completed upgrade transaction marker"
  governed_upgrade_finished=1

  printf '\n'
  printf 'OpenTendril governed upgrade completed.\n'
  printf '\n'
  printf 'Installed:\n'
  printf '  %s (%s)\n' "$STEM_BIN" "$staged_tendril_version"
  if [ "$upgrade_mcp" -eq 1 ]; then
    printf '  %s (%s)\n' "$mcp_dest" "$staged_mcp_version"
  else
    printf '  tendril-mcp: absent at %s (not created)\n' "$mcp_dest"
  fi
  printf '\n'
  printf 'Release-owned baseline:\n'
  printf '  %s\n' "$UNIT_PATH"
  printf 'Greenhouse image:\n'
  printf '  %s (verified release artifact; optional, not started)\n' "$expected_image"
  printf 'Greenhouse lifecycle:\n'
  printf '  %s (start|stop|restart|status|check|address)\n' "$GREENHOUSE_WRAPPER"
  if [ "$admin_override" -eq 1 ]; then
    printf '\n'
    printf 'Administrator full-unit override preserved (shadows the release baseline):\n'
    printf '  %s\n' "$LEGACY_UNIT_PATH"
  elif [ "$legacy_migration" -eq 1 ]; then
    printf '\n'
    printf 'Known legacy unit migrated from %s to %s.\n' "$LEGACY_UNIT_PATH" "$UNIT_PATH"
  fi
  if fs_is_dir "/etc/systemd/system/tendril.service.d"; then
    printf '\n'
    printf 'Administrator drop-ins preserved:\n'
    printf '  /etc/systemd/system/tendril.service.d\n'
  fi
  printf '\n'
  printf 'This upgrade did not run tendril init and did not reinitialize durable Stem state.\n'
  printf 'The host retains its P1-P5 governed posture.\n'
  printf 'This upgrade does not qualify this Ubuntu release for fresh governed installation.\n'
  printf 'Fresh governed installation admits Ubuntu 24.04 LTS and Ubuntu 26.04 LTS, linux/amd64, systemd, and rootless Docker.\n'
  printf 'Ubuntu 26.04 LTS is not qualified until a fresh-host record exists.\n'
}

main() {
  parse_args "$@"
  if [ "$recovery_contract" -eq 1 ]; then
    [ -z "$recovery_transaction_path" ] && [ "$governed" -eq 0 ] && [ "$governed_upgrade" -eq 0 ] &&
      [ "$governed_remote_git" -eq 0 ] && [ "$governed_remote_git_upgrade" -eq 0 ] &&
      [ -z "$pollinator_user" ] && [ -z "$version" ] || die "--recovery-contract cannot be combined with other options"
    printf 'opentendril-upgrade-recovery-v2\n'
    return
  fi
  if [ -n "$recovery_transaction_path" ]; then
    [ "$governed" -eq 0 ] && [ "$governed_upgrade" -eq 0 ] && [ "$governed_remote_git" -eq 0 ] &&
      [ "$governed_remote_git_upgrade" -eq 0 ] && [ -z "$pollinator_user" ] && [ -z "$version" ] ||
      die "--recover-upgrade cannot be combined with install or posture options"
    if [ "$recovery_transaction_path" = __ACTIVE__ ]; then
      recover_pending_upgrade
    else
      recover_pending_upgrade "$recovery_transaction_path"
    fi
    return
  fi
  if [ "$want_help" -eq 1 ]; then
    usage
    exit 0
  fi
  _posture_modes=0
  if [ "$governed" -eq 1 ]; then
    _posture_modes=$((_posture_modes + 1))
  fi
  if [ "$governed_upgrade" -eq 1 ]; then
    _posture_modes=$((_posture_modes + 1))
  fi
  if [ "$governed_remote_git" -eq 1 ]; then
    _posture_modes=$((_posture_modes + 1))
  fi
  if [ "$governed_remote_git_upgrade" -eq 1 ]; then
    _posture_modes=$((_posture_modes + 1))
  fi
  if [ "$_posture_modes" -gt 1 ]; then
    die "--governed, --governed-upgrade, --governed-remote-git, and --governed-remote-git-upgrade are mutually exclusive"
  fi
  if [ "$governed_remote_git" -eq 1 ] || [ "$governed_remote_git_upgrade" -eq 1 ]; then
    if [ -n "$pollinator_user" ]; then
      die "--pollinator-user is not valid with the remote-git posture. Remote-git does not create or use a local Pollinator-hosting account."
    fi
  fi
  if [ "$governed" -eq 1 ]; then
    install_governed
    return
  fi
  if [ "$governed_upgrade" -eq 1 ]; then
    install_governed_upgrade
    return
  fi
  if [ "$governed_remote_git" -eq 1 ]; then
    install_remote_git
    return
  fi
  if [ "$governed_remote_git_upgrade" -eq 1 ]; then
    install_remote_git_upgrade
    return
  fi
  if [ -n "$pollinator_user" ]; then
    die "--pollinator-user is only valid with --governed or --governed-upgrade"
  fi
  install_local
}


main "$@"
