#!/usr/bin/env bash
# CI-only light stress/soak integration checks for RC1 (run on ubuntu-latest).
# Covers large/corrupted FAW5 with recovery and volumes, truncated archives,
# disk-full/write-failure cleanup and interrupted packing via the real CLI.
#
# Usage: bash scripts/ci_stress_soak.sh
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WORK="$(mktemp -d)"
SMALL_FS=""

cleanup() {
  if [ -n "$SMALL_FS" ]; then
    if sudo -n true 2>/dev/null; then
      sudo umount "$SMALL_FS" >/dev/null 2>&1 || true
    fi
  fi
  rm -rf "$WORK"
}
trap cleanup EXIT

fail() {
  echo "ci_stress_soak: FAIL: $*" >&2
  exit 1
}

flip_byte() {
  python3 - "$1" "$2" <<'PY'
import sys
path, off = sys.argv[1], int(sys.argv[2])
with open(path, "rb") as f:
    f.seek(off)
    b = f.read(1)
if len(b) != 1:
    raise SystemExit("offset out of range: %s" % path)
with open(path, "r+b") as f:
    f.seek(off)
    f.write(bytes([b[0] ^ 0x33]))
PY
}

BIN="$WORK/fawusk"
echo "== Build CLI =="
(cd "$ROOT_DIR" && go build -trimpath -o "$BIN" ./cmd/fawusk)

mkdir -p "$WORK/data" "$WORK/vol-data" "$WORK/interrupt-src"
head -c 6291456 /dev/urandom > "$WORK/data/large.bin"
printf '1.6 stress small file\n' > "$WORK/data/note.txt"
head -c 2621440 /dev/urandom > "$WORK/vol-data/vol.bin"
truncate -s 268435456 "$WORK/interrupt-src/big.bin"

echo "== Large FAW5 (6 MiB, recovery 3%) corruption and repair =="
"$BIN" pack --format faw5 --level 1 --codec store --recovery 3 -o "$WORK/large.faw" "$WORK/data" >/dev/null
"$BIN" verify "$WORK/large.faw" >/dev/null
if "$BIN" repair "$WORK/large.faw" > "$WORK/repair-intact.txt" 2>&1; then
  grep -q 'intact' "$WORK/repair-intact.txt" || fail "intact repair did not report intact archive"
else
  fail "repair on intact archive failed: $(cat "$WORK/repair-intact.txt")"
fi
flip_byte "$WORK/large.faw" 4096
if "$BIN" verify "$WORK/large.faw" >/dev/null 2>&1; then
  fail "verify passed on corrupted large FAW5 archive"
fi
"$BIN" repair "$WORK/large.faw" > "$WORK/repair-large.txt" 2>&1 || fail "repair failed on corrupted large FAW5 archive: $(cat "$WORK/repair-large.txt")"
grep -q 'Repaired:' "$WORK/repair-large.txt" || fail "repair output missing Repaired:"
"$BIN" verify "$WORK/large.faw" >/dev/null
"$BIN" unpack -d "$WORK/out-single" "$WORK/large.faw" >/dev/null
cmp "$WORK/data/large.bin" "$WORK/out-single/data/large.bin"
cmp "$WORK/data/note.txt" "$WORK/out-single/data/note.txt"

echo "== Multi-volume FAW5 (2.5 MiB, volume-mb 1, recovery 3%) corruption and repair =="
"$BIN" pack --format faw5 --level 1 --codec store --recovery 3 --volume-mb 1 -o "$WORK/vol.faw" "$WORK/vol-data" >/dev/null
[ -f "$WORK/vol.faw.001" ] || fail "multi-volume archive did not produce vol.faw.001"
VOL_COUNT="$(find "$WORK" -maxdepth 1 -name 'vol.faw.0*' | wc -l)"
[ "$VOL_COUNT" -ge 2 ] || fail "expected at least 2 volumes, got $VOL_COUNT"
"$BIN" verify "$WORK/vol.faw" >/dev/null
flip_byte "$WORK/vol.faw.001" 4096
if "$BIN" verify "$WORK/vol.faw" >/dev/null 2>&1; then
  fail "verify passed on corrupted multi-volume FAW5 archive"
