#!/bin/sh
# File: scripts/tendril-upgrade.sh
# Purpose: Run the root-controlled stable-release upgrade and recover an
#   interrupted installer transaction through its recorded recovery contract.
#
# Security and scope:
#   Validates the administrative entrypoint and protected filesystem boundary,
#   verifies the retained version-1 recovery installer against its recorded
#   checksum, and preserves recovery state when recovery cannot be completed.
#   If the retained installer fails, this script independently verifies the
#   current stable-release installer before re-entering the existing recovery
#   flow. It does not alter retained installers or checksum metadata.
#
# Usage:
#   sudo tendril upgrade
#
# Revision history:
#   2026-12-23 - Document the guarded upgrade and interrupted-recovery flow.

set -eu

STEM_HOME=/home/tendril
STEM_BIN=/home/tendril/.local/bin/tendril
POSTURE_FILE=/home/tendril/.tendril/deployment-posture
POLLINATOR_FILE=/etc/opentendril/pollinator-account
UPGRADE_STATE_DIR=/var/lib/opentendril-upgrade
UPGRADE_ACTIVE_MARKER=/var/lib/opentendril-upgrade/active
ADMIN_PATH=/usr/local/sbin/tendril
RELEASE_ROOT=https://github.com/opentendril/opentendril/releases/download
PATH=/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin
export PATH

fail() {
  printf 'tendril upgrade: %s\n' "$*" >&2
  exit 1
}

usage() {
  printf 'Usage: sudo tendril upgrade\n' >&2
  exit 2
}

[ "$#" -eq 1 ] && [ "$1" = upgrade ] || usage
[ "$(id -u)" = 0 ] || fail "requires root; invoke 'sudo tendril upgrade'"

resolved_self=$(readlink -f -- "$0") || fail 'cannot resolve the administrative entrypoint'
[ "$resolved_self" = "$ADMIN_PATH" ] || fail "entrypoint resolved to ${resolved_self}; expected ${ADMIN_PATH}"
[ "$(command -v tendril)" = "$ADMIN_PATH" ] || fail "sudo PATH does not resolve tendril to ${ADMIN_PATH}; use the root-controlled secure PATH"

for trusted_dir in /usr /usr/local /usr/local/sbin; do
  [ ! -L "$trusted_dir" ] || fail "executable resolution path contains a symlink: ${trusted_dir}"
  [ -d "$trusted_dir" ] && [ "$(stat -c '%U:%G' "$trusted_dir")" = root:root ] ||
    fail "executable resolution directory is not root-controlled: ${trusted_dir}"
  case "$(stat -c '%A' "$trusted_dir" | cut -c6,9)" in *w*) fail "executable resolution directory is group/world writable: ${trusted_dir}" ;; esac
done
[ ! -L "$ADMIN_PATH" ] || fail "${ADMIN_PATH} is a symlink"
[ "$(stat -c '%U:%G:%a' "$ADMIN_PATH" 2>/dev/null || true)" = root:root:755 ] ||
  fail "${ADMIN_PATH} must be a root-owned regular executable with mode 0755"
[ -f "$ADMIN_PATH" ] || fail "${ADMIN_PATH} is not a regular file"

if [ -L "$UPGRADE_STATE_DIR" ]; then
  fail 'upgrade recovery state directory is a symlink; contact the Botanist before retrying'
fi
if [ -e "$UPGRADE_STATE_DIR" ]; then
  [ -d "$UPGRADE_STATE_DIR" ] && [ "$(stat -c '%U:%G:%a' "$UPGRADE_STATE_DIR")" = root:root:700 ] ||
    fail 'upgrade recovery state directory is not protected; contact the Botanist before retrying'
fi

