#!/usr/bin/env bash
# Verifies the headless CLI deployment tarball on a real systemd host.
# Usage: sudo VERSION=1.3.0 ARCH=arm64 bash packaging/linux/verify-headless.sh <tarball>
set -euo pipefail

BUNDLE="${1:?usage: verify-headless.sh <directory-cleaner-headless-*.tar.gz>}"
VERSION="${VERSION:?set VERSION}"
ARCH="${ARCH:-$(dpkg --print-architecture 2>/dev/null || echo unknown)}"
BUNDLE="$(realpath "$BUNDLE")"

[[ $(id -u) -eq 0 ]] || { echo "verify-headless requires root (run with sudo)" >&2; exit 1; }
[[ $(cat /proc/1/comm) == systemd ]] || { echo "A running systemd host is required" >&2; exit 1; }
[[ -f $BUNDLE ]] || { echo "tarball not found: $BUNDLE" >&2; exit 1; }

case "$ARCH" in
  amd64) want_machine="3e00" ;;
  arm64) want_machine="b700" ;;
  *) echo "unsupported ARCH: $ARCH" >&2; exit 1 ;;
esac

# 在子 shell 里读取，避免 /etc/os-release 的 VERSION= 覆盖外部传入的 VERSION 参数。
OS_PRETTY="unknown"
if [ -r /etc/os-release ]; then
  OS_PRETTY="$(. /etc/os-release && printf '%s' "${PRETTY_NAME:-unknown}")"
fi
echo "== host: $OS_PRETTY $(uname -m), $(systemctl --version | head -n 1)"

for path in \
  /opt/directory-cleaner \
  /etc/directory-cleaner \
  /var/lib/directory-cleaner \
  /var/log/directory-cleaner \
  /etc/systemd/system/directory-cleaner.service; do
  if [ -e "$path" ]; then
    echo "refusing to overwrite existing $path; run on a clean host" >&2
    exit 1
  fi
done
if getent passwd directory-cleaner >/dev/null || getent group directory-cleaner >/dev/null; then
  echo "directory-cleaner user/group already exists; run on a clean host" >&2
  exit 1
fi
if ! command -v setfacl >/dev/null 2>&1; then
  echo "setfacl is required (apt-get install -y acl)" >&2
  exit 1
fi

WORK="$(mktemp -d /tmp/dc-headless-verify.XXXXXXXX)"
DATA="$WORK/data"
UNIT=/etc/systemd/system/directory-cleaner.service
cleanup() {
  status=$?
  trap - EXIT
  systemctl disable --now directory-cleaner >/dev/null 2>&1 || true
  rm -f "$UNIT"
  systemctl daemon-reload >/dev/null 2>&1 || true
  systemctl reset-failed directory-cleaner >/dev/null 2>&1 || true
  userdel directory-cleaner >/dev/null 2>&1 || true
  groupdel directory-cleaner >/dev/null 2>&1 || true
  rm -rf /opt/directory-cleaner /etc/directory-cleaner /var/lib/directory-cleaner /var/log/directory-cleaner
  rm -rf -- "$WORK"
  exit "$status"
}
trap cleanup EXIT

echo "== bundle contents"
CONTENTS="$(tar -tzf "$BUNDLE")"
for want in \
  "directory-cleaner/dircleaner-cli" \
  "directory-cleaner/install.sh" \
  "directory-cleaner/README.md" \
  "directory-cleaner/directory-cleaner.yaml.example" \
  "directory-cleaner/VERSION.json" \
  "directory-cleaner/deploy/install-systemd.sh" \
  "directory-cleaner/deploy/directory-cleaner.service" \
  "directory-cleaner/deploy/start.sh"; do
  if ! grep -qxF "$want" <<<"$CONTENTS"; then
    echo "bundle is missing $want" >&2
    exit 1
  fi
done

