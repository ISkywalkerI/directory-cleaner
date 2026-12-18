#!/usr/bin/env bash
# Directory Cleaner 无界面版一键部署 / 更新 / 应用配置脚本（Ubuntu 20.04 / 22.04 / 24.04，systemd）
# 用法:
#   sudo bash install.sh [--config PATH] [被清理目录...]
#   - 首次安装（配置文件不存在）: 至少传一个被清理目录，脚本会生成初始配置；
#   - 之后重新运行（不带目录参数）: 从配置文件的 directories[].path 读取全部目录；
#   - 传入目录参数: 以参数列表覆盖从配置文件读取的路径列表（不会修改配置文件）。
set -euo pipefail

PREFIX=/opt/directory-cleaner
CONFIG=/etc/directory-cleaner/config.yaml
SERVICE_NAME=directory-cleaner
SERVICE_USER=directory-cleaner
SERVICE_GROUP=directory-cleaner
STATE_DIR=/var/lib/directory-cleaner
LOG_DIR=/var/log/directory-cleaner
SRC="$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")"

usage() {
  cat <<'EOF'
用法: sudo bash install.sh [选项] [被清理目录...]

  --config PATH   配置文件（默认 /etc/directory-cleaner/config.yaml）
  -h, --help      显示帮助

说明:
  首次安装（配置文件不存在）时需要至少传入一个被清理目录，脚本会生成初始配置。
  之后每次修改配置或升级后，重新运行本脚本即可（无需再传目录）：
    sudo /opt/directory-cleaner/install.sh
  脚本会从配置文件的 directories[].path 读取全部目录，依次完成预演校验、
  ACL 授权、重新生成 systemd 服务（ReadWritePaths 包含全部目录）并重启服务。
  若在命令行传入目录，则以参数列表覆盖从配置文件读取的路径列表（不修改 YAML）。
EOF
}

ARGS_DIRS=()
while (($#)); do
  case "$1" in
    --config)
      CONFIG=${2:?缺少 --config 的值}
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    --)
      shift
      ARGS_DIRS+=("$@")
      break
      ;;
    -*)
      echo "未知选项: $1" >&2
      usage >&2
      exit 2
      ;;
    *)
      ARGS_DIRS+=("$1")
      shift
      ;;
  esac
done
CONFIG="$(realpath -m -- "$CONFIG")"

[ "$(id -u)" -eq 0 ] || { echo "请用 sudo 运行: sudo bash install.sh [被清理目录...]" >&2; exit 1; }
command -v systemctl >/dev/null 2>&1 || { echo "未找到 systemctl，本机不是 systemd 主机" >&2; exit 1; }
if [ ! -x "$SRC/dircleaner-cli" ] || [ ! -x "$SRC/deploy/install-systemd.sh" ]; then
  echo "部署包不完整：请在解压后的目录或 /opt/directory-cleaner 中运行本脚本" >&2
  exit 1
fi

if [ -r /etc/os-release ]; then
  # shellcheck disable=SC1091
  OS_PRETTY="$(. /etc/os-release && printf '%s' "${PRETTY_NAME:-unknown}")"
else
  OS_PRETTY=unknown
fi
echo "系统: $OS_PRETTY $(uname -m)"

# 校验架构：架构不匹配或动态库缺失时这里会直接失败。
if ! "$SRC/dircleaner-cli" -version >/dev/null 2>&1; then
  echo "无法运行 dircleaner-cli：当前机器架构 $(uname -m) 可能与部署包不一致" >&2
  exit 1
fi

echo "== 1/5 安装程序到 $PREFIX"
install -d -m 0755 "$PREFIX/deploy"
if [ "$SRC" != "$PREFIX" ]; then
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
    for f in "$SRC"/licenses/*; do
      if [ -f "$f" ]; then
        install -m 0644 "$f" "$PREFIX/licenses/"
      fi
    done
  fi
  install -m 0755 "$SRC/install.sh" "$PREFIX/install.sh"
else
  [ -x "$PREFIX/dircleaner-cli" ] || { echo "缺少 $PREFIX/dircleaner-cli" >&2; exit 1; }
  [ -x "$PREFIX/install.sh" ] || install -m 0755 "$SRC/install.sh" "$PREFIX/install.sh"
fi

echo "== 2/5 创建服务用户与目录"
getent group "$SERVICE_GROUP" >/dev/null || groupadd --system "$SERVICE_GROUP"
getent passwd "$SERVICE_USER" >/dev/null || useradd --system --gid "$SERVICE_GROUP" \
  --home-dir "$STATE_DIR" --shell /usr/sbin/nologin --no-create-home "$SERVICE_USER"
install -d -o "$SERVICE_USER" -g "$SERVICE_GROUP" -m 0750 "$STATE_DIR" "$LOG_DIR"
install -d -o root -g root -m 0755 "$(dirname "$CONFIG")"

echo "== 3/5 解析被清理目录"
extract_config_dirs() {
  awk '
    /^[[:space:]]*$/ { next }
    /^[[:space:]]*#/ { next }
    /^directories:[[:space:]]*$/ { in_dirs = 1; next }
    in_dirs && /^[^[:space:]-]/ { in_dirs = 0 }
    in_dirs && /^[[:space:]]*(-[[:space:]]+)?path:[[:space:]]*/ {
      line = $0
      sub(/^[[:space:]]*(-[[:space:]]+)?path:[[:space:]]*/, "", line)
      sub(/[[:space:]]+#.*$/, "", line)
      if (line ~ /^".*"$/ || line ~ /^\047.*\047$/) {
        line = substr(line, 2, length(line) - 2)
      }
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", line)
      if (line != "") print line
    }
  ' "$1"
}