fi
"$BIN" repair "$WORK/vol.faw" > "$WORK/repair-vol.txt" 2>&1 || fail "repair failed on multi-volume archive: $(cat "$WORK/repair-vol.txt")"
grep -q 'Repaired:' "$WORK/repair-vol.txt" || fail "multi-volume repair output missing Repaired:"
"$BIN" verify "$WORK/vol.faw" >/dev/null
"$BIN" unpack -d "$WORK/out-vol" "$WORK/vol.faw" >/dev/null
cmp "$WORK/vol-data/vol.bin" "$WORK/out-vol/vol-data/vol.bin"

echo "== Truncated FAW5 archive rejection =="
cp "$WORK/large.faw" "$WORK/truncated.faw"
SIZE="$(wc -c < "$WORK/truncated.faw")"
truncate -s "$((SIZE / 2))" "$WORK/truncated.faw"
if "$BIN" verify "$WORK/truncated.faw" >/dev/null 2>&1; then
  fail "verify passed on truncated FAW5 archive"
fi
if "$BIN" unpack -d "$WORK/out-truncated" "$WORK/truncated.faw" >/dev/null 2>&1; then
  fail "unpack succeeded on truncated FAW5 archive"
fi
[ ! -e "$WORK/out-truncated" ] || fail "truncated unpack published a partial destination"

echo "== ENOSPC unpack onto a 2 MiB tmpfs =="
SMALL_FS="$WORK/small-fs"
mkdir -p "$SMALL_FS"
if sudo -n true 2>/dev/null && sudo mount -t tmpfs -o size=2M tmpfs "$SMALL_FS" 2>/dev/null; then
  sudo chmod 777 "$SMALL_FS"
  if "$BIN" unpack -d "$SMALL_FS/dest" "$WORK/large.faw" >/dev/null 2>&1; then
    fail "unpack unexpectedly succeeded on 2 MiB tmpfs"
  fi
  [ ! -e "$SMALL_FS/dest" ] || fail "ENOSPC unpack published a partial destination"
  LEFTOVER="$(find "$SMALL_FS" -mindepth 1 -maxdepth 1 -name '.fawusk-*' -print -quit)"
  [ -z "$LEFTOVER" ] || fail "ENOSPC unpack left staging files behind: $LEFTOVER"
  sudo umount "$SMALL_FS" || fail "cannot unmount tmpfs"
  SMALL_FS=""
else
  echo "ci_stress_soak: tmpfs mount unavailable; using RLIMIT_FSIZE write-failure fallback only"
fi

echo "== Write failure via RLIMIT_FSIZE =="
set +e
(ulimit -f 64; "$BIN" pack --format faw5 --level 1 --codec store --skip-scan -o "$WORK/limited.faw" "$WORK/data/large.bin" >/dev/null 2>&1)
LIMIT_RC=$?
set -e
if [ "$LIMIT_RC" -eq 0 ]; then
  fail "pack succeeded despite 32 KiB file-size limit"
fi
[ ! -e "$WORK/limited.faw" ] || fail "write-failed pack published a partial archive"

echo "== Interrupted pack does not publish final archive =="
set +e
timeout -s INT 0.05 "$BIN" pack --format faw5 --level 1 --codec store --skip-scan -o "$WORK/interrupted.faw" "$WORK/interrupt-src" >/dev/null 2>&1
INT_RC=$?
set -e
if [ "$INT_RC" -eq 0 ]; then
  fail "pack was not interrupted (finished within 50 ms)"
fi
[ ! -e "$WORK/interrupted.faw" ] || fail "interrupted pack published a final archive"

# Follow-up pack after the interruption still works.
printf 'after interrupt\n' > "$WORK/after.txt"
"$BIN" pack --format faw5 --level 1 --codec store -o "$WORK/after.faw" "$WORK/after.txt" >/dev/null
"$BIN" verify "$WORK/after.faw" >/dev/null

echo "PASS ci_stress_soak: large/corrupt/volume recovery, truncation, ENOSPC/write failure, interruption"
