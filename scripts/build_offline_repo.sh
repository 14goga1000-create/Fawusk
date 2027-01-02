#!/usr/bin/env bash
# Builds an offline dnf/yum repository for the Fawusk RPM (school/Red OS style install).
#
# Usage:
#   scripts/build_offline_repo.sh [options] <Fawusk-1.4-linux-x64.rpm> <SHA256SUMS.txt>
#
# Options:
#   --out DIR          Output root directory (default: offline-repo)
#   --distro-dir NAME  Repository subdirectory name (default: redos)
#   --repo-path PATH   Path where the repository will be mounted on the target machine
#                      (default: /opt/fawusk-repo); written into fawusk.repo baseurl=file://...
#   --gpg-key FILE     Public ASCII-armored GPG key to include; sets gpgcheck=1 and gpgkey=...
#                      Without it the repository uses gpgcheck=0 (unsigned RC1 RPM).
#
# Requires createrepo_c or createrepo. Verifies the RPM SHA-256 against SHA256SUMS.txt.
set -euo pipefail

usage() {
  sed -n '3,18p' "$0" | sed 's/^# \{0,1\}//'
}

fail() {
  echo "build_offline_repo: $*" >&2
  exit 1
}

OUT_ROOT="offline-repo"
DISTRO_DIR="redos"
REPO_PATH="/opt/fawusk-repo"
GPG_KEY=""
POSITIONAL=()

while [ "$#" -gt 0 ]; do
  case "$1" in
    --out)
      [ "$#" -ge 2 ] || fail "--out requires a value"
      OUT_ROOT="$2"
      shift 2
      ;;
    --out=*)
      OUT_ROOT="${1#*=}"
      shift
      ;;
    --distro-dir)
      [ "$#" -ge 2 ] || fail "--distro-dir requires a value"
      DISTRO_DIR="$2"
      shift 2
      ;;
    --distro-dir=*)
      DISTRO_DIR="${1#*=}"
      shift
      ;;
    --repo-path)
      [ "$#" -ge 2 ] || fail "--repo-path requires a value"
      REPO_PATH="$2"
      shift 2
      ;;
    --repo-path=*)
      REPO_PATH="${1#*=}"
      shift
      ;;
    --gpg-key)
      [ "$#" -ge 2 ] || fail "--gpg-key requires a value"
      GPG_KEY="$2"
      shift 2
      ;;
    --gpg-key=*)
      GPG_KEY="${1#*=}"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    --)
      shift
      while [ "$#" -gt 0 ]; do POSITIONAL+=("$1"); shift; done
      ;;
    -*)
      fail "unknown option: $1"
      ;;
    *)
      POSITIONAL+=("$1")
      shift
      ;;
  esac
done

if [ "${#POSITIONAL[@]}" -ne 2 ]; then
  usage >&2
  exit 2
fi

[ -n "$OUT_ROOT" ] || fail "--out must not be empty"
case "$DISTRO_DIR" in
  ""|"."|".."|*/*|*\\*|*$'\n'*|*$'\r'*)
    fail "invalid --distro-dir: $DISTRO_DIR"
    ;;
esac

RPM_FILE="${POSITIONAL[0]}"
SUMS_FILE="${POSITIONAL[1]}"
[ -f "$RPM_FILE" ] || fail "RPM not found: $RPM_FILE"
[ -f "$SUMS_FILE" ] || fail "SHA256SUMS not found: $SUMS_FILE"
case "$RPM_FILE" in
  *.rpm) ;;
  *) fail "expected a .rpm file: $RPM_FILE" ;;
esac

if command -v createrepo_c >/dev/null 2>&1; then
  CREATEREPO="createrepo_c"
elif command -v createrepo >/dev/null 2>&1; then
  CREATEREPO="createrepo"
else
  fail "createrepo_c or createrepo is required"
fi
command -v sha256sum >/dev/null 2>&1 || fail "sha256sum is required"
command -v tar >/dev/null 2>&1 || fail "tar is required"

RPM_NAME="$(basename "$RPM_FILE")"
case "$RPM_NAME" in
  *$'\n'*|*$'\r'*) fail "invalid RPM file name" ;;
esac
RPM_DIR="$(cd "$(dirname "$RPM_FILE")" && pwd)"
RPM_FILE="$RPM_DIR/$RPM_NAME"
SUMS_NAME="$(basename "$SUMS_FILE")"
SUMS_DIR="$(cd "$(dirname "$SUMS_FILE")" && pwd)"
SUMS_FILE="$SUMS_DIR/$SUMS_NAME"

SUM_LINE="$(awk -v n="$RPM_NAME" '{ f=$2; sub(/^\*/, "", f); if (f == n) { print; exit } }' "$SUMS_FILE")"
[ -n "$SUM_LINE" ] || fail "no SHA-256 entry for $RPM_NAME in $SUMS_FILE"
echo "build_offline_repo: verifying $RPM_NAME against $(basename "$SUMS_FILE")"
if ! (cd "$RPM_DIR" && printf '%s\n' "$SUM_LINE" | sha256sum -c -); then
  fail "RPM checksum mismatch"
