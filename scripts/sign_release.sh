#!/usr/bin/env bash
# Signs Fawusk release artifacts (RPM with GPG, SHA256SUMS.txt detached signature).
#
# Environment:
#   GPG_PRIVATE_KEY   ASCII-armored private key (secret content or path to a key file).
#                     If unset/empty, the script prints a skip notice and exits 0.
#   GPG_PASSPHRASE    Optional passphrase for the private key.
#   GPG_KEY_ID        Optional key id/fingerprint; default: first secret key in the imported keyring.
#   VERSION_PREFIX    Checksum prefix passed to installer/update_sums.py (default: Fawusk-1.4).
#
# Usage: scripts/sign_release.sh [dist-dir]
set -euo pipefail

DIST_DIR="${1:-dist}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
VERSION_PREFIX="${VERSION_PREFIX:-Fawusk-1.4}"

if [ -z "${GPG_PRIVATE_KEY:-}" ]; then
  echo "sign_release: GPG_PRIVATE_KEY is not set; skipping GPG signing (artifacts remain unsigned)."
  exit 0
fi

if [ ! -d "$DIST_DIR" ]; then
  echo "sign_release: dist directory not found: $DIST_DIR" >&2
  exit 1
fi
if [ ! -f "$DIST_DIR/SHA256SUMS.txt" ]; then
  echo "sign_release: missing $DIST_DIR/SHA256SUMS.txt" >&2
  exit 1
fi
for tool in gpg rpm sha256sum; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "sign_release: required tool not found: $tool" >&2
    exit 1
  fi
done

WORK="$(mktemp -d)"
cleanup() {
  if [ -n "${GNUPGHOME:-}" ] && [ -d "$GNUPGHOME" ]; then
    gpgconf --homedir "$GNUPGHOME" --kill gpg-agent >/dev/null 2>&1 || true
  fi
  rm -rf "$WORK"
}
trap cleanup EXIT
chmod 700 "$WORK"
export GNUPGHOME="$WORK/gnupg"
mkdir -m 700 "$GNUPGHOME"
cat > "$GNUPGHOME/gpg-agent.conf" <<'EOF'
allow-loopback-passphrase
default-cache-ttl 600
max-cache-ttl 600
EOF
gpgconf --homedir "$GNUPGHOME" --launch gpg-agent >/dev/null 2>&1 || true

KEY_SRC="$WORK/private-key.asc"
if [ -f "$GPG_PRIVATE_KEY" ]; then
  cp "$GPG_PRIVATE_KEY" "$KEY_SRC"
else
  printf '%s\n' "$GPG_PRIVATE_KEY" | tr -d '\r' > "$KEY_SRC"
fi
chmod 600 "$KEY_SRC"
if ! grep -q 'BEGIN PGP PRIVATE KEY BLOCK' "$KEY_SRC"; then
  echo "sign_release: GPG_PRIVATE_KEY is not an ASCII-armored PGP private key block" >&2
  exit 1
fi
gpg --batch --yes --import "$KEY_SRC" >/dev/null 2>&1

PASS_FILE=""
GPG_PASS_ARGS=()
WRAP_DIR=""
if [ -n "${GPG_PASSPHRASE:-}" ]; then
  PASS_FILE="$WORK/passphrase"
  printf '%s\n' "$GPG_PASSPHRASE" > "$PASS_FILE"
  chmod 600 "$PASS_FILE"
  GPG_PASS_ARGS=(--pinentry-mode loopback --passphrase-file "$PASS_FILE")
  WRAP_DIR="$WORK/bin"
  mkdir -p "$WRAP_DIR"
  REAL_GPG="$(command -v gpg)"
  export FAWUSK_GPG_BIN="$REAL_GPG" FAWUSK_GPG_PASS_FILE="$PASS_FILE"
  cat > "$WRAP_DIR/gpg" <<'EOF'
#!/bin/sh
exec "$FAWUSK_GPG_BIN" --batch --yes --pinentry-mode loopback --passphrase-file "$FAWUSK_GPG_PASS_FILE" "$@"
EOF
  chmod 755 "$WRAP_DIR/gpg"
  export PATH="$WRAP_DIR:$PATH"
