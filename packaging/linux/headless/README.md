# Directory Cleaner 无界面版部署说明（Linux amd64 / arm64）

本部署包是 Directory Cleaner 的**纯净无界面版**：只包含纯静态的 `dircleaner-cli` 与 systemd 服务配置，不含桌面界面，不依赖 GTK / WebKitGTK，可在无桌面的 Ubuntu 20.04、22.04、24.04（amd64 / arm64）上运行。

程序按“容量红线”清理旧文件：当被监控目录的普通文件总量严格超过 `trigger_bytes` 时，按修改时间从旧到新删除文件，直到剩余量降到 `target_bytes` 以下。

> 安全默认：安装后的配置为 `dry_run: true`，只扫描并写审计日志，**不会删除任何文件**。确认预演结果后，再手动改为真实删除（没有回收站，删除不可恢复）。

## 一、部署包内容

```
directory-cleaner/
├── dircleaner-cli                  主程序（静态链接，无图形/glibc 依赖）
├── install.sh                      一键部署 / 升级脚本（创建用户、配置、ACL、systemd 服务）
├── README.md                       本说明
├── directory-cleaner.yaml.example  带完整注释的配置示例
├── LICENSE
├── VERSION.json                    构建元数据（版本、架构、Go 版本等）
├── licenses/                       第三方许可证
└── deploy/
    ├── install-systemd.sh          生成 / 更新 systemd unit 的脚本
    ├── directory-cleaner.service   systemd unit 模板（参考用）
    ├── start.sh                   固定工作目录的启动包装
    └── README.md                   部署脚本补充说明
```

## 二、快速部署

从 Releases 下载对应架构的压缩包，文件名形如
`directory-cleaner-headless-<版本>-linux-<架构>.tar.gz`，其中 `<架构>` 为 `amd64` 或 `arm64`（`uname -m`：`x86_64` 对应 `amd64`，`aarch64` 对应 `arm64`）。可先用 Release 页的 `SHA256SUMS` 校验文件：

```bash
sha256sum -c SHA256SUMS --ignore-missing
```

解压并安装（把 `/path/to/data` 换成真正要清理的业务目录，必须是绝对路径）：

```bash
tar -xzf directory-cleaner-headless-<版本>-linux-<架构>.tar.gz
sudo bash directory-cleaner/install.sh /path/to/data
```

`install.sh` 会依次完成：

1. 把程序与部署脚本安装到 `/opt/directory-cleaner/`；
2. 创建系统用户/组 `directory-cleaner`（无登录 shell）、状态目录 `/var/lib/directory-cleaner`、日志目录 `/var/log/directory-cleaner`；
3. 首次写入 `/etc/directory-cleaner/config.yaml`（**已存在则保留，不覆盖**）；
4. 用 `setfacl` 给服务账号授予被清理目录的读写删权限，并补齐上级目录的进入权限（需要系统有 `acl` 包：`sudo apt-get install -y acl`）；
5. 以服务账号身份预演一次（`-once -dry-run`，不删文件）；
6. 调用 `deploy/install-systemd.sh` 生成 `/etc/systemd/system/directory-cleaner.service`，随后 `enable` 并启动服务。

说明：

- 程序本体固定在 `/opt/directory-cleaner`，**不要**把程序放进被清理目录，否则它可能被当作旧文件删除；`install.sh` 也会拒绝把 `/opt`、`/usr`、`/etc` 等目录当作被清理目录。
- 安装完成后，解压出来的目录可以删除：`rm -rf -- directory-cleaner`。
- 安装脚本只接受一个被清理目录；需要清理多个目录时，先完成部署，再按第四节编辑配置文件添加。

### 部署后检查

```bash
systemctl status directory-cleaner --no-pager     # 应为 active (running)
sudo journalctl -u directory-cleaner -n 30 --no-pager
sudo sh -c 'tail -n 5 /var/log/directory-cleaner/dir-cleaner-*.jsonl'
```