fi

case "$REPO_PATH" in
  /*) ;;
  *) fail "--repo-path must be an absolute path: $REPO_PATH" ;;
esac
case "$REPO_PATH" in
  *$'\n'*|*$'\r'*) fail "--repo-path contains control characters" ;;
esac
REPO_PATH="${REPO_PATH%/}"
[ -n "$REPO_PATH" ] || REPO_PATH="/"

if [ -n "$GPG_KEY" ]; then
  [ -f "$GPG_KEY" ] || fail "GPG public key not found: $GPG_KEY"
fi

mkdir -p "$OUT_ROOT"
OUT_ROOT="$(cd "$OUT_ROOT" && pwd)"
[ "$OUT_ROOT" != "/" ] || fail "--out must not be the filesystem root"
REPO_DIR="$OUT_ROOT/$DISTRO_DIR"
[ -n "$REPO_DIR" ] && [ "$REPO_DIR" != "/" ] && [ "$REPO_DIR" != "$OUT_ROOT" ] || fail "invalid repository directory: $REPO_DIR"
case "$RPM_FILE" in
  "$REPO_DIR"/*) fail "RPM file must not be inside the output repository directory: $REPO_DIR" ;;
esac
case "$SUMS_FILE" in
  "$REPO_DIR"/*) fail "SHA256SUMS file must not be inside the output repository directory: $REPO_DIR" ;;
esac
if [ -L "$REPO_DIR" ]; then fail "refusing to replace symlinked repository directory: $REPO_DIR"; fi
rm -rf -- "$REPO_DIR"
mkdir -p "$REPO_DIR"

cp -f "$RPM_FILE" "$REPO_DIR/$RPM_NAME"
cp -f "$SUMS_FILE" "$REPO_DIR/SHA256SUMS.txt"

GPGCHECK=0
GPGKEY_LINE=""
if [ -n "$GPG_KEY" ]; then
  cp -f "$GPG_KEY" "$REPO_DIR/RPM-GPG-KEY-fawusk"
  GPGCHECK=1
  GPGKEY_LINE="gpgkey=file://${REPO_PATH}/RPM-GPG-KEY-fawusk"
fi

{
  printf '[fawusk]\n'
  printf 'name=Fawusk offline repository\n'
  printf 'baseurl=file://%s\n' "$REPO_PATH"
  printf 'enabled=1\n'
  printf 'gpgcheck=%s\n' "$GPGCHECK"
  printf 'repo_gpgcheck=0\n'
  if [ -n "$GPGKEY_LINE" ]; then
    printf '%s\n' "$GPGKEY_LINE"
  fi
  printf 'metadata_expire=never\n'
} > "$REPO_DIR/fawusk.repo"

echo "build_offline_repo: running $CREATEREPO in $REPO_DIR"
"$CREATEREPO" "$REPO_DIR"
[ -f "$REPO_DIR/repodata/repomd.xml" ] || fail "repodata/repomd.xml was not generated"

VERSION="$(printf '%s' "$RPM_NAME" | sed -E 's/^Fawusk-(.*)-linux-x64\.rpm$/\1/')"
if [ -z "$VERSION" ] || [ "$VERSION" = "$RPM_NAME" ]; then
  VERSION="offline"
fi
ARCHIVE="$OUT_ROOT/Fawusk-${VERSION}-${DISTRO_DIR}-offline-repo.tar.gz"
tar -C "$OUT_ROOT" -czf "$ARCHIVE" "$DISTRO_DIR"

echo "build_offline_repo: repository dir: $REPO_DIR"
echo "build_offline_repo: baseurl=file://$REPO_PATH gpgcheck=$GPGCHECK"
echo "build_offline_repo: archive: $ARCHIVE ($(wc -c < "$ARCHIVE") bytes)"
