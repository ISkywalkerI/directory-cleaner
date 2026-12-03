# Repository Guidelines

Directory Cleaner 按容量红线清理旧文件，同一套 Go 代码产出桌面界面（Wails v2）与无界面 CLI，并打包为 Windows 安装器与 Ubuntu deb。模块名为 `dircleaner`（不要改成仓库名）。

## 结构

- `main.go`、`app*.go`、`env_*.go`：桌面入口与 Wails 绑定（build tag `desktopgui`）；`main_stub.go` 为无标签兜底。
- `frontend/dist/`：已构建的前端，通过 `//go:embed all:frontend/dist` 打进 GUI 二进制；没有 npm 步骤。
- `cmd/dircleaner/`：CLI 入口，产物名 `dircleaner-cli`。
- `internal/{cli,engine,cleaner,config,auditlog,service,event,buildinfo}`：参数分发、运行编排、扫描/删除、配置保注释编辑、审计读取、NSSM/systemd 管理。
- `packaging/windows/`：Inno Setup 脚本与安装验收；`packaging/linux/`：deb 打包、维护脚本与验收。
- `deploy/`：随包分发的 NSSM/systemd 参考脚本。
- `scripts/`：构建、测试、NSSM 获取、服务验收。

## 构建与测试

```powershell
./scripts/test.ps1                 # gofmt + vet + go test + 双产物
./scripts/test.ps1 -SkipGui        # 无图形环境
./scripts/build.ps1 -Version 1.0.0 # dist\ 含 deploy/tools/licenses/VERSION.json
./scripts/fetch-nssm.ps1           # 下载/校验 NSSM（缓存或 Chocolatey）
./packaging/windows/verify-install.ps1 -Setup <setup.exe> -Version 1.0.0
```

```bash
bash scripts/test.sh
bash scripts/build.sh
VERSION=1.0.0 DISTRO=ubuntu24.04 bash packaging/linux/build-deb.sh
VERSION=1.0.0 bash packaging/linux/verify-deb.sh <deb>
```

GUI 构建必须使用 `-tags "desktopgui desktop production"`，Windows 追加 `-H windowsgui`；Ubuntu 24.04 需 `webkit2_41`（`build.sh` 自动探测）。CLI 始终 `CGO_ENABLED=0`，不得依赖 Wails。

Ubuntu 24.04 的 WebKitGTK 4.1 与 22.04 的 4.0 ABI 不兼容，两个 deb 必须分别在对应 runner 构建，不能交叉复用；amd64 与 arm64 也必须各自在原生 runner 构建（GUI 依赖 CGO）。

## 打包与发布

- Windows：Inno Setup 6，`PrivilegesRequired=lowest`，安装到 `%LocalAppData%\Programs\Directory Cleaner`；必须携带 `tools\nssm.exe` 与 `deploy\install-nssm.ps1`；安装器不自动注册服务。
- Linux：`dpkg-deb` 手写包；`postinst` 创建系统用户与目录；不预置 unit（GUI 动态生成）。
- 发布：推送 `v*` tag → `.github/workflows/release.yml` 在 windows-2022、ubuntu-22.04/24.04（amd64 与 arm64）打包并烟测 → draft release → 校验 `SHA256SUMS` 后转正。`test.yml` 只在分支/PR 上跑。

## 约定

- `gofmt`（tab 缩进）；包名小写，导出标识符 PascalCase，YAML/JSON 键保持 snake_case 或既有 camelCase。
- 平台差异放在既有 build tag 文件中；不要为小工具引入新依赖。
- 配置写回必须保留注释与未知字段（`internal/config/doc.go` 的 `yaml.Node` 补丁）。
- 安装相关路径是硬约束：`cliPath()` 只查 exe 同目录；Windows 安装脚本必须在 `<Root>\deploy\install-nssm.ps1`；NSSM 在 `<Root>\tools\nssm.exe` 或 PATH。
- 服务名统一 `directory-cleaner`；旧名 `DirectoryCleaner` 仅用于迁移提示。

## 安全

- `dry_run` 默认 `true`；真实删除没有回收站。
- 保持符号链接排除、年龄/稳定性检查、`trigger_bytes > target_bytes >= 0` 校验。
- 审计日志是普通文件，会被同一套规则清理；不要把测试指向真实数据目录。
- 安装/卸载脚本不得覆盖或删除用户配置与审计日志（`onlyifdoesntexist` / `uninsneveruninstall`）。

## 验收要求

- 修改删除、稳定性、平台访问、服务或打包逻辑时，必须补对应测试并跑完整门禁。
- Windows 安装器改动需跑 `verify-install.ps1`（静默安装、升级保留配置、卸载残留）。
- Linux 包改动需在 22.04/24.04 runner 上跑 `verify-deb.sh`（含真实 systemd 验收）。
- 跨平台交叉编译只证明可编译，不等于运行验收；未执行的验收要如实说明。
