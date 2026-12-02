#!/usr/bin/env bash
# Runs the local gates: formatting, vet, tests, headless build and the GUI build.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "== gofmt"
# 只检查源码目录，避免仓库内的缓存目录（.modcache/.tmp-*）影响结果
unformatted="$(gofmt -l ./*.go cmd internal tools 2>/dev/null || true)"
if [ -n "$unformatted" ]; then
  echo "files need gofmt:" >&2
  echo "$unformatted" >&2
  exit 1
fi

echo "== go vet"
go vet ./...

echo "== go test"
go test ./...

if [ "${SKIP_RACE:-0}" != "1" ]; then
  echo "== go test -race"
  CGO_ENABLED=1 go test -race ./...
fi

echo "== headless build"
CGO_ENABLED=0 go build -trimpath -o /tmp/dircleaner-test ./cmd/dircleaner
rm -f /tmp/dircleaner-test
if go list -deps ./cmd/dircleaner | grep -q wailsapp; then
  echo "the headless binary must not depend on Wails" >&2
  exit 1
fi

if [ "${SKIP_GUI:-0}" != "1" ]; then
  TAGS="desktopgui desktop production"
  if pkg-config --exists webkit2gtk-4.1 2>/dev/null; then
    TAGS="$TAGS webkit2_41"
  fi
  echo "== desktop build ($TAGS)"
  CGO_ENABLED=1 go build -tags "$TAGS" -trimpath -o /tmp/dircleaner-gui-test .
  rm -f /tmp/dircleaner-gui-test
  echo "== desktop package tests"
  CGO_ENABLED=1 go test -tags "$TAGS" .
fi

echo "all checks passed"
