#!/bin/sh
set -eu
cd "$(dirname "$0")"
mkdir -p dist
go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64 --out cmd/fawusk/rsrc
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w -H=windowsgui' -o dist/Fawusk-1.7.exe ./cmd/fawusk
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o dist/Fawusk-cli-1.7.exe ./cmd/fawusk-cli
echo 'Built dist/Fawusk-1.7.exe (unsigned 1.7).'
PY=""
for c in python3 python; do if command -v "$c" >/dev/null 2>&1; then PY="$c"; break; fi; done
if [ -n "$PY" ]; then
  "$PY" installer/build_linux.py
  "$PY" installer/update_sums.py dist Fawusk-1.7
else
  echo 'python3 not found: Linux artifacts skipped.' >&2
fi
