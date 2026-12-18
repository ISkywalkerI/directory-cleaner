# 随包分发的部署脚本

这些文件会随安装包一起安装到程序目录（Windows: `%LocalAppData%\Programs\Directory Cleaner\deploy`，Ubuntu: `/opt/directory-cleaner/deploy`）。正常安装不需要手工执行；界面「服务」页会自动调用它们。

## Windows：`install-nssm.ps1`

```powershell
# 以当前目录为安装根目录，安装并使用随包 NSSM
.\deploy\install-nssm.ps1 -Root . -ServiceName directory-cleaner

# 指定配置与 NSSM 路径
.\deploy\install-nssm.ps1 -Root . -Config .\directory-cleaner.yaml -Nssm .\tools\nssm.exe
```

- 要求 `-Root` 下存在 `dircleaner-cli.exe` 与配置文件（默认 `directory-cleaner.yaml`）；
- NSSM 优先使用 `<Root>\tools\nssm.exe`，否则查找 PATH；
- 创建 `<Root>\nssmlogs\`，服务 stdout/stderr 写入其中；
- 服务名默认 `directory-cleaner`，`AppDirectory` 设为安装目录，失败自动重启。

移除：`.\tools\nssm.exe remove directory-cleaner confirm`（先停止服务）。

## Linux：`install-systemd.sh`

无界面主机用它生成并启动服务；桌面界面会自己生成 unit，不需要执行本脚本。无界面部署包（`directory-cleaner-headless-<版本>-linux-<架构>.tar.gz`）里的 `install.sh`（安装后位于 `/opt/directory-cleaner/install.sh`）会在完成程序安装、用户/配置/目录准备后，把配置里的全部 `directories[].path`（或命令行传入的目录）传给本脚本；兼容 Ubuntu 20.04 / 22.04 / 24.04 的 systemd。

```bash
sudo /opt/directory-cleaner/deploy/install-systemd.sh \
  --config /etc/directory-cleaner/config.yaml /srv/data
```

- 会创建 `/var/lib/directory-cleaner` 与 `/var/log/directory-cleaner`，把配置设为 0644；
- 生成 `/etc/systemd/system/directory-cleaner.service`，`WorkingDirectory=/var/lib/directory-cleaner`，`ReadWritePaths` 包含状态目录、日志目录与追加的数据目录；
- 重复执行即更新 unit；遇到非本脚本生成的 unit 会拒绝覆盖，需加 `--force`；
- 可用 `--name`、`--user`、`--group` 覆盖默认值。

`directory-cleaner.service` 是不带现场参数的静态模板，仅供阅读或手工改写，**不要直接复制**：`ReadWritePaths` 必须包含真实数据目录。

## 启动包装

`start.ps1` / `start.sh` 会把工作目录固定为脚本所在目录，再透传全部参数给 CLI。适合计划任务或桌面快捷方式，确保配置中的相对路径以程序目录为基准。

## 相关文档

- 安装、升级、卸载与迁移：[`docs/installation.md`](../docs/installation.md)
- 配置字段：[`docs/configuration.md`](../docs/configuration.md)
