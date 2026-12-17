#!/usr/bin/env bash
# Directory Cleaner 无界面版一键部署（Ubuntu 20.04 / 22.04 / 24.04，systemd）
# 用法: sudo bash install.sh <被清理目录>
set -euo pipefail

PREFIX=/opt/directory-cleaner
CONFIG=/etc/directory-cleaner/config.yaml
SERVICE_NAME=directory-cleaner
SERVICE_USER=directory-cleaner
SERVICE_GROUP=directory-cleaner
STATE_DIR=/var/lib/directory-cleaner
LOG_DIR=/var/log/directory-cleaner
SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

usage() {
  echo "用法: sudo bash install.sh <被清理目录>" >&2
  echo "示例: sudo bash install.sh /srv/data" >&2
}

if [ "$#" -ne 1 ] || [ -z "$1" ]; then
  usage
  exit 2
fi
DATA_DIR="$(realpath -m -- "$1")"

[ "$(id -u)" -eq 0 ] || { echo "请用 sudo 运行: sudo bash install.sh <被清理目录>" >&2; exit 1; }
command -v systemctl >/dev/null 2>&1 || { echo "未找到 systemctl，本机不是 systemd 主机" >&2; exit 1; }
[ -d "$DATA_DIR" ] || { echo "数据目录不存在: $DATA_DIR" >&2; exit 1; }
if [ ! -x "$SRC/dircleaner-cli" ] || [ ! -x "$SRC/deploy/install-systemd.sh" ]; then
  echo "部署包不完整：请在解压后的目录中运行本脚本（缺少 dircleaner-cli 或 deploy/install-systemd.sh）" >&2
  exit 1
fi

# 保护：程序目录与系统目录不能被当作被清理目录。
case "$DATA_DIR" in
  /|/opt|/opt/directory-cleaner|/opt/directory-cleaner/*|/usr|/usr/*|/etc|/etc/*)
    echo "拒绝把程序目录或系统目录作为被清理目录: $DATA_DIR" >&2
    exit 1
    ;;
esac

if [ -r /etc/os-release ]; then
  # shellcheck disable=SC1091
  . /etc/os-release
  echo "系统: ${PRETTY_NAME:-unknown} $(uname -m)"
fi

# 同时校验架构：架构不匹配时这里会直接失败。
if ! "$SRC/dircleaner-cli" -version >/dev/null 2>&1; then
  echo "无法运行 dircleaner-cli：当前机器架构 $(uname -m) 可能与部署包架构不一致" >&2
  exit 1
fi

echo "== 1/5 安装程序到 $PREFIX"
install -d -m 0755 "$PREFIX/deploy"
# 先写临时文件再原子替换，升级时不会因服务仍在运行而报 "Text file busy"。
install -m 0755 "$SRC/dircleaner-cli" "$PREFIX/dircleaner-cli.new"
mv -f "$PREFIX/dircleaner-cli.new" "$PREFIX/dircleaner-cli"
install -m 0755 "$SRC/deploy/install-systemd.sh" "$SRC/deploy/start.sh" "$PREFIX/deploy/"
install -m 0644 "$SRC/deploy/README.md" "$SRC/deploy/directory-cleaner.service" "$PREFIX/deploy/"
if [ -f "$SRC/directory-cleaner.yaml.example" ]; then
  install -m 0644 "$SRC/directory-cleaner.yaml.example" "$PREFIX/"
fi
if [ -f "$SRC/README.md" ]; then
  install -m 0644 "$SRC/README.md" "$PREFIX/README.md"
fi
if [ -f "$SRC/LICENSE" ]; then
  install -m 0644 "$SRC/LICENSE" "$PREFIX/LICENSE"
fi
if [ -d "$SRC/licenses" ]; then
  install -d -m 0755 "$PREFIX/licenses"
  install -m 0644 "$SRC"/licenses/* "$PREFIX/licenses/"
fi

echo "== 2/5 创建服务用户与目录"
getent group "$SERVICE_GROUP" >/dev/null || groupadd --system "$SERVICE_GROUP"
getent passwd "$SERVICE_USER" >/dev/null || useradd --system --gid "$SERVICE_GROUP" \
  --home-dir "$STATE_DIR" --shell /usr/sbin/nologin --no-create-home "$SERVICE_USER"
install -d -o "$SERVICE_USER" -g "$SERVICE_GROUP" -m 0750 "$STATE_DIR" "$LOG_DIR"
install -d -o root -g root -m 0755 /etc/directory-cleaner

echo "== 3/5 写入配置 $CONFIG"
if [ -f "$CONFIG" ]; then
  echo "配置已存在，保留原文件不改写"
else
  cat >"$CONFIG" <<EOF
version: 1

defaults:
  scan_interval: 1h
  stable_for: 10s
  min_age: 24h
  max_workers: 4
  dry_run: true
  audit_log_dir: ${LOG_DIR}
  audit_log_max_bytes: 10MB

directories:
  - name: audit-logs
    path: ${LOG_DIR}
    trigger_bytes: 100MB
    target_bytes: 80MB
  - name: business-data
    path: ${DATA_DIR}
    trigger_bytes: 100GB
    target_bytes: 80GB
EOF
fi
chmod 0644 "$CONFIG"

echo "== 4/5 授权服务账号访问 $DATA_DIR"
if ! command -v setfacl >/dev/null 2>&1; then
  echo "缺少 setfacl，请先执行: sudo apt-get install -y acl" >&2
  exit 1
fi
if ! setfacl -R -m "u:${SERVICE_USER}:rwX" "$DATA_DIR" 2>/dev/null; then
  echo "setfacl 失败：文件系统可能不支持 ACL（例如 exFAT/NTFS）。请改用支持 ACL 的文件系统，或手动授权给 $SERVICE_USER。" >&2
  exit 1
fi
setfacl -R -d -m "u:${SERVICE_USER}:rwX" "$DATA_DIR"

# 服务账号需要能进入数据目录的每一级上级目录；只补 x 权限，不授予列目录权限。
parent="$(dirname "$DATA_DIR")"
while [ "$parent" != "/" ] && [ "$parent" != "." ]; do
  if ! sudo -u "$SERVICE_USER" test -x "$parent" 2>/dev/null; then
    setfacl -m "u:${SERVICE_USER}:x" "$parent" || true
  fi
  parent="$(dirname "$parent")"
done

if ! sudo -u "$SERVICE_USER" ls "$DATA_DIR" >/dev/null 2>&1 || ! sudo -u "$SERVICE_USER" test -w "$DATA_DIR"; then
  echo "服务账号无法访问 $DATA_DIR，请检查路径权限: namei -l $DATA_DIR" >&2
  exit 1
fi

echo "== 5/5 预演并安装 systemd 服务"
sudo -u "$SERVICE_USER" "$PREFIX/dircleaner-cli" -config "$CONFIG" -once -dry-run
"$PREFIX/deploy/install-systemd.sh" --config "$CONFIG" "$DATA_DIR"

cat <<EOF

部署完成。
  服务状态: systemctl status $SERVICE_NAME --no-pager
  服务日志: journalctl -u $SERVICE_NAME -n 50 --no-pager
  审计日志: sudo sh -c 'tail -n 5 $LOG_DIR/dir-cleaner-*.jsonl'
  配置文件: $CONFIG（当前 dry_run: true，只预演，不会删除文件）
  确认预演无误后把 dry_run 改为 false，并执行: sudo systemctl restart $SERVICE_NAME
EOF
