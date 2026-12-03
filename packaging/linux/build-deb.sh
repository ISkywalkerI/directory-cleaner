#!/usr/bin/env bash
# Builds the Ubuntu .deb from dist/ produced by scripts/build.sh.
# Usage: VERSION=1.0.0 DISTRO=ubuntu24.04 bash packaging/linux/build-deb.sh
set -euo pipefail

VERSION="${VERSION:?set VERSION, e.g. 1.0.0}"
DISTRO="${DISTRO:?set DISTRO to ubuntu22.04 or ubuntu24.04}"
# 默认跟随构建机架构；交叉复用二进制时必须显式指定 ARCH。
ARCH="${ARCH:-$(dpkg --print-architecture 2>/dev/null || echo amd64)}"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

# GitHub Releases 会吞掉附件名里的 ~，因此用 + 分隔发行版，保证上传后文件名不变。
PKGVER="${VERSION}-1+${DISTRO}"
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
install -m 0644 deploy/README.md deploy/directory-cleaner.service "$PKG/opt/directory-cleaner/deploy/"
install -m 0755 deploy/start.sh deploy/install-systemd.sh "$PKG/opt/directory-cleaner/deploy/"
if compgen -G "dist/licenses/*" >/dev/null; then
  install -m 0644 dist/licenses/* "$PKG/opt/directory-cleaner/licenses/"
fi

install -m 0644 LICENSE "$PKG/usr/share/doc/directory-cleaner/copyright"
if [ -f README.md ]; then
  install -m 0644 README.md "$PKG/usr/share/doc/directory-cleaner/README.md"
fi
printf 'directory-cleaner (%s) %s; urgency=medium\n\n  * Release %s.\n\n -- ISkywalkerI <ISkywalkerI@users.noreply.github.com>  %s\n' \
  "$PKGVER" "$DISTRO" "$VERSION" "$(date -R)" | gzip -9n >"$PKG/usr/share/doc/directory-cleaner/changelog.Debian.gz"
install -m 0644 packaging/linux/directory-cleaner.desktop "$PKG/usr/share/applications/"
install -m 0644 build/appicon.png "$PKG/usr/share/icons/hicolor/1024x1024/apps/directory-cleaner.png"

# /opt 是本程序的既定布局，CLI 为纯静态 Go 二进制：这两条 lintian error 是有意保留的。
install -d "$PKG/usr/share/lintian/overrides"
cat >"$PKG/usr/share/lintian/overrides/directory-cleaner" <<'EOF'
directory-cleaner: dir-or-file-in-opt
directory-cleaner: statically-linked-binary
EOF

ln -s /opt/directory-cleaner/dircleaner-cli "$PKG/usr/bin/directory-cleaner-cli"
ln -s /opt/directory-cleaner/dircleaner-gui "$PKG/usr/bin/directory-cleaner-gui"

case "$DISTRO" in
  ubuntu22.04)
    # 22.04 的 WebKitGTK 运行时包名带 soname：libwebkit2gtk-4.0-37
    DEPENDS="libc6, libgtk-3-0, libwebkit2gtk-4.0-37, libglib2.0-0, libsoup2.4-1, pkexec | policykit-1, adduser, xdg-utils"
    ;;
  ubuntu24.04)
    DEPENDS="libc6, libgtk-3-0t64, libwebkit2gtk-4.1-0, libglib2.0-0t64, libsoup-3.0-0, pkexec, adduser, xdg-utils"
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