tar -xzf "$BUNDLE" -C "$WORK"
DIR="$WORK/directory-cleaner"
BIN="$DIR/dircleaner-cli"
[[ -x $BIN ]] || { echo "dircleaner-cli is missing or not executable" >&2; exit 1; }
[[ -x $DIR/install.sh ]] || { echo "install.sh is missing or not executable" >&2; exit 1; }

echo "== binary checks"
machine="$(od -An -tx1 -j18 -N2 "$BIN" | tr -d ' \n')"
if [[ $machine != "$want_machine" ]]; then
  echo "ELF machine $machine does not match $ARCH (expected $want_machine)" >&2
  exit 1
fi
if command -v ldd >/dev/null 2>&1; then
  ldd_out="$(ldd "$BIN" 2>&1 || true)"
  if ! grep -Eq 'not a dynamic executable|statically linked' <<<"$ldd_out"; then
    echo "dircleaner-cli must be statically linked:" >&2
    echo "$ldd_out" >&2
    exit 1
  fi
fi
version_out="$("$BIN" -version)"
grep -F "dircleaner-cli $VERSION " <<<"$version_out" || { echo "unexpected version output: $version_out" >&2; exit 1; }
grep -F "platform=linux/$ARCH" <<<"$version_out" || { echo "unexpected platform: $version_out" >&2; exit 1; }
grep -F "\"version\": \"$VERSION\"" "$DIR/VERSION.json" >/dev/null
grep -F "\"goarch\": \"$ARCH\"" "$DIR/VERSION.json" >/dev/null

echo "== prepare data"
mkdir -p "$DATA"
for pair in 'old 3' 'middle 2' 'new 1'; do
  read -r file hours <<<"$pair"
  printf 1234 >"$DATA/$file"
  touch -d "$hours hours ago" "$DATA/$file"
done

echo "== install bundle"
bash "$DIR/install.sh" "$DATA"
systemctl is-enabled directory-cleaner
systemctl is-active directory-cleaner
[[ -f /etc/directory-cleaner/config.yaml ]]
[[ -x /opt/directory-cleaner/install.sh ]] || { echo "install.sh was not installed to /opt/directory-cleaner" >&2; exit 1; }
grep -F "path: $DATA" /etc/directory-cleaner/config.yaml >/dev/null
grep -Fx "WorkingDirectory=/var/lib/directory-cleaner" "$UNIT" >/dev/null
if grep -q 'WorkingDirectory="' "$UNIT"; then
  echo "generated unit must not quote WorkingDirectory (Ubuntu 20.04 / systemd 245)" >&2
  exit 1
fi
grep -Fx "ReadWritePaths=\"$DATA\"" "$UNIT" >/dev/null
grep -Fx 'ReadWritePaths="/var/log/directory-cleaner"' "$UNIT" >/dev/null
systemd-analyze verify "$UNIT"

audit_ready() { find /var/log/directory-cleaner -maxdepth 1 -type f -name 'dir-cleaner-*.jsonl' -size +0c | grep -q .; }
deadline=$((SECONDS + 30))
until audit_ready; do
  if (( SECONDS >= deadline )); then
    echo "service did not write an audit log" >&2
    journalctl -u directory-cleaner -n 50 --no-pager >&2 || true
    exit 1
  fi
  sleep 0.2
done
[[ $(find "$DATA" -type f | wc -l) -eq 3 ]] || { echo "dry-run removed files" >&2; exit 1; }

echo "== installed install.sh applies configured directories from YAML"
EXTRA="$WORK/extra"
OVERRIDE="$WORK/override"
mkdir -p "$EXTRA" "$OVERRIDE"
printf 1234 >"$EXTRA/file"
printf 1234 >"$OVERRIDE/file"
cat > /etc/directory-cleaner/config.yaml <<EOF
version: 1
defaults:
  scan_interval: 1h
  stable_for: 10s
  min_age: 24h
  max_workers: 4
  dry_run: true
  audit_log_dir: /var/log/directory-cleaner