> 查看审计日志时请用 `sudo sh -c '...'`：`/var/log/directory-cleaner` 权限为 0750，普通用户 shell 无法展开 `*.jsonl`。

## 三、systemd 服务配置

安装脚本会把服务配置写到 `/etc/systemd/system/directory-cleaner.service`，内容形如：

```ini
# Managed by install-systemd.sh
[Unit]
Description=Directory Cleaner
After=local-fs.target

[Service]
Type=simple
WorkingDirectory=/var/lib/directory-cleaner
ExecStart=/opt/directory-cleaner/dircleaner-cli -config "/etc/directory-cleaner/config.yaml"
Restart=on-failure
RestartSec=10
User=directory-cleaner
Group=directory-cleaner
NoNewPrivileges=true
ProtectSystem=full
ReadWritePaths="/var/lib/directory-cleaner"
ReadWritePaths="/var/log/directory-cleaner"
ReadWritePaths="/path/to/data"

[Install]
WantedBy=multi-user.target
```

- 服务名固定为 `directory-cleaner`，开机自启；服务启动后立即扫描一次，随后按 `scan_interval` 周期扫描；
- 相对路径（如 `audit_log_dir: logs`）以 `WorkingDirectory=/var/lib/directory-cleaner` 为基准，建议在配置中全部写绝对路径；
- `ReadWritePaths` 会包含状态目录、日志目录与所有传给 `install-systemd.sh` 的数据目录；
- 该配置兼容 Ubuntu 20.04 的 systemd 245、22.04 的 systemd 249 与 24.04 的 systemd 255：`WorkingDirectory=` 不加引号（systemd 245 不会为该字段去引号），`ReadWritePaths=` 的引号在三个版本均可正确解析；
- 需要手工生成或更新 unit 时使用随包的部署脚本（**不要直接复制模板**）：

  ```bash
  sudo /opt/directory-cleaner/deploy/install-systemd.sh \
    --config /etc/directory-cleaner/config.yaml /path/to/data
  ```

  脚本支持 `--name`、`--user`、`--group`、`--force`；重复执行会更新由本脚本生成的 unit；遇到非本脚本生成的 unit 会拒绝覆盖。

## 四、配置文件：位置、修改与生效

服务实际读取的配置文件只有：

```
/etc/directory-cleaner/config.yaml
```

`/opt/directory-cleaner/directory-cleaner.yaml.example` 只是带注释的参考示例，修改它不影响服务。

### 1. 编辑

```bash
sudo nano /etc/directory-cleaner/config.yaml
```

首次安装生成的配置：

```yaml
version: 1

defaults:
  scan_interval: 1h
  stable_for: 10s
  min_age: 24h
  max_workers: 4
  dry_run: true
  audit_log_dir: /var/log/directory-cleaner
  audit_log_max_bytes: 10MB

directories:
  - name: audit-logs
    path: /var/log/directory-cleaner
    trigger_bytes: 100MB
    target_bytes: 80MB
  - name: business-data
    path: /path/to/data
    trigger_bytes: 100GB
    target_bytes: 80GB
```

常用字段：

| 字段 | 说明 |
| --- | --- |
| `defaults.dry_run` | `true` 只预演；`false` 真实删除。也可在单个目录下写 `dry_run` 覆盖 |
| `defaults.scan_interval` | 连续运行时的扫描周期，如 `30m`、`1h`；服务启动后先立即扫描一次 |
| `defaults.min_age` | 只处理最后修改时间早于该时长的文件，如 `24h` |
| `defaults.stable_for` | 删除前观察文件大小/修改时间是否稳定的等待时间，默认 `10s` |
| `defaults.audit_log_dir` | 审计日志目录，服务模式下请写绝对路径 |
| `defaults.audit_log_max_bytes` | 单个日志文件上限，`0` 表示不轮转 |
| `directories[].name` | 审计日志中的目录名称，不能重复 |
| `directories[].path` | 要清理的根目录（绝对路径） |
| `directories[].trigger_bytes` | 目录总量**严格超过**该值才触发清理 |
| `directories[].target_bytes` | 清理到剩余量 **≤** 该值停止，必须小于 `trigger_bytes` |

