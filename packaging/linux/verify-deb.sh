#!/usr/bin/env bash
# Installs, exercises and purges the .deb on a real Ubuntu host.
# Usage: VERSION=1.0.0 bash packaging/linux/verify-deb.sh artifacts/packages/xxx.deb
set -euo pipefail

DEB="${1:?usage: verify-deb.sh <path-to-deb>}"
VERSION="${VERSION:?set VERSION}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

DEB="$(realpath "$DEB")"
echo "== metadata"
dpkg-deb -I "$DEB"
dpkg-deb -c "$DEB" | grep -q "opt/directory-cleaner/dircleaner-gui"
dpkg-deb -c "$DEB" | grep -q "opt/directory-cleaner/dircleaner-cli"
dpkg-deb -c "$DEB" | grep -q "opt/directory-cleaner/deploy/directory-cleaner.service"

if command -v lintian >/dev/null 2>&1; then
  echo "== lintian"
  lintian --fail-on error --no-tag-display-limit "$DEB"
fi

echo "== install"
sudo apt-get install -y "$DEB"

echo "== verify binaries"
test -x /opt/directory-cleaner/dircleaner-gui
test -x /opt/directory-cleaner/dircleaner-cli
test -L /usr/bin/directory-cleaner-cli
directory-cleaner-cli -version | grep -F "dircleaner-cli $VERSION"
if ldd /opt/directory-cleaner/dircleaner-gui | grep -q "not found"; then
  echo "GUI has unresolved shared libraries" >&2
  ldd /opt/directory-cleaner/dircleaner-gui | grep "not found" >&2
  exit 1
fi

echo "== verify desktop integration"
if command -v desktop-file-validate >/dev/null 2>&1; then
  desktop-file-validate /usr/share/applications/directory-cleaner.desktop
fi
getent passwd directory-cleaner >/dev/null
getent group directory-cleaner >/dev/null
test -d /var/lib/directory-cleaner
test -d /var/log/directory-cleaner

echo "== systemd acceptance"
sudo bash scripts/test-systemd.sh /opt/directory-cleaner/dircleaner-cli

echo "== purge"
sudo apt-get purge -y directory-cleaner
if dpkg -s directory-cleaner >/dev/null 2>&1; then
  echo "package still installed after purge" >&2
  exit 1
fi
test ! -e /opt/directory-cleaner
test ! -e /var/log/directory-cleaner
test ! -e /var/lib/directory-cleaner
test ! -e /etc/directory-cleaner
if getent passwd directory-cleaner >/dev/null; then
  echo "service user still exists after purge" >&2
  exit 1
fi

echo "VERIFIED directory-cleaner $VERSION"
