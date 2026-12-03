# 配置参考

配置文件是 YAML，默认路径 `directory-cleaner.yaml`。GUI 与 CLI 读取同一份文件，校验规则完全一致。

```yaml
version: 1

defaults:
  scan_interval: 1h
  stable_for: 10s
  min_age: 24h
  max_workers: 4
  dry_run: true
  audit_log_dir: logs
  audit_log_max_bytes: 10MB

directories:
  - name: rundata
    path: C:/3Dshape/app/rundata
    trigger_bytes: 100GB
    target_bytes: 80GB
```

## 顶层字段

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `version` | 整数 | 是 | 必须为 `1` |
| `defaults` | 映射 | 否 | 所有目录的公共默认值 |
| `directories` | 列表 | 是 | 至少一个目录 |

## defaults

| 字段 | 默认值 | 校验 | 说明 |
| --- | --- | --- | --- |
| `scan_interval` | `1h` | 可解析且 `> 0` | 连续运行时的扫描周期；程序启动后会立即扫描一次 |
| `stable_for` | `10s` | 可解析且 `>= 0` | 删除前的统一观察时间，`0s` 表示不等待（仍会复核） |
| `min_age` | `24h` | 可解析且 `>= 0` | 文件最后修改时间至少早于该值才会进入清理检查 |
| `max_workers` | `4` | `>= 1` | 稳定性检查的并发数，不控制删除并发；机械硬盘或网络盘可降到 `2` |
| `dry_run` | `true` | 布尔 | 预演：只记录计划，不真正删除 |
| `audit_log_dir` | `logs` | 非空 | 审计日志目录，相对路径以程序工作目录为基准 |
| `audit_log_max_bytes` | `10MB` | `>= 0` | 单个日志文件上限，`0` 表示不轮转 |

## directories[]

| 字段 | 必填 | 校验 | 说明 |
| --- | --- | --- | --- |
| `name` | 否 | 全局唯一，缺省为 `directory-N` | 审计日志中的目录标识 |
| `path` | 是 | 非空 | 递归扫描的根目录，不跟随符号链接 |
| `trigger_bytes` | 是 | `> 0` 且 `> target_bytes` | 目录普通文件总量严格超过该值才触发清理 |
| `target_bytes` | 是 | `>= 0` 且 `< trigger_bytes` | 清理到该值以下即停止 |
| `scan_interval` | 否 | 留空继承；非空时 `> 0` | 覆盖 defaults |
| `stable_for` | 否 | 留空继承；非空时 `>= 0` | 覆盖 defaults |
| `min_age` | 否 | 留空继承；非空时 `>= 0` | 覆盖 defaults |
| `max_workers` | 否 | 留空或 `0` 继承；非空时 `>= 1` | 覆盖 defaults |
| `dry_run` | 否 | 布尔 | 覆盖 defaults；GUI 中显示为「继承 / 预演 / 真实删除」三态 |

## 值格式

- **容量**：字节数或 `KB` `MB` `GB` `TB` 后缀（大小写不敏感，允许小数），例如 `512MB`、`1.5TB`。1024 进制。
- **时长**：Go duration，例如 `30s`、`5m`、`1h30m`、`500ms`。界面中以「数值 + 秒/分钟/小时」下拉框编辑，保存时写回同样格式。
- 保存时容量统一写回人类可读形式（`100GB` 不会变成 `107374182400`）。

## 继承规则

目录字段为空（字符串 `""`、整数 `0`、`dry_run` 缺省）时使用 `defaults` 的值。注意 `max_workers: 0` 表示继承，而 `stable_for: 0s` 是有效的显式值。

## 运行模式优先级

`-dry-run` / `-execute` 高于 YAML，并作用于所有目录；GUI 的「强制预演 / 真实删除」等价于这两个参数，二者不能同时生效。

## 路径解析

相对路径以**程序启动时的工作目录**为基准。桌面模式启动时会切换到程序所在目录，因此 `logs` 与 `.` 都相对于安装目录；界面会显示解析后的绝对路径。服务运行时建议在配置中使用绝对路径。

## 审计日志

`audit_log_dir` 下的 `dir-cleaner-YYYYMMDD-HHMMSS.jsonl`，每行一个事件：

| action | 含义 |
| --- | --- |
| `scan` | 一次扫描的起点（目录低于触发线时只有这一条） |
| `delete` | 单个文件的计划或删除记录（`reason: dry_run` 表示预演） |
| `summary` | 本轮汇总：`current_bytes`、`planned_*`、`deleted_*`、`skipped_files` |

日志文件本身也会被计入所在目录的容量；如果 `audit_log_dir` 位于某个被清理目录内，界面「常规」页会固定说明，不再于启动时弹出提醒。