容量支持 `KB/MB/GB/TB`（1024 进制，可写小数）；时长使用 Go duration 写法，如 `30s`、`5m`、`1h30m`。

### 2. 改完如何生效

服务为连续运行模式，只在启动时读取配置，所以修改后需要重启：

```bash
# 推荐：先校验配置并预演一次（-dry-run 强制只预演，即使配置里 dry_run 已是 false）
sudo -u directory-cleaner /opt/directory-cleaner/dircleaner-cli \
  -config /etc/directory-cleaner/config.yaml -once -dry-run

# 让配置生效
sudo systemctl restart directory-cleaner

# 确认
systemctl status directory-cleaner --no-pager
sudo journalctl -u directory-cleaner -n 30 --no-pager
```

预演命令退出码：`0` 成功，`1` 运行失败，`2` 参数或配置错误。配置错误时先修正再重启。

### 3. 切换为真实删除

确认预演日志中的计划删除路径和容量无误后，把 `dry_run: true` 改为 `false` 并重启：

```bash
sudo sed -i 's/^  dry_run: true$/  dry_run: false/' /etc/directory-cleaner/config.yaml
sudo systemctl restart directory-cleaner
```

也可以直接用 `nano` 编辑。**真实删除没有回收站，删除不可恢复**；建议保持较高的 `min_age` 观察一段时间。

### 4. 新增被清理目录

1. 在 `/etc/directory-cleaner/config.yaml` 的 `directories:` 下追加一项（`name`、`path`、`trigger_bytes`、`target_bytes`）；
2. 授权服务账号访问新目录：

   ```bash
   sudo setfacl -R -m u:directory-cleaner:rwX /新目录
   sudo setfacl -R -d -m u:directory-cleaner:rwX /新目录
   ```

   并确认上级目录可进入（`namei -l /新目录`，必要时给上级目录补 `u:directory-cleaner:x`）。

3. 重跑服务安装脚本，把**所有**被清理目录都列上，以更新 unit 的 `ReadWritePaths`（不会修改你的配置）：

   ```bash
   sudo /opt/directory-cleaner/deploy/install-systemd.sh \
     --config /etc/directory-cleaner/config.yaml \
     /path/to/data /新目录
   ```

4. `sudo systemctl restart directory-cleaner` 让配置生效。

## 五、升级

1. 解压新版本压缩包；
2. 用相同的数据目录再执行一次安装脚本：

   ```bash
   sudo bash directory-cleaner/install.sh /path/to/data
   ```

脚本会更新 `/opt/directory-cleaner` 下的程序与文档、保留 `/etc/directory-cleaner/config.yaml` 原配置、重新生成 unit 并重启服务。升级前请确保数据目录参数与首次安装一致（它只用于更新 `ReadWritePaths`，不会改写已有配置）。

## 六、常用命令

### 服务管理

```bash
systemctl status directory-cleaner --no-pager          # 查看状态
sudo systemctl start directory-cleaner                 # 启动
sudo systemctl stop directory-cleaner                  # 停止
sudo systemctl restart directory-cleaner               # 重启（改配置后）
sudo systemctl enable directory-cleaner                # 开机自启（安装脚本已做）
sudo systemctl disable --now directory-cleaner         # 取消自启并停止
sudo journalctl -u directory-cleaner -n 50 --no-pager  # 最近 50 行服务日志
sudo journalctl -u directory-cleaner -f                # 实时跟踪服务日志
```

### 配置与预演