if [ -e "$UPGRADE_ACTIVE_MARKER" ] || [ -L "$UPGRADE_ACTIVE_MARKER" ]; then
  [ ! -L "$UPGRADE_ACTIVE_MARKER" ] && [ -f "$UPGRADE_ACTIVE_MARKER" ] &&
    [ "$(stat -c '%U:%G:%a' "$UPGRADE_ACTIVE_MARKER")" = root:root:600 ] ||
    fail 'interrupted upgrade marker is not protected; contact the Botanist before retrying'
  transaction=$(cat "$UPGRADE_ACTIVE_MARKER") || fail 'cannot read interrupted upgrade marker'
  case "$transaction" in
    "$UPGRADE_STATE_DIR"/transaction.*)
      transaction_name=${transaction#"$UPGRADE_STATE_DIR"/}
      case "$transaction_name" in ''|*/*) fail 'interrupted upgrade marker contains an invalid transaction path' ;; esac
      ;;
    *) fail 'interrupted upgrade marker contains an invalid transaction path' ;;
  esac
  [ -d "$transaction" ] && [ ! -L "$transaction" ] && [ "$(stat -c '%U:%G:%a' "$transaction")" = root:root:700 ] ||
    fail "interrupted upgrade recovery material is missing or unsafe: ${transaction}"
  recovery_installer="$transaction/recovery-install.sh"
  checksums_path="$transaction/checksums.txt"
  [ -f "$checksums_path" ] && [ ! -L "$checksums_path" ] &&
    [ "$(stat -c '%U:%G' "$checksums_path" 2>/dev/null || true)" = root:root ] ||
    fail 'interrupted upgrade checksum metadata is missing or unsafe'
  [ -f "$recovery_installer" ] && [ ! -L "$recovery_installer" ] &&
    [ "$(stat -c '%U:%G:%a' "$recovery_installer")" = root:root:600 ] ||
    fail "interrupted upgrade recovery installer is missing or unsafe: ${recovery_installer}"
  expected=$(awk '$2 == "install.sh" {count++; hash=$1} END {if (count != 1 || length(hash) != 64 || hash ~ /[^0-9a-fA-F]/) exit 1; print tolower(hash)}' \
    "$checksums_path") || fail 'interrupted upgrade checksum metadata is invalid'
  printf '%s  %s\n' "$expected" "$recovery_installer" | sha256sum --check --status ||
    fail 'interrupted upgrade recovery installer failed SHA-256 verification'
  if env -i PATH=/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin HOME=/root TMPDIR=/var/tmp LANG=C LC_ALL=C \
    /bin/sh "$recovery_installer" --recover-upgrade "$transaction"; then
    exit 0
  fi

  printf 'Retained installer did not complete recovery; checking the independently verified current release installer.\n' >&2
  corrected_workdir=$(mktemp -d /var/tmp/opentendril-recovery.XXXXXX) ||
    fail "cannot stage an independent recovery installer; protected recovery material remains at ${transaction}"
  chmod 0700 "$corrected_workdir" || fail 'cannot protect independent recovery staging directory'
  [ "$(stat -c '%U:%G:%a' "$corrected_workdir")" = root:root:700 ] ||
    fail 'independent recovery staging directory is not protected'
  trap 'rm -rf "$corrected_workdir"' EXIT
  trap 'rm -rf "$corrected_workdir"; exit 1' HUP INT TERM
  latest_url=$(curl --proto '=https' --proto-redir '=https' --tlsv1.2 --max-redirs 5 --connect-timeout 5 --max-time 20 -fsSL -o /dev/null -w '%{url_effective}' \
    https://github.com/opentendril/opentendril/releases/latest) ||
    fail "stable release discovery failed during interrupted recovery; protected recovery material remains at ${transaction}"
  case "$latest_url" in
    https://github.com/opentendril/opentendril/releases/tag/v*) corrected_tag=${latest_url##*/} ;;
    *) fail "latest release metadata did not resolve to the canonical stable release page; protected recovery material remains at ${transaction}" ;;
  esac
  printf '%s\n' "$corrected_tag" | grep -Eq '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' ||
    fail "latest release tag is not a numeric stable version; protected recovery material remains at ${transaction}"
  curl --proto '=https' --proto-redir '=https' --tlsv1.2 --max-redirs 5 --connect-timeout 5 --max-time 120 -fsSL \
    -o "$corrected_workdir/checksums.txt" "$RELEASE_ROOT/$corrected_tag/checksums.txt" ||
    fail "could not download current release checksums; protected recovery material remains at ${transaction}"
  curl --proto '=https' --proto-redir '=https' --tlsv1.2 --max-redirs 5 --connect-timeout 5 --max-time 120 -fsSL \
    -o "$corrected_workdir/install.sh" "$RELEASE_ROOT/$corrected_tag/install.sh" ||
    fail "could not download current release installer; protected recovery material remains at ${transaction}"
  chmod 0600 "$corrected_workdir/checksums.txt" "$corrected_workdir/install.sh" ||
    fail 'could not protect the independently downloaded recovery installer'
  corrected_expected=$(awk '$2 == "install.sh" {count++; hash=$1} END {if (count != 1 || length(hash) != 64 || hash ~ /[^0-9a-fA-F]/) exit 1; print tolower(hash)}' \
    "$corrected_workdir/checksums.txt") ||
    fail "current release checksum metadata is invalid; protected recovery material remains at ${transaction}"
  [ "$corrected_expected" != "$expected" ] ||
    fail "current release installer is not independent from the retained installer; protected recovery material remains at ${transaction}"
  printf '%s  %s\n' "$corrected_expected" "$corrected_workdir/install.sh" | sha256sum --check --status ||
    fail "current release installer failed SHA-256 verification; protected recovery material remains at ${transaction}"
  corrected_contract=$(env -i PATH=/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin HOME=/root TMPDIR=/var/tmp LANG=C LC_ALL=C \
    /bin/sh "$corrected_workdir/install.sh" --recovery-contract) ||
    fail "current release installer does not expose the corrected recovery contract; protected recovery material remains at ${transaction}"
  [ "$corrected_contract" = opentendril-upgrade-recovery-v2 ] ||
    fail "current release installer does not contain the corrected recovery contract; protected recovery material remains at ${transaction}"
  printf 'Verified corrected recovery contract; retrying the existing recovery transaction.\n' >&2
  if env -i PATH=/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin HOME=/root TMPDIR=/var/tmp LANG=C LC_ALL=C \
    /bin/sh "$corrected_workdir/install.sh" --recover-upgrade "$transaction"; then
    rm -rf "$corrected_workdir"
    exit 0
  fi
  rm -rf "$corrected_workdir"
  fail "interrupted upgrade recovery did not complete with the retained or independently verified corrected installer; protected recovery material remains at ${transaction}"
