# Directory Cleaner

按容量红线自动清理旧文件的跨平台工具。同一套 Go 代码提供**桌面界面**与**无界面 CLI**，并打包成系统安装包：Windows 一个 `Setup.exe`，Ubuntu 22.04/24.04 一个 `.deb`，另外为无桌面 Linux 主机提供**纯净无界面版** `dircleaner-cli` 部署包（`.tar.gz`，支持 Ubuntu 20.04 / 22.04 / 24.04，附带 systemd 服务配置）。`.deb` 同时包含界面与 CLI，**有没有图形会话都能用**。

## 两种使用形态

| 场景 | 用哪个程序 | 怎么启动 |
| --- | --- | --- |
| 有界面（Windows 10/11 桌面、Ubuntu 桌面） | `dircleaner-gui` | 开始菜单 / 应用列表双击；界面里改配置、预演、装服务 |
| 无界面（Windows Server Core、无桌面的 Ubuntu、容器） | `dircleaner-cli` | 命令行 + `-once`/连续运行；服务用随包脚本注册 |

支持矩阵：

| 平台 | 架构 | 产物 |
| --- | --- | --- |
| Windows 10/11、Server 2019/2022 | x64（ARM64 上走 x64 仿真） | `DirectoryCleaner-<版本>-Setup.exe` |
| Ubuntu 22.04 / 24.04（桌面与 CLI） | amd64、arm64 | `directory-cleaner_<版本>-1+ubuntuXX.04_<架构>.deb` |
| Ubuntu 20.04 / 22.04 / 24.04（无桌面） | amd64、arm64 | `directory-cleaner-headless-<版本>-linux-<架构>.tar.gz`（纯 CLI + systemd 配置） |

Ubuntu 20.04 不提供 GUI 与 `.deb`，请使用无界面部署包；该包同样适用于 22.04 / 24.04 的无桌面服务器。`WorkingDirectory=` 在 systemd 245（20.04）上一律写成不带引号的形式，保证三个版本的 systemd 都能直接加载生成的 unit。

两者共用同一套配置、扫描引擎与审计日志，行为一致；GUI 不是启动 CLI 的外壳。

## 界面

![概览](docs/screenshots/overview.png)

![目录](docs/screenshots/directories.png)

配置写回使用 `yaml.Node` 原地打补丁，**保留注释与未知字段**；保存前用与 CLI 相同的校验逻辑复验，非法值不会落盘。

## 有界面使用

### Windows 10/11 (x64)