directories:
  - name: audit-logs
    path: /var/log/directory-cleaner
    trigger_bytes: 100MB
    target_bytes: 80MB
  - name: data
    path: $DATA
    trigger_bytes: 100GB
    target_bytes: 80GB
  - name: extra-data
    path: $EXTRA
    trigger_bytes: 100GB
    target_bytes: 80GB
EOF
chmod 0644 /etc/directory-cleaner/config.yaml
before="$(sha256sum /etc/directory-cleaner/config.yaml | awk '{print $1}')"

bash /opt/directory-cleaner/install.sh
after="$(sha256sum /etc/directory-cleaner/config.yaml | awk '{print $1}')"
if [[ $before != "$after" ]]; then
  echo "re-running install.sh overwrote /etc/directory-cleaner/config.yaml" >&2
  exit 1
fi
systemctl is-active directory-cleaner
grep -Fx "ReadWritePaths=\"$DATA\"" "$UNIT" >/dev/null
grep -Fx "ReadWritePaths=\"$EXTRA\"" "$UNIT" >/dev/null
sudo -u directory-cleaner test -w "$EXTRA" || { echo "extra directory was not granted to the service user" >&2; exit 1; }
systemd-analyze verify "$UNIT"

echo "== CLI directories override YAML paths"
bash /opt/directory-cleaner/install.sh "$OVERRIDE"
after_override="$(sha256sum /etc/directory-cleaner/config.yaml | awk '{print $1}')"
[[ $after_override == "$after" ]] || { echo "override run modified the config" >&2; exit 1; }
systemctl is-active directory-cleaner
grep -Fx "ReadWritePaths=\"$OVERRIDE\"" "$UNIT" >/dev/null
if grep -F "ReadWritePaths=\"$EXTRA\"" "$UNIT" >/dev/null; then
  echo "CLI override did not take precedence over YAML paths" >&2
  exit 1
fi

echo "== bundle install.sh rerun preserves configuration"
bash "$DIR/install.sh"
final="$(sha256sum /etc/directory-cleaner/config.yaml | awk '{print $1}')"
if [[ $final != "$after" ]]; then
  echo "reinstall overwrote /etc/directory-cleaner/config.yaml" >&2
  exit 1
fi
systemctl is-active directory-cleaner
grep -Fx "ReadWritePaths=\"$DATA\"" "$UNIT" >/dev/null
grep -Fx "ReadWritePaths=\"$EXTRA\"" "$UNIT" >/dev/null

echo "== real deletion through systemd service"
cat > /etc/directory-cleaner/config.yaml <<EOF
version: 1
defaults:
  scan_interval: 200ms
  stable_for: 0s
  min_age: 0s
  dry_run: false
  audit_log_dir: /var/log/directory-cleaner
directories:
  - name: data
    path: $DATA
    trigger_bytes: 10
    target_bytes: 4
EOF
chmod 0644 /etc/directory-cleaner/config.yaml
systemctl restart directory-cleaner
deleted() { find /var/log/directory-cleaner -maxdepth 1 -type f -name 'dir-cleaner-*.jsonl' -exec cat {} + 2>/dev/null | grep -q '"deleted_bytes":8,"deleted_files":2'; }
deadline=$((SECONDS + 30))
until deleted; do
  if (( SECONDS >= deadline )); then
    echo "service did not perform real deletion" >&2
    journalctl -u directory-cleaner -n 50 --no-pager >&2 || true
    exit 1
  fi
  sleep 0.2
done
[[ $(find "$DATA" -type f | wc -l) -eq 1 && $(cat "$DATA/new") == 1234 ]] || { echo "unexpected files after deletion" >&2; exit 1; }
systemctl is-active directory-cleaner

echo "== uninstall service"
systemctl stop directory-cleaner
[[ $(systemctl show directory-cleaner --property=ActiveState --value) == inactive ]]
systemctl disable directory-cleaner
rm -f "$UNIT"
systemctl daemon-reload
[[ $(systemctl show directory-cleaner --property=LoadState --value) == not-found ]]

printf 'PASS: headless bundle %s (%s) on %s\n' "$VERSION" "$ARCH" "$OS_PRETTY"