fi

KEY_ID="${GPG_KEY_ID:-}"
if [ -z "$KEY_ID" ]; then
  KEY_ID="$(gpg --batch --with-colons --list-secret-keys --keyid-format LONG | awk -F: '$1=="fpr" {print $10; exit}')"
fi
if [ -z "$KEY_ID" ] || ! gpg --batch --list-secret-keys "$KEY_ID" >/dev/null 2>&1; then
  echo "sign_release: no matching secret key found in GPG_PRIVATE_KEY" >&2
  exit 1
fi
echo "sign_release: using GPG key $KEY_ID"

RPM_DEFINES=(
  --define "_gpg_name $KEY_ID"
  --define "_gpg_path $GNUPGHOME"
  --define "_gpg_digest_algo sha256"
)
if [ -n "$WRAP_DIR" ]; then
  RPM_DEFINES+=(--define "__gpg $WRAP_DIR/gpg")
fi

mapfile -t RPMS < <(find "$DIST_DIR" -maxdepth 1 -type f -name '*.rpm' | sort)
if [ "${#RPMS[@]}" -gt 0 ]; then
  RPM_DB="$WORK/rpmdb"
  mkdir -p "$RPM_DB"
  rpm --dbpath "$RPM_DB" --initdb
  gpg --batch --yes --export --armor "$KEY_ID" > "$WORK/fawusk-signing-key.asc"
  rpm --dbpath "$RPM_DB" --import "$WORK/fawusk-signing-key.asc"
  for rpm_file in "${RPMS[@]}"; do
    echo "sign_release: signing RPM $(basename "$rpm_file")"
    rpm "${RPM_DEFINES[@]}" --addsign "$rpm_file"
    if ! sig_out="$(rpm --dbpath "$RPM_DB" -K "$rpm_file" 2>&1)"; then
      echo "sign_release: rpm -K failed for $rpm_file:" >&2
      echo "$sig_out" >&2
      exit 1
    fi
    echo "$sig_out"
    if ! grep -qi 'signatures OK' <<<"$sig_out"; then
      echo "sign_release: rpm -K did not report signatures OK for $rpm_file" >&2
      exit 1
    fi
  done

  # rpm --addsign changes the RPM bytes, so refresh SHA256SUMS.txt before signing it.
  if [ -f "$ROOT_DIR/installer/update_sums.py" ]; then
    PYTHON_BIN="$(command -v python3 || command -v python || true)"
    if [ -z "$PYTHON_BIN" ]; then
      echo "sign_release: python3/python is required to refresh SHA256SUMS.txt" >&2
      exit 1
    fi
    "$PYTHON_BIN" "$ROOT_DIR/installer/update_sums.py" "$DIST_DIR" "$VERSION_PREFIX"
  else
    echo "sign_release: installer/update_sums.py not found; cannot refresh checksums after RPM signing" >&2
    exit 1
  fi
fi

echo "sign_release: verifying SHA256SUMS.txt against dist files"
(cd "$DIST_DIR" && sha256sum -c SHA256SUMS.txt)

SIG_FILE="$DIST_DIR/SHA256SUMS.txt.asc"
rm -f "$SIG_FILE"
echo "sign_release: signing SHA256SUMS.txt -> $(basename "$SIG_FILE")"
gpg --batch --yes "${GPG_PASS_ARGS[@]}" --local-user "$KEY_ID" --armor --detach-sign --output "$SIG_FILE" "$DIST_DIR/SHA256SUMS.txt"
gpg --batch --verify "$SIG_FILE" "$DIST_DIR/SHA256SUMS.txt"

echo "sign_release: PASS (key $KEY_ID, signature $SIG_FILE)"
if [ "${#RPMS[@]}" -gt 0 ]; then
  echo "sign_release: signed RPMs: $(for r in "${RPMS[@]}"; do basename "$r"; done | tr '\n' ' ')"
fi