```bash
sudo nano /etc/directory-cleaner/config.yaml           # 编辑配置
sudo cat /etc/directory-cleaner/config.yaml            # 查看当前配置

# 手动预演一次（不删文件，用于校验配置）
sudo -u directory-cleaner /opt/directory-cleaner/dircleaner-cli \
  -config /etc/directory-cleaner/config.yaml -once -dry-run

# 手动真实执行一次（谨慎：即使配置里 dry_run: true 也会真实删除）
sudo -u directory-cleaner /opt/directory-cleaner/dircleaner-cli \
  -config /etc/directory-cleaner/config.yaml -once -execute

/opt/directory-cleaner/dircleaner-cli -version         # 查看版本
/opt/directory-cleaner/dircleaner-cli -h               # 查看命令行参数
```

### 审计日志

```bash
sudo ls -l /var/log/directory-cleaner/
sudo sh -c 'tail -n 20 /var/log/directory-cleaner/dir-cleaner-*.jsonl'
sudo sh -c 'grep summary /var/log/directory-cleaner/dir-cleaner-*.jsonl | tail -n 5'
```

日志为 JSONL，每行一个事件：`scan`（扫描开始）、`delete`（计划/真实删除，`"reason":"dry_run"` 表示预演）、`summary`（本轮汇总）。

### 权限与系统时间排查

```bash
namei -l /path/to/data                                            # 检查路径每一级的权限
sudo -u directory-cleaner test -w /path/to/data && echo writable
timedatectl                                                       # 查看时间、时区、NTP 同步状态
sudo timedatectl set-timezone Asia/Shanghai
sudo timedatectl set-ntp true                                     # 开启自动对时（需能访问 NTP 服务器）
```

系统时间偏差过大会影响 `min_age`（按修改时间计算文件年龄）和日志时间戳，部署后请确认 `System clock synchronized: yes`。

### 卸载

```bash
sudo systemctl disable --now directory-cleaner
sudo rm -f /etc/systemd/system/directory-cleaner.service
sudo systemctl daemon-reload
sudo rm -rf /opt/directory-cleaner
# 可选：连同配置、日志、状态目录与服务账号一起清理（确认路径无误后执行）
sudo rm -rf /etc/directory-cleaner /var/log/directory-cleaner /var/lib/directory-cleaner
sudo userdel directory-cleaner 2>/dev/null || true
sudo groupdel directory-cleaner 2>/dev/null || true
```

## 七、常见问题

| 现象 | 处理 |
| --- | --- |
| `systemctl status` 显示 `bad unit file setting` | 确认 unit 中 `WorkingDirectory=` 没有带双引号；本包脚本已按 Ubuntu 20.04 的 systemd 245 兼容方式生成。仍出现时可执行 `sudo sed -i 's/"//g' /etc/systemd/system/directory-cleaner.service && sudo systemctl daemon-reload && sudo systemctl restart directory-cleaner` |
| 安装提示缺少 `setfacl` | 执行 `sudo apt-get install -y acl` 后重新运行安装脚本 |
| 服务起不来，日志报目录不存在或权限不足 | 确认配置里的 `path` 存在且服务账号有权限；用 `namei -l <path>` 检查上级目录；把该目录传给 `deploy/install-systemd.sh` 重新生成 unit |
| 手动预演报配置错误（退出码 2） | 检查 YAML 缩进、`version: 1`、`trigger_bytes > target_bytes >= 0` 以及必填的 `path` |
| `tail /var/log/directory-cleaner/*.jsonl` 提示不存在 | 用 `sudo sh -c 'tail ...'`，原因见上文 |
| 目录总量没到触发线，日志没有删除记录 | 正常：`under trigger ...` 表示未超过 `trigger_bytes`，无需清理 |
| 审计日志目录位于被清理目录内 | 日志文件也会计入容量并可能被同一套规则清理（正在写入的当前日志除外），建议保持日志目录独立 |
| 想在有桌面的 Ubuntu 22.04 / 24.04 上用图形界面 | 请改用 Releases 中的 `.deb` 安装包（`+ubuntu22.04` / `+ubuntu24.04`）；Ubuntu 20.04 只提供本无界面部署包 |

更多配置字段说明见 `/opt/directory-cleaner/directory-cleaner.yaml.example` 与仓库 `docs/configuration.md`。