fi

[ ! -L "$POSTURE_FILE" ] && [ -f "$POSTURE_FILE" ] || fail 'deployment posture evidence is missing or unsafe'
[ "$(stat -c '%U:%G:%a' "$POSTURE_FILE")" = tendril:tendril:600 ] ||
  fail 'deployment posture evidence is not protected by the Stem principal'
posture=$(cat "$POSTURE_FILE")
case "$posture" in
  remote-git|full) ;;
  *) fail "deployment posture is ambiguous (${posture:-empty}); refusing upgrade" ;;
esac

effective=$(systemctl show tendril.service --property=User,Group,WorkingDirectory,ExecStart,Environment 2>/dev/null) ||
  fail 'cannot prove the effective tendril.service configuration'
printf '%s\n' "$effective" | grep -Fq 'User=tendril' || fail 'effective service user is not tendril'
printf '%s\n' "$effective" | grep -Fq 'Group=tendril' || fail 'effective service group is not tendril'
printf '%s\n' "$effective" | grep -Fq 'WorkingDirectory=/home/tendril' || fail 'effective service working directory is not canonical'
printf '%s\n' "$effective" | grep -Fq 'ExecStart=/home/tendril/.local/bin/tendril serve' ||
  printf '%s\n' "$effective" | grep -Fq 'argv[]=/home/tendril/.local/bin/tendril serve' ||
  fail 'effective service executable is not the protected Stem binary'

installer_mode=
pollinator_user=
case "$posture" in
  remote-git)
    printf '%s\n' "$effective" | grep -Fq 'TENDRIL_DEPLOYMENT_POSTURE=remote-git' ||
      fail 'remote-git posture file and effective service disagree'
    if printf '%s\n' "$effective" | grep -Fq 'DOCKER_HOST='; then
      fail 'remote-git service contains a Docker host override'
    fi
    installer_mode=--governed-remote-git-upgrade
    ;;
  full)
    printf '%s\n' "$effective" | grep -Fq 'TENDRIL_DEPLOYMENT_POSTURE=remote-git' &&
      fail 'full posture evidence conflicts with the effective service'
    [ ! -L "$POLLINATOR_FILE" ] && [ -f "$POLLINATOR_FILE" ] ||
      fail 'full governed posture has no trusted Pollinator account record; bootstrap once with the verified installer and --pollinator-user'
    [ "$(stat -c '%U:%G:%a' "$POLLINATOR_FILE")" = root:root:600 ] ||
      fail 'Pollinator account record is not root-owned mode 0600'
    IFS= read -r pollinator_user < "$POLLINATOR_FILE" || true
    case "$pollinator_user" in
      ''|*[!a-zA-Z0-9_.-]*) fail 'Pollinator account record is malformed' ;;
    esac
    account=$(getent passwd "$pollinator_user") || fail 'recorded Pollinator account no longer exists'
    account_uid=$(printf '%s\n' "$account" | cut -d: -f3)
    account_home=$(printf '%s\n' "$account" | cut -d: -f6)
    case "$account_uid" in ''|*[!0-9]*) fail 'recorded Pollinator account has an invalid uid' ;; esac
    [ "$account_uid" -ge 1000 ] && [ "$pollinator_user" != root ] && [ "$pollinator_user" != tendril ] ||
      fail 'recorded Pollinator account is not an ordinary non-Stem principal'
    [ -n "$account_home" ] && [ -d "$account_home" ] || fail 'recorded Pollinator home is missing'
    installer_mode=--governed-upgrade
    ;;
