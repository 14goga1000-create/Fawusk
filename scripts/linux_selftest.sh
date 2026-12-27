#!/usr/bin/env bash
# Fawusk real-Linux self-test: CLI roundtrip with password, recovery and volumes.
set -euo pipefail
BIN="${1:-./fawusk}"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
export LC_ALL=C.UTF-8

"$BIN" --version | grep -q "Fawusk"
"$BIN" --help | grep -q "pack"
mkdir -p "$TMP/src/sub"
printf 'hello linux beta\n' > "$TMP/src/a.txt"
head -c 262144 /dev/urandom > "$TMP/src/b.bin"
printf 'nested\n' > "$TMP/src/sub/c.txt"
ln -s a.txt "$TMP/src/link.txt"

"$BIN" pack --level 1 --codec auto --password 'linux-test' --recovery 2 --volume-mb 1 -o "$TMP/out.faw" "$TMP/src"
"$BIN" list --password 'linux-test' "$TMP/out.faw" > "$TMP/list.txt"
grep -q 'a.txt' "$TMP/list.txt"
if "$BIN" list --password wrong "$TMP/out.faw" >/dev/null 2>&1; then echo 'wrong password accepted'; exit 1; fi
"$BIN" verify --password 'linux-test' "$TMP/out.faw"
"$BIN" unpack --password 'linux-test' -d "$TMP/dest" "$TMP/out.faw"
cmp "$TMP/src/a.txt" "$TMP/dest/src/a.txt"
cmp "$TMP/src/b.bin" "$TMP/dest/src/b.bin"
cmp "$TMP/src/sub/c.txt" "$TMP/dest/src/sub/c.txt"
[ -L "$TMP/dest/src/link.txt" ]
echo 'PASS linux selftest: CLI roundtrip with password, recovery, volumes and symlink'
