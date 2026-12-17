#!/usr/bin/env bash
# 在无界面的 Ubuntu / Debian 主机上安装或更新 Directory Cleaner 服务。
# 配置、二进制与系统用户由 deb 包或无界面部署包的 install.sh 准备；本脚本只生成 unit。
set -euo pipefail

CONFIG=/etc/directory-cleaner/config.yaml
NAME=directory-cleaner
SERVICE_USER=directory-cleaner
SERVICE_GROUP=directory-cleaner
STATE_DIR=/var/lib/directory-cleaner
LOG_DIR=/var/log/directory-cleaner
FORCE=0
EXTRA_PATHS=()

usage() {
  cat <<'EOF'
用法: sudo install-systemd.sh [选项] [需要可写的数据目录...]

  --config PATH   配置文件（默认 /etc/directory-cleaner/config.yaml）
  --name NAME     服务名（默认 directory-cleaner）
  --user NAME     运行用户（默认 directory-cleaner）
  --group NAME    运行组（默认 directory-cleaner）
  --force         覆盖不是本脚本生成的 unit
  -h, --help      显示帮助

示例:
  sudo install-systemd.sh --config /etc/directory-cleaner/config.yaml /srv/data /var/log/myapp
EOF
}

while (($#)); do
  case "$1" in
    --config) CONFIG=${2:?缺少 --config 的值}; shift 2 ;;
    --name) NAME=${2:?缺少 --name 的值}; shift 2 ;;
    --user) SERVICE_USER=${2:?缺少 --user 的值}; shift 2 ;;
    --group) SERVICE_GROUP=${2:?缺少 --group 的值}; shift 2 ;;
    --force) FORCE=1; shift ;;
    -h|--help) usage; exit 0 ;;
    --) shift; EXTRA_PATHS+=("$@"); break ;;
    -*) echo "未知选项: $1" >&2; usage >&2; exit 2 ;;
    *) EXTRA_PATHS+=("$1"); shift ;;
  esac
done

[[ $(id -u) -eq 0 ]] || { echo "请用 root 运行（sudo）" >&2; exit 1; }
[[ $NAME =~ ^[A-Za-z0-9_.@-]+$ ]] || { echo "服务名不合法: $NAME" >&2; exit 1; }
command -v systemctl >/dev/null || { echo "未找到 systemctl，本机不是 systemd 主机" >&2; exit 1; }
[[ -x /opt/directory-cleaner/dircleaner-cli ]] || { echo "请先安装 directory-cleaner 包" >&2; exit 1; }
[[ -f $CONFIG ]] || { echo "配置文件不存在: $CONFIG" >&2; exit 1; }
getent passwd "$SERVICE_USER" >/dev/null || { echo "用户不存在: $SERVICE_USER（请先通过 deb 或无界面部署包的 install.sh 完成安装）" >&2; exit 1; }
getent group "$SERVICE_GROUP" >/dev/null || { echo "组不存在: $SERVICE_GROUP" >&2; exit 1; }

unit=/etc/systemd/system/$NAME.service
if [[ -f $unit ]] && ! grep -q '^# Managed by install-systemd.sh' "$unit" && (( ! FORCE )); then
  echo "已存在非本脚本生成的 unit: $unit（确需覆盖请加 --force）" >&2
  exit 1
fi

install -d -o "$SERVICE_USER" -g "$SERVICE_GROUP" -m 0750 "$STATE_DIR" "$LOG_DIR"
# 服务用户需要能读取配置；配置里不应包含密钥。
chmod 0644 "$CONFIG" 2>/dev/null || true

quote() {
  local value=${1//\\/\\\\}
  value=${value//\"/\\\"}
  printf '"%s"' "$value"
}

declare -A seen=()
readwrite=()
add_path() {
  local path=$1
  [[ -n $path ]] || return 0
  [[ -e $path ]] || { echo "警告: 目录不存在，跳过: $path" >&2; return 0; }
  [[ -n ${seen[$path]:-} ]] && return 0
  seen[$path]=1
  readwrite+=("$(quote "$path")")
}

add_path "$STATE_DIR"
add_path "$LOG_DIR"
for path in "${EXTRA_PATHS[@]}"; do
  add_path "$path"
done

{
  echo "# Managed by install-systemd.sh"
  cat <<EOF
[Unit]
Description=Directory Cleaner
After=local-fs.target

[Service]
Type=simple
# 不加引号：systemd 245（Ubuntu 20.04）不会为 WorkingDirectory= 去引号。
WorkingDirectory=$STATE_DIR
ExecStart=/opt/directory-cleaner/dircleaner-cli -config $(quote "$CONFIG")
Restart=on-failure
RestartSec=10
User=$SERVICE_USER
Group=$SERVICE_GROUP
NoNewPrivileges=true
ProtectSystem=full
EOF
  for path in "${readwrite[@]}"; do
    echo "ReadWritePaths=$path"
  done
  cat <<'EOF'

[Install]
WantedBy=multi-user.target
EOF
} >"$unit"

systemctl daemon-reload
systemctl enable "$NAME.service" >/dev/null
systemctl restart "$NAME.service"
sleep 1
if ! systemctl is-active --quiet "$NAME.service"; then
  echo "服务未能保持运行，最近日志：" >&2
  journalctl -u "$NAME.service" -n 30 --no-pager >&2 || true
  exit 1
fi
systemctl --no-pager --lines=0 status "$NAME.service" || true
echo "已写入 $unit"
echo "查看日志: journalctl -u $NAME -f"