esac

version_output=$(runuser -u tendril -- env -i HOME="$STEM_HOME" USER=tendril LOGNAME=tendril PATH=/usr/bin:/bin \
  "$STEM_BIN" --version 2>/dev/null) || fail 'cannot read the installed Stem version as the unprivileged Stem principal'
case "$version_output" in
  'tendril '*) installed_version=${version_output#tendril } ;;
  *) fail 'installed Stem returned an invalid version identity' ;;
esac
printf '%s\n' "$installed_version" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' ||
  fail 'installed Stem is a development or invalid version; automatic upgrade is refused'

latest_url=$(curl --proto '=https' --proto-redir '=https' --tlsv1.2 --max-redirs 5 --connect-timeout 5 --max-time 20 -fsSL -o /dev/null -w '%{url_effective}' \
  https://github.com/opentendril/opentendril/releases/latest) ||
  fail 'stable release discovery failed; the installation was not changed'
case "$latest_url" in
  https://github.com/opentendril/opentendril/releases/tag/v*) tag=${latest_url##*/} ;;
  *) fail 'latest release metadata did not resolve to the canonical stable release page' ;;
esac
printf '%s\n' "$tag" | grep -Eq '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' ||
  fail 'latest release tag is not a numeric stable version'
latest_version=${tag#v}
printf 'Installed Stem: %s\nLatest stable: %s\nDeployment posture: %s\n' "$installed_version" "$latest_version" "$posture"
greatest=$(printf '%s\n%s\n' "$installed_version" "$latest_version" | sort -V | tail -n 1)
if [ "$greatest" != "$latest_version" ] || [ "$installed_version" = "$latest_version" ]; then
  printf 'OpenTendril is already current; no deployment files were changed.\n'
  exit 0
fi

[ -t 0 ] || fail 'upgrade requires an interactive terminal for explicit Botanist confirmation'
printf 'Upgrade the %s Stem from %s to %s? Type upgrade to continue: ' "$posture" "$installed_version" "$latest_version" >/dev/tty
IFS= read -r confirmation </dev/tty || fail 'confirmation could not be read; no deployment files were changed'
[ "$confirmation" = upgrade ] || {
  printf 'Upgrade declined; no deployment files were changed.\n'
  exit 0
}

workdir=$(mktemp -d /var/tmp/opentendril-upgrade.XXXXXX) || fail 'cannot create a protected staging directory'
chmod 0700 "$workdir" || fail 'cannot protect the staging directory'
trap 'rm -rf "$workdir"' EXIT
trap 'rm -rf "$workdir"; exit 1' HUP INT TERM
curl --proto '=https' --proto-redir '=https' --tlsv1.2 --max-redirs 5 --connect-timeout 5 --max-time 120 -fsSL -o "$workdir/checksums.txt" \
  "$RELEASE_ROOT/$tag/checksums.txt" || fail 'could not download release checksums'
curl --proto '=https' --proto-redir '=https' --tlsv1.2 --max-redirs 5 --connect-timeout 5 --max-time 120 -fsSL -o "$workdir/install.sh" \
  "$RELEASE_ROOT/$tag/install.sh" || fail 'could not download the pinned installer'
expected=$(awk '$2 == "install.sh" {count++; hash=$1} END {if (count != 1 || length(hash) != 64 || hash ~ /[^0-9a-fA-F]/) exit 1; print tolower(hash)}' \
  "$workdir/checksums.txt") || fail 'release checksum metadata is invalid'
printf '%s  %s\n' "$expected" "$workdir/install.sh" | sha256sum --check --status ||
  fail 'installer SHA-256 verification failed'

set -- "$installer_mode" --version "$tag"
if [ "$posture" = full ]; then
  set -- "$@" --pollinator-user "$pollinator_user"
fi
printf 'Verified pinned installer; starting the existing governed upgrade procedure.\n'
env -i PATH=/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin HOME=/root TMPDIR=/var/tmp LANG=C LC_ALL=C \
  /bin/sh "$workdir/install.sh" "$@" || fail 'installer reported failure; review its rollback diagnostics before retrying'

new_version=$(runuser -u tendril -- env -i HOME="$STEM_HOME" USER=tendril LOGNAME=tendril PATH=/usr/bin:/bin \
  "$STEM_BIN" --version 2>/dev/null) || fail 'updated Stem version could not be verified'
[ "$new_version" = "tendril $latest_version" ] || fail "updated Stem identity is ${new_version}; expected tendril ${latest_version}"
printf 'Upgrade completed and installed Stem identity verified: %s.\n' "$new_version"
