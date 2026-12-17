#!/usr/bin/env bash
# 在 Ubuntu 20.04（systemd 245）容器里运行 verify-headless.sh，验证无界面部署包在 20.04 上的完整安装/服务/删除流程。
# 依赖：宿主机可用的 docker（GitHub ubuntu runner 已内置）。
# 用法: VERSION=1.3.0 ARCH=arm64 bash scripts/test-headless-ubuntu2004.sh <tarball>
set -euo pipefail

BUNDLE="${1:?usage: test-headless-ubuntu2004.sh <directory-cleaner-headless-*.tar.gz>}"
VERSION="${VERSION:?set VERSION}"
ARCH="${ARCH:-$(dpkg --print-architecture 2>/dev/null || echo amd64)}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUNDLE="$(realpath "$BUNDLE")"
DOCKER="${DOCKER:-docker}"

command -v "$DOCKER" >/dev/null 2>&1 || { echo "docker is required for the Ubuntu 20.04 acceptance test" >&2; exit 1; }
[[ -f $BUNDLE ]] || { echo "tarball not found: $BUNDLE" >&2; exit 1; }

NAME="dc-ubuntu2004-${ARCH}-$$"
cleanup() { "$DOCKER" rm -f "$NAME" >/dev/null 2>&1 || true; }
trap cleanup EXIT

echo "== starting Ubuntu 20.04 (systemd 245) container for linux/$ARCH"
# 不用 --tmpfs /tmp：Docker 的 tmpfs 默认带 noexec，会导致解压出的 dircleaner-cli 无法执行。
"$DOCKER" run -d --name "$NAME" \
  --privileged --cgroupns=host \
  --tmpfs /run --tmpfs /run/lock \
  -v /sys/fs/cgroup:/sys/fs/cgroup:rw \
  -v "$(dirname "$BUNDLE"):/bundle:ro" \
  -v "$ROOT/packaging/linux/verify-headless.sh:/verify-headless.sh:ro" \
  ubuntu:20.04 bash -c '
    set -e
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -qq
    apt-get install -y -qq systemd systemd-sysv dbus acl sudo >/dev/null
    exec /sbin/init
  ' >/dev/null

# apt-get 安装 systemd/dbus 在 CI 上可能超过 90 秒，给足等待时间。
ready=0
for _ in $(seq 1 300); do
  state="$("$DOCKER" exec "$NAME" systemctl is-system-running 2>/dev/null || true)"
  case "$state" in
    running|degraded) ready=1; break ;;
  esac
  running="$("$DOCKER" inspect -f '{{.State.Running}}' "$NAME" 2>/dev/null || echo false)"
  if [ "$running" != "true" ]; then
    break
  fi
  sleep 1
done
if [[ $ready -ne 1 ]]; then
  echo "Ubuntu 20.04 container failed to boot systemd:" >&2
  "$DOCKER" logs "$NAME" >&2 || true
  exit 1
fi

"$DOCKER" exec -e VERSION="$VERSION" -e ARCH="$ARCH" "$NAME" \
  bash /verify-headless.sh "/bundle/$(basename "$BUNDLE")"
