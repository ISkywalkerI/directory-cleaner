#!/usr/bin/env bash
# Builds the Ubuntu .deb from dist/ produced by scripts/build.sh.
# Usage: VERSION=1.0.0 DISTRO=ubuntu24.04 bash packaging/linux/build-deb.sh
set -euo pipefail

VERSION="${VERSION:?set VERSION, e.g. 1.0.0}"
DISTRO="${DISTRO:?set DISTRO to ubuntu22.04 or ubuntu24.04}"
ARCH="${ARCH:-amd64}"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

PKGVER="${VERSION}-1~${DISTRO}"
OUT="${OUT:-$ROOT/artifacts/packages}"
mkdir -p "$OUT"

if [ ! -x dist/dircleaner-gui ] || [ ! -x dist/dircleaner-cli ]; then
  echo "dist/ is missing binaries; run scripts/build.sh first" >&2
  exit 1
fi

STAGE="$(mktemp -d)"
PKG="$STAGE/directory-cleaner"
trap 'rm -rf "$STAGE"' EXIT

install -d "$PKG/DEBIAN" \
  "$PKG/opt/directory-cleaner/deploy" \
  "$PKG/opt/directory-cleaner/licenses" \
  "$PKG/usr/bin" \
  "$PKG/usr/share/applications" \
  "$PKG/usr/share/icons/hicolor/1024x1024/apps" \
  "$PKG/usr/share/doc/directory-cleaner"

install -m 0755 dist/dircleaner-gui dist/dircleaner-cli "$PKG/opt/directory-cleaner/"
install -m 0644 deploy/README.md deploy/start.sh deploy/directory-cleaner.service "$PKG/opt/directory-cleaner/deploy/"
if compgen -G "dist/licenses/*" >/dev/null; then
  install -m 0644 dist/licenses/* "$PKG/opt/directory-cleaner/licenses/"
fi

install -m 0644 LICENSE "$PKG/usr/share/doc/directory-cleaner/copyright"
if [ -f README.md ]; then
  install -m 0644 README.md "$PKG/usr/share/doc/directory-cleaner/README.md"
fi
install -m 0644 packaging/linux/directory-cleaner.desktop "$PKG/usr/share/applications/"
install -m 0644 build/appicon.png "$PKG/usr/share/icons/hicolor/1024x1024/apps/directory-cleaner.png"

ln -s /opt/directory-cleaner/dircleaner-cli "$PKG/usr/bin/directory-cleaner-cli"
ln -s /opt/directory-cleaner/dircleaner-gui "$PKG/usr/bin/directory-cleaner-gui"

case "$DISTRO" in
  ubuntu22.04)
    DEPENDS="libgtk-3-0, libwebkit2gtk-4.0-0, libglib2.0-0, libsoup2.4-1, pkexec | policykit-1, xdg-utils"
    ;;
  ubuntu24.04)
    DEPENDS="libgtk-3-0t64 | libgtk-3-0, libwebkit2gtk-4.1-0, libglib2.0-0t64 | libglib2.0-0, libsoup-3.0-0, pkexec, xdg-utils"
    ;;
  *)
    echo "unsupported DISTRO: $DISTRO (expected ubuntu22.04 or ubuntu24.04)" >&2
    exit 1
    ;;
esac

SIZE="$(du -sk --exclude=DEBIAN "$PKG" | cut -f1)"
sed -e "s/@VERSION@/${PKGVER}/" \
    -e "s/@ARCH@/${ARCH}/" \
    -e "s/@SIZE@/${SIZE}/" \
    -e "s/@DEPENDS@/${DEPENDS}/" \
    packaging/linux/control.in >"$PKG/DEBIAN/control"

install -m 0755 packaging/linux/postinst packaging/linux/prerm packaging/linux/postrm "$PKG/DEBIAN/"

DEB="$OUT/directory-cleaner_${PKGVER}_${ARCH}.deb"
dpkg-deb --root-owner-group -Zxz --build "$PKG" "$DEB"
echo "built $DEB"
dpkg-deb -I "$DEB"
