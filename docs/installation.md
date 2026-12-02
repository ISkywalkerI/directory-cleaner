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

## Ubuntu 22.04 / 24.04

### 安装

按系统版本选择包（ABI 不兼容，不能混用）：

```bash
sudo apt install ./directory-cleaner_1.0.0-1+ubuntu22.04_amd64.deb   # 22.04（WebKitGTK 4.0）
sudo apt install ./directory-cleaner_1.0.0-1+ubuntu24.04_amd64.deb   # 24.04（WebKitGTK 4.1）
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
| `/usr/share/applications/directory-cleaner.desktop` | 应用入口 |

`postinst` 会创建系统用户/组 `directory-cleaner`（home 为 `/var/lib/directory-cleaner`，无登录 shell），并准备上述目录。

**配置位置**：GUI 在安装目录不可写时会使用 `~/.config/DirectoryCleaner/directory-cleaner.yaml`；首次启动可在界面「常规」页创建并保存。

### 升级

```bash
sudo apt install ./directory-cleaner_<新版本>-1+ubuntuXX.04_amd64.deb
```

### 卸载

```bash
sudo apt remove directory-cleaner     # 保留 /var/log、/var/lib 与 /etc 下的数据
sudo apt purge directory-cleaner      # 同时删除服务用户、日志与状态目录
```

`prerm` 只会停止并删除带 `# Managed by Directory Cleaner GUI` 标记的 unit，不会碰用户自建的服务。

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
| 24.04 界面空白/崩溃 | 确认安装的是 `+ubuntu24.04` 包（WebKitGTK 4.1），22.04 包在 24.04 上无法启动 |
