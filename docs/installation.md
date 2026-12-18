# 安装、升级与卸载

## Windows

### 安装

1. 从 Releases 下载 `DirectoryCleaner-<版本>-Setup.exe`，核对页面上的 SHA256；
2. 双击运行。安装器为**每用户**安装，写入 `%LocalAppData%\Programs\Directory Cleaner`，不请求管理员权限；
3. 安装完成后自动启动；开始菜单与（可选）桌面有快捷方式。

安装内容：

```
dircleaner-gui.exe            桌面界面
dircleaner-cli.exe            无界面 CLI / 服务主体
directory-cleaner.yaml        首次安装生成的配置（仅当不存在时写入）
directory-cleaner.yaml.example 带完整注释的参考配置
deploy\install-nssm.ps1       服务安装脚本（界面调用）
deploy\install-systemd.sh     Linux 无界面主机的服务安装脚本（随包分发）
deploy\start.ps1              固定工作目录的启动包装
tools\nssm.exe                NSSM 2.24-101-g897c7ad（public domain）
licenses\                     NSSM README、Go/yaml/Wails 许可证
VERSION.json                  构建元数据
```

- **配置与审计日志**默认写在安装目录（该目录对当前用户可写），卸载时保留；
- 未安装 WebView2 时安装器会提示，CLI 不受影响；
- 安装包没有代码签名，SmartScreen 可能提示"未知发布者"：核对 SHA256 后选择"更多信息 → 仍要运行"。

### 升级

直接运行新版安装器覆盖安装。安装器沿用同一 `AppId`，`directory-cleaner.yaml` 使用 `onlyifdoesntexist`，升级不会覆盖；程序文件与 `VERSION.json` 会更新。

### 卸载

设置 → 应用 → Directory Cleaner → 卸载。若检测到 `directory-cleaner` 服务，会请求提权并用 NSSM 移除；取消则中止卸载，避免留下指向已删除文件的坏服务。

卸载保留：`directory-cleaner.yaml`、`logs\`、`%AppData%\DirectoryCleaner\settings.json`。彻底清理需手动删除。

## Ubuntu 22.04 / 24.04（amd64 / arm64）

> Ubuntu 20.04 不提供 GUI 与 `.deb`，请使用下文“Ubuntu 无界面部署包”。

### 安装

按系统版本与架构选择包（ABI 不兼容，不能混用）：

```bash
# 架构用 dpkg --print-architecture 确认：amd64 或 arm64
sudo apt install ./directory-cleaner_<版本>-1+ubuntu22.04_$(dpkg --print-architecture).deb   # 22.04（WebKitGTK 4.0）
sudo apt install ./directory-cleaner_<版本>-1+ubuntu24.04_$(dpkg --print-architecture).deb   # 24.04（WebKitGTK 4.1）
```

也可以双击用软件中心安装。安装后：

| 路径 | 说明 |
| --- | --- |
| `/opt/directory-cleaner/` | 两个二进制与 `deploy/` 参考脚本 |
| `/usr/bin/directory-cleaner-cli` | CLI 符号链接 |
| `/usr/bin/directory-cleaner-gui` | GUI 符号链接 |
| `/etc/directory-cleaner/` | 服务安装时复制配置到此（普通使用不占用） |
| `/var/lib/directory-cleaner/` | 服务工作目录（相对路径基准） |
| `/var/log/directory-cleaner/` | 建议的审计目录（服务用户可写） |
| `/opt/directory-cleaner/deploy/install-systemd.sh` | 无界面主机的服务安装脚本 |
| `/usr/share/applications/directory-cleaner.desktop` | 应用入口 |

`postinst` 会创建系统用户/组 `directory-cleaner`（home 为 `/var/lib/directory-cleaner`，无登录 shell），并准备上述目录。

**配置位置**：GUI 在安装目录不可写时会使用 `~/.config/DirectoryCleaner/directory-cleaner.yaml`；首次启动可在界面「常规」页创建并保存。

### 升级

```bash
sudo apt install ./directory-cleaner_<新版本>-1+ubuntuXX.04_$(dpkg --print-architecture).deb
```

### 卸载

```bash
sudo apt remove directory-cleaner     # 保留 /var/log、/var/lib 与 /etc 下的数据
sudo apt purge directory-cleaner      # 同时删除服务用户、日志与状态目录
```

`prerm` 只会停止并删除带 `# Managed by Directory Cleaner GUI` 或 `# Managed by install-systemd.sh` 标记的 unit，不会碰用户自建的服务。

## Ubuntu 无界面部署包（20.04 / 22.04 / 24.04，amd64 / arm64）

