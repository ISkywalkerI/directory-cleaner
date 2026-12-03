#!/usr/bin/env bash
# Builds the headless binary and, when the GTK/WebKit toolchain is present,
# the Wails desktop binary, then assembles the runtime files used by packages.
set -euo pipefail

VERSION="${VERSION:-dev}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

COMMIT="unknown"
if [ -d .git ]; then
  COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
fi
BUILT="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
LDFLAGS="-s -w -X dircleaner/internal/buildinfo.Version=${VERSION} -X dircleaner/internal/buildinfo.Commit=${COMMIT} -X dircleaner/internal/buildinfo.BuildTime=${BUILT}"

mkdir -p dist
# The CLI binary was renamed; drop the stale artifact so the folder has one of each.
rm -f dist/dircleaner
rm -rf dist/logs dist/deploy dist/licenses

echo "building headless CLI..."
CGO_ENABLED=0 go build -trimpath -ldflags "$LDFLAGS" -o dist/dircleaner-cli ./cmd/dircleaner

TAGS="desktopgui desktop production"
# Ubuntu 24.04 removed libwebkit2gtk-4.0; use the 4.1 binding when available.
if pkg-config --exists webkit2gtk-4.1 2>/dev/null; then
  TAGS="$TAGS webkit2_41"
fi

if [ "${SKIP_GUI:-0}" != "1" ]; then
  echo "building desktop GUI with tags: $TAGS"
  CGO_ENABLED=1 go build -tags "$TAGS" -trimpath -ldflags "$LDFLAGS" -o dist/dircleaner-gui .
fi

echo "assembling runtime files..."
mkdir -p dist/deploy dist/licenses
for file in install-nssm.ps1 install-systemd.sh start.sh README.md directory-cleaner.service; do
  [ -f "deploy/$file" ] && cp "deploy/$file" dist/deploy/
done
cp LICENSE dist/LICENSE
cp LICENSE dist/licenses/DirectoryCleaner-LICENSE.txt

GOROOT_PATH="$(go env GOROOT)"
[ -f "$GOROOT_PATH/LICENSE" ] && cp "$GOROOT_PATH/LICENSE" dist/licenses/Go-LICENSE.txt

MODCACHE="$(go env GOMODCACHE)"
[ -f "$MODCACHE/gopkg.in/yaml.v3@v3.0.1/LICENSE" ] && cp "$MODCACHE/gopkg.in/yaml.v3@v3.0.1/LICENSE" dist/licenses/yaml-LICENSE.txt
[ -f "$MODCACHE/github.com/wailsapp/wails/v2@v2.16.0/LICENSE" ] && cp "$MODCACHE/github.com/wailsapp/wails/v2@v2.16.0/LICENSE" dist/licenses/Wails-LICENSE.txt

if [ ! -f dist/directory-cleaner.yaml ] && [ -f packaging/common/directory-cleaner.yaml ]; then
  cp packaging/common/directory-cleaner.yaml dist/directory-cleaner.yaml
fi
[ -f directory-cleaner.yaml.example ] && cp directory-cleaner.yaml.example dist/

GOOS_VALUE="$(go env GOOS)"
GOARCH_VALUE="$(go env GOARCH)"
GUI_VALUE="wails-v2"
[ "${SKIP_GUI:-0}" = "1" ] && GUI_VALUE=""
cat > dist/VERSION.json <<EOF
{
  "version": "${VERSION}",
  "commit": "${COMMIT}",
  "build_time": "${BUILT}",
  "go_version": "$(go env GOVERSION)",
  "goos": "${GOOS_VALUE}",
  "goarch": "${GOARCH_VALUE}",
  "gui": "${GUI_VALUE}"
}
EOF

find dist -maxdepth 2 -type f | sort