从 [Releases](https://github.com/ISkywalkerI/directory-cleaner/releases) 下载 `DirectoryCleaner-<版本>-Setup.exe`，双击安装。

- 每用户安装，装到 `%LocalAppData%\Programs\Directory Cleaner`，安装本身不需要管理员权限；
- 已内置 `tools\nssm.exe` 与 `deploy\install-nssm.ps1`，「服务」页安装后台服务时才弹 UAC；
- 需要 WebView2 运行时（Windows 10/11 通常已内置，缺失时安装器会提示）；
- 安装包未签名，SmartScreen 可能提示"未知发布者"，核对 Release 页的 SHA256 后再运行。

打开后左侧七个页面：概览、目录、常规、运行、审计、服务、关于。在「目录」页添加业务目录，「运行」页先预演，确认审计无误后再切到真实删除。

### Ubuntu 22.04 / 24.04 (amd64 / arm64)

按系统版本与架构下载对应的 `.deb`（`+ubuntu22.04` 使用 WebKitGTK 4.0，`+ubuntu24.04` 使用 4.1，不能混装），双击用软件中心安装，或：

```bash
# 架构用 dpkg --print-architecture 确认：amd64 或 arm64
sudo apt install ./directory-cleaner_<版本>-1+ubuntu24.04_$(dpkg --print-architecture).deb
```

安装后应用列表出现「Directory Cleaner」。界面里的「服务」页会用 `pkexec` 提权，把当前配置复制到 `/etc/directory-cleaner/config.yaml` 并生成 systemd unit。

## 无界面使用

无界面主机不需要、也无法启动 GUI，**只用 `dircleaner-cli`**；配置写好后交给服务托管即可。所有操作都先 `-dry-run`。

### Windows Server（Server Core / 无桌面）

静默安装（不会弹向导，也不会启动界面）：

```powershell
# 管理员 PowerShell
Start-Process .\DirectoryCleaner-<版本>-Setup.exe `
  -ArgumentList '/VERYSILENT','/SUPPRESSMSGBOXES','/NORESTART','/LOG=C:\setup.log' -Wait

$root = "$env:LOCALAPPDATA\Programs\Directory Cleaner"
```

编辑 `$root\directory-cleaner.yaml`，把 `directories` 换成真实路径，然后预演：

```powershell
& "$root\dircleaner-cli.exe" -config "$root\directory-cleaner.yaml" -once -dry-run
```

确认审计输出无误后注册服务（脚本和 NSSM 都在包里）：

```powershell
& "$root\deploy\install-nssm.ps1" -Root $root -ServiceName directory-cleaner
Get-Service directory-cleaner
Get-Content "$root\nssmlogs\service.err.log" -Tail 20   # 排障
```

- 服务默认以 **LocalSystem** 运行，读取安装目录下的配置，日志在 `nssmlogs\`；
- 若希望与用户 profile 解耦，把 `dircleaner-cli.exe`、`directory-cleaner.yaml`、`deploy\install-nssm.ps1`、`tools\nssm.exe` 复制到 `C:\Program Files\Directory Cleaner`，再用 `-Root` 指向该目录；否则用户配置被删除后服务会失效；
- 不想装服务，也可以用计划任务：
  ```powershell
  schtasks /Create /TN DirectoryCleaner /SC MINUTE /MO 30 /RU SYSTEM ^
    /TR "\"C:\Program Files\Directory Cleaner\dircleaner-cli.exe\" -config \"C:\Program Files\Directory Cleaner\directory-cleaner.yaml\" -once -execute"
  ```

### Ubuntu 服务器（无桌面）

#### 方式 A：无界面部署包（Ubuntu 20.04 / 22.04 / 24.04，amd64 / arm64）

只包含纯静态 `dircleaner-cli` 与 systemd 服务配置，不依赖 GTK / WebKitGTK，是 Ubuntu 20.04 的唯一部署方式。从 Releases 下载 `directory-cleaner-headless-<版本>-linux-<架构>.tar.gz`（`<架构>` 为 `amd64` 或 `arm64`，可用 `SHA256SUMS` 校验），然后：

```bash
tar -xzf directory-cleaner-headless-<版本>-linux-<架构>.tar.gz
sudo bash directory-cleaner/install.sh /srv/data      # 换成真正要清理的目录
```

脚本会：安装程序到 `/opt/directory-cleaner`（同时安装 `/opt/directory-cleaner/install.sh`）、创建 `directory-cleaner` 用户与状态/日志目录、生成 `/etc/directory-cleaner/config.yaml`（默认 `dry_run: true` 只预演）、用 `setfacl` 授权数据目录、生成并启动 `/etc/systemd/system/directory-cleaner.service`。**之后修改配置或升级时不需要再传目录**，直接运行 `sudo /opt/directory-cleaner/install.sh` 即可：默认从 YAML 的 `directories[].path` 读取全部目录，完成 ACL 授权、预演校验、更新 unit 的 `ReadWritePaths` 并重启；命令行传入目录时以参数为准（不修改 YAML）。详细说明、常用命令与升级/卸载见包内 `README.md` 与 [`docs/installation.md`](docs/installation.md)。

#### 方式 B：使用 `.deb`（Ubuntu 22.04 / 24.04）

```bash
sudo apt install ./directory-cleaner_<版本>-1+ubuntu24.04_$(dpkg --print-architecture).deb
sudo install -d -m 0755 /etc/directory-cleaner
sudo tee /etc/directory-cleaner/config.yaml >/dev/null <<'EOF'
version: 1
defaults:
  scan_interval: 1h
  stable_for: 10s
  min_age: 24h
  max_workers: 4
  dry_run: true
  audit_log_dir: /var/log/directory-cleaner
directories:
  - name: data
    path: /srv/data
    trigger_bytes: 100GB
    target_bytes: 80GB
EOF

# 以服务账号身份预演，确认它能读配置、能遍历数据目录
sudo -u directory-cleaner /opt/directory-cleaner/dircleaner-cli \
  -config /etc/directory-cleaner/config.yaml -once -dry-run

# 生成 unit、enable 并启动；可追加多个需要可写的数据目录
sudo /opt/directory-cleaner/deploy/install-systemd.sh \
  --config /etc/directory-cleaner/config.yaml /srv/data

systemctl status directory-cleaner
journalctl -u directory-cleaner -f
```

`install-systemd.sh` 会：创建 `/var/lib/directory-cleaner` 与 `/var/log/directory-cleaner`、把配置设为 0644、生成 `/etc/systemd/system/directory-cleaner.service`（`WorkingDirectory=/var/lib/directory-cleaner`，相对路径以它为基准）、`daemon-reload` 后 enable + restart。重复执行即更新 unit。

**权限是最容易翻车的地方**：`directory-cleaner` 用户必须能读、能删目标目录里的文件：

```bash
sudo setfacl -R -m u:directory-cleaner:rwX /srv/data
sudo setfacl -R -d -m u:directory-cleaner:rwX /srv/data   # 新文件继承
```

### 无界面部署的注意事项

- `dry_run` 默认 `true`；确认审计后再改配置为 `false`，或启动时加 `-execute`，然后 `systemctl restart directory-cleaner` / `Restart-Service directory-cleaner`。
- 审计日志是普通文件，默认在配置的 `audit_log_dir`；服务模式下建议写绝对路径。
- 升级：Windows 覆盖安装；Ubuntu `sudo apt install ./新版本.deb`，unit 与配置保持不变。
- 卸载：Windows 卸载器会提示先移除服务；Ubuntu `prerm` 只停止带标记的 unit，`apt purge` 才删除用户与日志。

## 两个程序

| 产物 | 依赖 | 用途 |
| --- | --- | --- |
| `dircleaner-cli` | 纯 Go，无图形库 | 服务器、容器、Windows 服务、systemd、计划任务 |
| `dircleaner-gui` | Windows: WebView2；Linux: GTK3 + WebKitGTK | 桌面界面，同时接受全部命令行参数 |

### 命令行

```bash
dircleaner-cli -config directory-cleaner.yaml -once -dry-run   # 预演
dircleaner-cli -config directory-cleaner.yaml -once -execute   # 真实删除
dircleaner-cli -config directory-cleaner.yaml                  # 连续运行
```

```
-config string   YAML 配置路径（默认 directory-cleaner.yaml）
-once            只扫描一次后退出
-dry-run         强制所有目录预演
-execute         强制所有目录真实删除
-headless        桌面程序不建窗口
-version         打印版本
```

退出码：`0` 成功，`1` 运行失败，`2` 参数或配置错误。

## 配置

字段说明见 [`docs/configuration.md`](docs/configuration.md) 与带注释的 [`directory-cleaner.yaml.example`](directory-cleaner.yaml.example)。容量支持 `KB/MB/GB/TB`（1024 进制，可小数），时长使用 Go duration（`30s`、`5m`、`1h30m`）。界面中容量与时长都通过「数值 + 单位」下拉框编辑，不需要手写单位。

## 从源码运行

```bash
cp directory-cleaner.yaml.example directory-cleaner.yaml
CGO_ENABLED=0 go build -o dist/dircleaner-cli ./cmd/dircleaner
./dist/dircleaner-cli -config directory-cleaner.yaml -once -dry-run
```

## 构建

需要 Go 1.25+。桌面构建：Windows 需 WebView2，Linux 需 `libgtk-3-dev` 与 `libwebkit2gtk-4.x-dev`。

```powershell
./scripts/fetch-nssm.ps1
./scripts/build.ps1 -Version 1.1.0
& "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe" `
    "/DAppVersion=1.1.0" "/DSourceDir=$PWD\dist" packaging\windows\DirectoryCleaner.iss
```

```bash
bash scripts/build.sh
VERSION=1.1.0 DISTRO=ubuntu24.04 bash packaging/linux/build-deb.sh
```

GUI 构建标签必须是 `desktopgui desktop production`；Ubuntu 24.04 额外加 `webkit2_41`（`build.sh` 自动探测）。

## 发布

推送 `v*` tag 触发 [`.github/workflows/release.yml`](.github/workflows/release.yml)，在原生 runner 上分别构建 Windows 安装包、Ubuntu 22.04/24.04 的 deb，以及 amd64/arm64 两个无界面部署包 `directory-cleaner-headless-<版本>-linux-<架构>.tar.gz`；无界面部署包会在 Ubuntu 22.04 / 24.04 原生 runner 上跑安装/服务/删除验收，并在 Ubuntu 20.04（systemd 245）容器中跑同一套验收。全部通过后创建 **draft** release，校验 `SHA256SUMS` 后自动转正。手动发布可在 Actions 里用 `workflow_dispatch` 指定已有 tag。

## 测试

```powershell
pwsh -NoProfile -File scripts/test.ps1            # gofmt + vet + test + 双产物
pwsh -NoProfile -File scripts/test.ps1 -SkipGui   # 无图形环境
```

```bash
bash scripts/test.sh
```

安装包级验收：

```powershell
./packaging/windows/verify-install.ps1 -Setup artifacts/packages/DirectoryCleaner-<版本>-Setup.exe -Version <版本>
```

```bash
VERSION=<版本> bash packaging/linux/verify-deb.sh artifacts/packages/directory-cleaner_<版本>-1+ubuntu24.04_<架构>.deb
```

## 安全模型

- `dry_run` 默认 `true`：只写审计日志，不改动磁盘。
- 不跟随符号链接，只处理普通文件。
- 删除前复核大小与修改时间，被占用或无权限的文件跳过并记录原因。
- 按最后修改时间从旧到新删除，达到目标容量即停止；没有回收站，真实删除无法撤销。
- 审计日志目录位于被清理目录内时，历史日志也会计入清理；该说明固定显示在「常规」页，不再作为启动提醒弹出。

## 目录结构

```
main.go / app*.go       桌面入口与 Wails 绑定（build tag: desktopgui）
frontend/dist/          前端（已构建，随二进制 embed，无 npm 步骤）
cmd/dircleaner/         无界面入口（产物 dircleaner-cli）
internal/cli|engine|cleaner|config|auditlog|service|event
packaging/windows/      Inno Setup 脚本与安装验收
packaging/linux/        deb 打包、维护脚本与验收
deploy/                 NSSM / systemd 安装脚本与模板
scripts/                构建、测试、NSSM 获取、服务验收
```

## 从 v0.1.x 迁移

旧版只有 `dircleaner`（zip/tar.gz 分发）与服务名 `DirectoryCleaner`。升级到 v1.x：

1. 先卸载旧服务（`nssm remove DirectoryCleaner confirm` 或 `sudo systemctl disable --now DirectoryCleaner.service`）；
2. 安装新包；
3. 旧配置文件可直接沿用，旧的 `dir-cleaner-*.jsonl` 审计日志仍可在界面读取。

详见 [`docs/installation.md`](docs/installation.md)。
