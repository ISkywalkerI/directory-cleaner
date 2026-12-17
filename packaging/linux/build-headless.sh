#!/usr/bin/env bash
# Builds the headless-only CLI deployment tarball for Linux.
# The tarball is distribution-agnostic and runs on Ubuntu 20.04 / 22.04 / 24.04:
#   directory-cleaner-headless-<VERSION>-linux-<ARCH>.tar.gz
# Usage: VERSION=1.3.0 [ARCH=arm64] bash packaging/linux/build-headless.sh
set -euo pipefail

VERSION="${VERSION:?set VERSION, e.g. 1.3.0}"
ARCH="${ARCH:-$(go env GOARCH)}"
case "$ARCH" in
  amd64|arm64) ;;
  *) echo "unsupported ARCH: $ARCH (expected amd64 or arm64)" >&2; exit 1 ;;
esac

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"
OUT="${OUT:-$ROOT/artifacts/packages}"
mkdir -p "$OUT"

COMMIT="unknown"
if [ -d .git ]; then
  COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
fi
BUILT="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
LDFLAGS="-s -w -X dircleaner/internal/buildinfo.Version=${VERSION} -X dircleaner/internal/buildinfo.Commit=${COMMIT} -X dircleaner/internal/buildinfo.BuildTime=${BUILT}"

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
PKG="$STAGE/directory-cleaner"
mkdir -p "$PKG/deploy" "$PKG/licenses"

echo "building headless CLI for linux/$ARCH..."
CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath -ldflags "$LDFLAGS" \
  -o "$PKG/dircleaner-cli" ./cmd/dircleaner
# 某些构建环境（如 Windows 上的 Go）写出的文件不带可执行位，这里显式固定。
chmod 0755 "$PKG/dircleaner-cli"

install -m 0755 packaging/linux/headless/install.sh "$PKG/install.sh"
install -m 0644 packaging/linux/headless/README.md "$PKG/README.md"
install -m 0644 LICENSE "$PKG/LICENSE"
install -m 0644 directory-cleaner.yaml.example "$PKG/directory-cleaner.yaml.example"
install -m 0644 deploy/README.md deploy/directory-cleaner.service "$PKG/deploy/"
install -m 0755 deploy/start.sh deploy/install-systemd.sh "$PKG/deploy/"

GOROOT_PATH="$(go env GOROOT)"
if [ -f "$GOROOT_PATH/LICENSE" ]; then
  install -m 0644 "$GOROOT_PATH/LICENSE" "$PKG/licenses/Go-LICENSE.txt"
fi
MODCACHE="$(go env GOMODCACHE)"
if [ -f "$MODCACHE/gopkg.in/yaml.v3@v3.0.1/LICENSE" ]; then
  install -m 0644 "$MODCACHE/gopkg.in/yaml.v3@v3.0.1/LICENSE" "$PKG/licenses/yaml-LICENSE.txt"
fi

cat >"$PKG/VERSION.json" <<EOF
{
  "version": "${VERSION}",
  "commit": "${COMMIT}",
  "build_time": "${BUILT}",
  "go_version": "$(go env GOVERSION)",
  "goos": "linux",
  "goarch": "${ARCH}",
  "gui": ""
}
EOF

TARBALL="$OUT/directory-cleaner-headless-${VERSION}-linux-${ARCH}.tar.gz"
rm -f "$TARBALL"
tar --sort=name --owner=0 --group=0 --numeric-owner -C "$STAGE" -czf "$TARBALL" directory-cleaner
echo "built $TARBALL"
tar -tzf "$TARBALL"