面向无桌面主机，只包含纯静态 `dircleaner-cli` 与 systemd 服务配置，不依赖 GTK / WebKitGTK；这是 Ubuntu 20.04 的唯一部署方式。Release 资产名为 `directory-cleaner-headless-<版本>-linux-<架构>.tar.gz`（`<架构>` 为 `amd64` 或 `arm64`）。

### 安装

从 Releases 下载并核对 `SHA256SUMS` 后：

```bash
tar -xzf directory-cleaner-headless-<版本>-linux-<架构>.tar.gz
sudo bash directory-cleaner/install.sh /srv/data       # 换成真正要清理的目录
```

`install.sh` 会：

- 把程序、`deploy/`、`README.md`、配置示例、许可证与 `install.sh` 自身安装到 `/opt/directory-cleaner/`；
- 创建系统用户/组 `directory-cleaner`，以及 `/var/lib/directory-cleaner`、`/var/log/directory-cleaner`、`/etc/directory-cleaner`；
- 解析被清理目录：**不传目录参数时从已有配置的 `directories[].path` 读取；传入目录参数时以参数为准**。首次安装（配置不存在）必须至少传一个目录（可多个），脚本会生成初始配置；已存在配置保留不覆盖，默认 `dry_run: true`；
- 用 `setfacl` 给服务账号授予所有被清理目录的读写删权限并补齐上级目录的进入权限（需要 `acl` 包：`sudo apt-get install -y acl`）；
- 以服务账号预演一次，再调用 `/opt/directory-cleaner/deploy/install-systemd.sh` 生成 `/etc/systemd/system/directory-cleaner.service`（`ReadWritePaths` 包含全部被清理目录）并 `enable` + 启动。

### 配置与生效

服务只读取 `/etc/directory-cleaner/config.yaml`。修改配置（增删目录、改容量、改 `dry_run`）或升级后，直接重新运行已安装的安装脚本即可，无需再传目录：

```bash
sudo /opt/directory-cleaner/install.sh
```

它会从 YAML 的 `directories[].path` 自动读取全部目录，依次完成 ACL 授权、预演校验、更新 unit 并重启服务；命令行传目录时则以参数覆盖 YAML 路径（不修改 YAML）。如果只改了 `dry_run`/阈值而目录未变，也可以只执行 `sudo systemctl restart directory-cleaner`。

生成的 systemd unit 兼容 Ubuntu 20.04（systemd 245）、22.04（249）与 24.04（255）：`WorkingDirectory=` 不带引号（systemd 245 不会为该字段去引号），`ReadWritePaths=` 的引号在三个版本均可正确解析。完整字段说明、常用命令、升级与卸载见包内 `README.md`。

## 无界面主机（服务器）

没有图形会话时不要启动 GUI，只使用 `dircleaner-cli`；Ubuntu 主机可直接使用上文的“Ubuntu 无界面部署包”，Windows 主机使用下文的 CLI/NSSM 流程。

### Windows Server

```powershell
# 管理员 PowerShell：静默安装，不启动界面
Start-Process .\DirectoryCleaner-<版本>-Setup.exe `
  -ArgumentList '/VERYSILENT','/SUPPRESSMSGBOXES','/NORESTART','/LOG=C:\setup.log' -Wait

$root = "$env:LOCALAPPDATA\Programs\Directory Cleaner"
# 编辑 $root\directory-cleaner.yaml 后先预演
& "$root\dircleaner-cli.exe" -config "$root\directory-cleaner.yaml" -once -dry-run
# 注册服务
& "$root\deploy\install-nssm.ps1" -Root $root -ServiceName directory-cleaner
```

服务以 LocalSystem 运行，日志在 `$root\nssmlogs\`。若要让服务与用户 profile 解耦，把 `dircleaner-cli.exe`、配置、`deploy\install-nssm.ps1`、`tools\nssm.exe` 复制到 `C:\Program Files\Directory Cleaner`，再用 `-Root` 指向该目录。

### Ubuntu Server

```bash
sudo apt install ./directory-cleaner_<版本>-1+ubuntu24.04_$(dpkg --print-architecture).deb
sudo install -d -m 0755 /etc/directory-cleaner
sudo cp /path/to/your.yaml /etc/directory-cleaner/config.yaml

sudo -u directory-cleaner /opt/directory-cleaner/dircleaner-cli \
  -config /etc/directory-cleaner/config.yaml -once -dry-run

sudo /opt/directory-cleaner/deploy/install-systemd.sh \
  --config /etc/directory-cleaner/config.yaml /srv/data
