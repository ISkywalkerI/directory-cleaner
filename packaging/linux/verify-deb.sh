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
# 先把内容读入变量：dpkg-deb 通过 tar 输出，管道里用 grep -q 会因 SIGPIPE 让 tar 报错（pipefail）
CONTENTS="$(dpkg-deb -c "$DEB")"
for want in \
  "opt/directory-cleaner/dircleaner-gui" \
  "opt/directory-cleaner/dircleaner-cli" \
  "opt/directory-cleaner/deploy/directory-cleaner.service" \
  "opt/directory-cleaner/deploy/install-systemd.sh"; do
  if ! grep -qF "$want" <<<"$CONTENTS"; then
    echo "deb is missing $want" >&2
    exit 1
  fi
done

if command -v lintian >/dev/null 2>&1; then
  echo "== lintian"
  lintian --fail-on error --tag-display-limit 0 "$DEB"
fi

echo "== install"
sudo apt-get install -y "$DEB"

echo "== verify binaries"
dpkg -L directory-cleaner | sed -n '1,40p'
for binary in /opt/directory-cleaner/dircleaner-gui /opt/directory-cleaner/dircleaner-cli; do
  if [ ! -x "$binary" ]; then
    echo "missing or not executable: $binary" >&2
    ls -l "$binary" >&2 || true
    exit 1
  fi
done
if [ ! -L /usr/bin/directory-cleaner-cli ]; then
  echo "missing symlink /usr/bin/directory-cleaner-cli" >&2
  ls -l /usr/bin/directory-cleaner-cli >&2 || true
  exit 1
fi
echo "CLI version output:"
directory-cleaner-cli -version
CLI_VERSION="$(directory-cleaner-cli -version)"
grep -F "dircleaner-cli $VERSION" <<<"$CLI_VERSION"
LDD_OUT="$(ldd /opt/directory-cleaner/dircleaner-gui || true)"
if grep -q "not found" <<<"$LDD_OUT"; then
  echo "GUI has unresolved shared libraries" >&2
  grep "not found" <<<"$LDD_OUT" >&2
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