declare -a DIRS=()
declare -A DIR_SEEN=()
add_dir() {
  local raw=$1 abs
  [ -n "$raw" ] || return 0
  abs="$(realpath -m -- "$raw")"
  [ -d "$abs" ] || { echo "目录不存在: $abs" >&2; return 1; }
  case "$abs" in
    /|/opt|/opt/directory-cleaner|/opt/directory-cleaner/*|/usr|/usr/*|/etc|/etc/*)
      echo "拒绝把程序目录或系统目录作为被清理目录: $abs" >&2
      return 1
      ;;
  esac
  if [ -z "${DIR_SEEN[$abs]:-}" ]; then
    DIR_SEEN[$abs]=1
    DIRS+=("$abs")
  fi
}

if [ "${#ARGS_DIRS[@]}" -gt 0 ]; then
  DIR_SOURCE="命令行参数"
  for d in "${ARGS_DIRS[@]}"; do
    add_dir "$d"
  done
elif [ -f "$CONFIG" ]; then
  DIR_SOURCE="配置文件 $CONFIG"
  mapfile -t CONFIG_PATHS < <(extract_config_dirs "$CONFIG")
  if [ "${#CONFIG_PATHS[@]}" -eq 0 ]; then
    echo "配置文件中未找到 directories[].path: $CONFIG" >&2
    exit 1
  fi
  for d in "${CONFIG_PATHS[@]}"; do
    add_dir "$d"
  done
else
  echo "配置文件不存在且未传入被清理目录: $CONFIG" >&2
  usage >&2
  exit 2
fi
echo "目录来源: $DIR_SOURCE"
printf '  %s\n' "${DIRS[@]}"

echo "== 4/5 准备配置 $CONFIG"
if [ -f "$CONFIG" ]; then
  echo "配置已存在，保留原文件不改写"
  chmod 0644 "$CONFIG"
else
  declare -A NAME_SEEN=([audit-logs]=1)
  {
    cat <<EOF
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
EOF
    for d in "${DIRS[@]}"; do
      base="$(basename "$d")"
      if [ -z "$base" ] || [ "$base" = "/" ]; then
        base="data"
      fi
      name="$base"
      n=1
      while [ -n "${NAME_SEEN[$name]:-}" ]; do
        n=$((n + 1))
        name="${base}-${n}"
      done
      NAME_SEEN[$name]=1
      printf '  - name: %s\n    path: %s\n    trigger_bytes: 100GB\n    target_bytes: 80GB\n' "$name" "$d"
    done
  } >"$CONFIG"
  chmod 0644 "$CONFIG"
  echo "已生成初始配置"
fi

echo "== 5/5 授权、预演并更新 systemd 服务"
if ! command -v setfacl >/dev/null 2>&1; then
  echo "缺少 setfacl，请先执行: sudo apt-get install -y acl" >&2
  exit 1
fi
for dir in "${DIRS[@]}"; do
  # 服务账号自己的文件/目录不能设置同名命名 ACL（setfacl 会报 Invalid argument），
  # 它们本来就归服务账号所有，跳过即可。
  if ! find "$dir" \( -type f -o -type d \) ! -user "$SERVICE_USER" -exec setfacl -m "u:${SERVICE_USER}:rwX" {} +; then
    echo "setfacl 失败：$dir 所在文件系统可能不支持 ACL（例如 exFAT/NTFS）。请改用支持 ACL 的文件系统，或手动授权给 $SERVICE_USER。" >&2
    exit 1
  fi
  if ! find "$dir" -type d ! -user "$SERVICE_USER" -exec setfacl -d -m "u:${SERVICE_USER}:rwX" {} +; then
    echo "setfacl 默认 ACL 设置失败：$dir" >&2
    exit 1
  fi
  # 服务账号需要能进入数据目录的每一级上级目录；只补 x 权限，不授予列目录权限。
  parent="$(dirname "$dir")"
  while [ "$parent" != "/" ] && [ "$parent" != "." ]; do
    if ! sudo -u "$SERVICE_USER" test -x "$parent" 2>/dev/null; then
      setfacl -m "u:${SERVICE_USER}:x" "$parent" || true
    fi
    parent="$(dirname "$parent")"
  done
  if ! sudo -u "$SERVICE_USER" ls "$dir" >/dev/null 2>&1 || ! sudo -u "$SERVICE_USER" test -w "$dir"; then
    echo "服务账号无法访问 $dir，请检查路径权限: namei -l $dir" >&2
    exit 1
  fi
done

# 以服务账号预演校验配置（-dry-run 会强制只预演，不删除文件）。
sudo -u "$SERVICE_USER" "$PREFIX/dircleaner-cli" -config "$CONFIG" -once -dry-run
# 重新生成 unit（ReadWritePaths = 状态/日志目录 + 所有目录）并重启服务。
"$PREFIX/deploy/install-systemd.sh" --config "$CONFIG" "${DIRS[@]}"

echo
echo "部署完成。"
echo "  目录来源: $DIR_SOURCE"
for d in "${DIRS[@]}"; do
  echo "  被清理目录: $d"
done
echo "  服务状态: systemctl status $SERVICE_NAME --no-pager"
echo "  服务日志: journalctl -u $SERVICE_NAME -n 50 --no-pager"
echo "  审计日志: sudo sh -c 'tail -n 5 $LOG_DIR/dir-cleaner-*.jsonl'"
echo "  配置文件: $CONFIG（当前 dry_run: true 时只预演，不会删除文件）"
echo "  修改配置后重新应用（自动读取配置里的目录）: sudo $PREFIX/install.sh"
echo "  确认预演无误后把 dry_run 改为 false，再执行: sudo $PREFIX/install.sh"