```

脚本会创建 `/var/lib/directory-cleaner` 与 `/var/log/directory-cleaner`、生成 unit（含 `WorkingDirectory=/var/lib/directory-cleaner` 与追加的 `ReadWritePaths`）、enable 并 restart。重复执行即更新；遇到非本脚本生成的 unit 会拒绝覆盖，需加 `--force`。

服务账号还需要文件系统权限（读写删业务文件），例如：

```bash
sudo setfacl -R -m u:directory-cleaner:rwX /srv/data
sudo setfacl -R -d -m u:directory-cleaner:rwX /srv/data
```

## 后台服务

### Windows（NSSM）

界面「服务」页 → 安装。服务名固定 `directory-cleaner`，以 LocalSystem 运行，`AppDirectory` 为安装目录；日志在 `nssmlogs\service.out.log` 与 `.err.log`。

命令行等价操作（管理员 PowerShell）：

```powershell
.\deploy\install-nssm.ps1 -Root . -ServiceName directory-cleaner
Get-Service directory-cleaner
.\tools\nssm.exe remove directory-cleaner confirm
```

服务读取安装目录下的 `directory-cleaner.yaml`，请先保存配置再安装服务。

### Ubuntu（systemd）

界面「服务」页 → 安装，会通过 `pkexec` 提权：

- 复制当前配置到 `/etc/directory-cleaner/config.yaml`；
- 生成 `/etc/systemd/system/directory-cleaner.service`；
- `WorkingDirectory=/var/lib/directory-cleaner`，`ExecStart=/opt/directory-cleaner/dircleaner-cli -config /etc/directory-cleaner/config.yaml`；
- `ReadWritePaths` 自动包含审计目录、被清理目录与状态目录。

因此**服务模式下的相对路径以 `/var/lib/directory-cleaner` 为基准**，建议把 `audit_log_dir` 写成绝对路径（例如 `/var/log/directory-cleaner`）。修改配置后重新点一次「安装服务」即可覆盖 unit 与配置副本并重启。

无界面主机不要走 `pkexec` 这条路，直接执行 `sudo /opt/directory-cleaner/deploy/install-systemd.sh`（见上一节），它生成同样的 unit。

手动查看：

```bash
systemctl status directory-cleaner
journalctl -u directory-cleaner -n 50
```

## 从 v0.1.x 升级

| 项 | v0.1.x | v1.0 |
| --- | --- | --- |
| CLI 文件名 | `dircleaner` | `dircleaner-cli` |
| 服务名 | `DirectoryCleaner` | `directory-cleaner` |
| 分发方式 | zip / tar.gz | Setup.exe / deb |

步骤：

1. 停止并移除旧服务：
   ```powershell
   nssm remove DirectoryCleaner confirm
   ```
   ```bash
   sudo systemctl disable --now DirectoryCleaner.service
   ```
2. 安装新包；
3. 沿用旧 YAML 配置（字段未变），旧的 `dir-cleaner-*.jsonl` 仍可在界面「审计」页读取；
4. 如需后台服务，在界面重新安装一次。

## 排障

| 现象 | 处理 |
| --- | --- |
| Windows 双击无界面 | 安装 WebView2 运行时；或改用 `dircleaner-cli.exe` |
| 服务安装报"未找到无界面程序" | `dircleaner-cli.exe` 必须与 GUI 同目录；不要单独移动 GUI |
| 服务安装报找不到 NSSM | `tools\nssm.exe` 缺失；重新安装完整包，或把 NSSM 放入 PATH |
| Linux GUI 无法保存配置 | 确认使用 v1.0+（只读安装目录会回落到 `~/.config/DirectoryCleaner/`） |
| Linux 服务启动失败 | 检查 `directory-cleaner` 用户是否存在、配置路径与目录权限；`journalctl -u directory-cleaner` |
| Linux 服务报 `WorkingDirectory` 不存在或日志写不进去 | 用 `install-systemd.sh` 生成 unit（`WorkingDirectory=/var/lib/directory-cleaner`），并把数据目录加入 `ReadWritePaths` |
| Windows Server 安装后看不到界面 | 预期行为：服务器没有桌面，使用 `dircleaner-cli.exe` 与 `install-nssm.ps1` |
| 24.04 界面空白/崩溃 | 确认安装的是 `+ubuntu24.04` 包（WebKitGTK 4.1），22.04 包在 24.04 上无法启动 |
| Ubuntu 20.04 找不到可用安装包 | 20.04 不提供 GUI 与 `.deb`，使用 `directory-cleaner-headless-<版本>-linux-<架构>.tar.gz` 无界面部署包（见上文） |
| 无界面部署包 `systemctl status` 报 `bad unit file setting` | 确认 `/etc/systemd/system/directory-cleaner.service` 的 `WorkingDirectory=` 没有双引号；用随包 `deploy/install-systemd.sh` 重新生成 unit 后 `sudo systemctl daemon-reload && sudo systemctl restart directory-cleaner` |
