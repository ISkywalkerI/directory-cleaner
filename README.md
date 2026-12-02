# Directory Cleaner

按容量红线自动清理旧文件的跨平台工具。同一套 Go 代码提供**桌面界面**与**无界面 CLI**，并打包成系统安装包：Windows 一个 `Setup.exe`，Ubuntu 一个 `.deb`，安装后即可使用，不需要手工摆放文件或自备 NSSM。

## 安装

### Windows 10/11 (x64)

从 [Releases](https://github.com/ISkywalkerI/directory-cleaner/releases) 下载 `DirectoryCleaner-<版本>-Setup.exe`，双击安装。

- 每用户安装，装到 `%LocalAppData%\Programs\Directory Cleaner`，**安装本身不需要管理员权限**；
- 安装器已内置 `tools\nssm.exe` 与 `deploy\install-nssm.ps1`，需要后台服务时在界面「服务」页一键安装（此时才弹 UAC）；
- 需要 WebView2 运行时（Windows 10/11 通常已内置；缺失时安装器会提示）；
- 安装包未做代码签名，SmartScreen 可能提示"未知发布者"，核对 Release 页的 SHA256 后再运行。

### Ubuntu 22.04 / 24.04 (amd64)

按系统版本下载对应的 `.deb`（`~ubuntu22.04` 使用 WebKitGTK 4.0，`~ubuntu24.04` 使用 4.1），双击用软件中心安装，或：

```bash
sudo apt install ./directory-cleaner_1.0.0-1~ubuntu24.04_amd64.deb
```

安装后会创建系统用户/组 `directory-cleaner`、`/var/lib/directory-cleaner` 与 `/var/log/directory-cleaner`，并在应用列表中出现「Directory Cleaner」。桌面界面需要 GTK3 + WebKitGTK（由包依赖自动安装）。

### 从源码运行

```bash
cp directory-cleaner.yaml.example directory-cleaner.yaml
CGO_ENABLED=0 go build -o dist/dircleaner-cli ./cmd/dircleaner
./dist/dircleaner-cli -config directory-cleaner.yaml -once -dry-run
```

## 两个程序

| 产物 | 依赖 | 用途 |
| --- | --- | --- |
| `dircleaner-cli` | 纯 Go，无图形库 | 服务器、容器、Windows 服务、systemd、计划任务 |
| `dircleaner-gui` | Windows: WebView2；Linux: GTK3 + WebKitGTK | 桌面界面，同时接受全部命令行参数 |

两者共用配置解析、扫描引擎与审计日志实现，行为一致；GUI 不是启动 CLI 的外壳。

### 同一个程序，带参数就不开窗

| 启动方式 | 行为 |
| --- | --- |
| `dircleaner-cli` 无参数 | 按配置连续运行（服务使用该形态） |
| `dircleaner-cli -once` / `-dry-run` / `-execute` | 无界面运行，输出到控制台 |
| `dircleaner-gui` 无参数 / 仅 `-config` | 打开窗口 |
| `dircleaner-gui -once` / `-headless` 等 | 不建窗口（GUI 为窗口子系统，不输出控制台文本） |

退出码：`0` 成功，`1` 运行失败，`2` 参数或配置错误。

## 界面

![概览](docs/screenshots/overview.png)

![目录](docs/screenshots/directories.png)

七个页面：概览、目录、常规、运行、审计、服务、关于。配置写回使用 `yaml.Node` 原地打补丁，**保留注释与未知字段**；保存前用与 CLI 相同的校验逻辑复验，非法值不落盘。

## 命令与配置

```bash
dircleaner-cli -config directory-cleaner.yaml -once -dry-run   # 预演
dircleaner-cli -config directory-cleaner.yaml -once -execute   # 真实删除
dircleaner-cli -config directory-cleaner.yaml                  # 连续运行
```

参数说明：

```
-config string   YAML 配置路径（默认 directory-cleaner.yaml）
-once            只扫描一次后退出
-dry-run         强制所有目录预演
-execute         强制所有目录真实删除
-headless        桌面程序不建窗口
-version         打印版本
```

字段说明见 [`docs/configuration.md`](docs/configuration.md) 与带注释的 [`directory-cleaner.yaml.example`](directory-cleaner.yaml.example)。容量支持 `KB/MB/GB/TB`（1024 进制，可小数），时长使用 Go duration（`30s`、`5m`、`1h30m`）。

## 后台服务

- **Windows**：界面「服务」页安装，使用随包的 NSSM 2.24，服务名 `directory-cleaner`，日志在安装目录 `nssmlogs\`。
- **Ubuntu**：界面「服务」页安装，生成 `/etc/systemd/system/directory-cleaner.service`；配置会复制到 `/etc/directory-cleaner/config.yaml`，相对路径以 `/var/lib/directory-cleaner` 为基准（建议审计目录写绝对路径）。

服务名与文件名在 v1.0 统一为小写；从 v0.1.x 升级见 [`docs/installation.md`](docs/installation.md)。

## 构建

需要 Go 1.25+。桌面构建：Windows 需 WebView2，Linux 需 `libgtk-3-dev` 与 `libwebkit2gtk-4.x-dev`。

```powershell
# Windows：产出 dist\，并生成安装包
./scripts/fetch-nssm.ps1
./scripts/build.ps1 -Version 1.0.0
& "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe" `
    "/DAppVersion=1.0.0" "/DSourceDir=$PWD\dist" packaging\windows\DirectoryCleaner.iss
```

```bash
# Ubuntu：产出 dist/ 与 deb
bash scripts/build.sh
VERSION=1.0.0 DISTRO=ubuntu24.04 bash packaging/linux/build-deb.sh
```

GUI 构建标签必须是 `desktopgui desktop production`；Ubuntu 24.04 额外加 `webkit2_41`（`build.sh` 自动探测）。

## 发布

推送 `v*` tag 触发 [`.github/workflows/release.yml`](.github/workflows/release.yml)，在原生 runner 上分别构建 Windows 安装包与两个 deb，跑安装/卸载烟测后创建 **draft** release，校验 `SHA256SUMS` 后自动转正。手动发布可在 Actions 里用 `workflow_dispatch` 指定已有 tag。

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
./packaging/windows/verify-install.ps1 -Setup artifacts/packages/DirectoryCleaner-1.0.0-Setup.exe -Version 1.0.0
```

```bash
VERSION=1.0.0 bash packaging/linux/verify-deb.sh artifacts/packages/directory-cleaner_1.0.0-1~ubuntu24.04_amd64.deb
```

## 安全模型

- `dry_run` 默认 `true`：只写审计日志，不改动磁盘。
- 不跟随符号链接，只处理普通文件。
- 删除前复核大小与修改时间，被占用或无权限的文件跳过并记录原因。
- 按最后修改时间从旧到新删除，达到目标容量即停止；没有回收站，真实删除无法撤销。
- 审计日志目录位于被清理目录内时，界面会提示。

## 目录结构

```
main.go / app*.go       桌面入口与 Wails 绑定（build tag: desktopgui）
frontend/dist/          前端（已构建，随二进制 embed，无 npm 步骤）
cmd/dircleaner/         无界面入口（产物 dircleaner-cli）
internal/cli|engine|cleaner|config|auditlog|service|event
packaging/windows/      Inno Setup 脚本与安装验收
packaging/linux/        deb 打包、维护脚本与验收
deploy/                 NSSM / systemd 参考脚本（随安装包分发）
scripts/                构建、测试、NSSM 获取、服务验收
```

## 从 v0.1.x 迁移

旧版只有 `dircleaner`（zip/tar.gz 分发）与服务名 `DirectoryCleaner`。升级到 v1.0：

1. 先卸载旧服务（`nssm remove DirectoryCleaner confirm` 或 `sudo systemctl disable --now DirectoryCleaner.service`）；
2. 安装新包；
3. 旧配置文件可直接沿用，旧的 `dir-cleaner-*.jsonl` 审计日志仍可在界面读取。

详见 [`docs/installation.md`](docs/installation.md)。
