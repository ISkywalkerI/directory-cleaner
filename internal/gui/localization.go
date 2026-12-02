//go:build desktopgui

package gui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/lang"
)

type language string

func init() {
	_ = lang.AddTranslationsForLocale([]byte(`{"(Select one)":"（请选择）"}`), fyne.Locale("zh-Hans"))
}

const (
	languageEnglish language = "en-US"
	languageChinese language = "zh-CN"
)

var chineseText = map[string]string{
	"Configuration": "配置", "Run": "运行", "Audit": "审计", "Service": "服务",
	"Directory Cleaner": "目录清理器", "Language": "语言", "English": "English", "简体中文": "简体中文",
	"Directories & capacity": "目录与容量", "Cleanup rules": "清理规则", "Audit logs": "审计日志",
	"Search settings": "搜索配置项", "Select a directory": "选择目录", "Add directory": "添加目录", "Remove directory": "移除目录",
	"Name": "名称", "Directory path": "目录路径", "Choose path": "选择路径", "Trigger when usage exceeds": "触发清理的容量", "Keep usage at or below": "清理后保留容量",
	"Scan interval": "扫描间隔", "Stability observation": "稳定性观察时间", "Minimum file age": "文件最小年龄", "Parallel checks": "并行检查数", "Preview mode": "预演模式",
	"Audit log folder": "审计日志目录", "Maximum log file size": "单个日志文件上限", "Save changes": "保存更改", "Apply": "应用", "Cancel changes": "取消更改", "Restore defaults": "恢复默认值",
	"Unsaved changes": "有未保存的更改", "All changes saved": "所有更改已保存", "Restart required": "更改已保存，重启后生效。",
	"Configuration file": "配置文件", "Browse": "浏览", "Ready": "就绪", "Use configuration": "使用配置文件", "Force preview": "强制预演", "Delete files": "删除文件",
	"Scan once": "扫描一次", "Start continuous": "开始持续运行", "Stop": "停止", "Mode": "运行模式", "Configuration saved": "配置已保存", "Configuration is valid.": "配置有效。",
	"Open": "打开", "New": "新建", "Validate": "验证", "Choose directory path": "选择目录路径", "Invalid configuration": "配置无效", "Open configuration": "打开配置",
	"From (RFC3339, optional)": "起始时间（RFC3339，可选）", "To (RFC3339, optional)": "结束时间（RFC3339，可选）", "Directory or action": "目录或操作",
	"Refresh": "刷新", "Choose log folder": "选择日志目录", "Filter": "筛选", "Audit folder": "审计日志目录", "Raw event": "原始事件",
	"Refresh status": "刷新状态", "Install": "安装", "Start": "启动", "Restart": "重启", "Uninstall": "卸载", "Service name": "服务名称", "Linux user": "Linux 用户", "Linux group": "Linux 用户组",
	"Windows uses NSSM. Linux uses systemd.": "Windows 使用 NSSM，Linux 使用 systemd。", "Working...": "正在处理…", "Service action completed": "服务操作已完成",
	"This will permanently delete eligible files in these directories:\n\n": "这将永久删除以下目录中符合条件的文件：\n\n", "Confirm file deletion": "确认删除文件",
	"Install and start the Directory Cleaner service?": "安装并启动目录清理服务？", "Stop and remove the service registration? Configuration and data will remain.": "停止并移除服务注册？配置和数据会保留。",
	"Confirm service change": "确认服务更改", "Time · Directory · Action": "时间 · 目录 · 操作", "Unknown": "未知",
	"scan_interval": "扫描间隔", "stable_for": "稳定性观察", "min_age": "最小文件年龄", "max_workers": "并行检查数", "dry_run": "预演模式", "audit_log_dir": "审计日志目录", "audit_log_max_bytes": "审计日志上限", "trigger_bytes": "触发容量", "target_bytes": "目标容量", "path": "目录路径", "name": "名称",
	"Duration such as 5m or 1h. Scan interval must be greater than zero.": "时长格式，例如 5m 或 1h。扫描间隔必须大于零。", "Duration such as 10m. Zero is allowed.": "时长格式，例如 10m。允许为零。", "Bytes or KB, MB, GB, TB. Trigger must exceed target.": "填写字节数或 KB、MB、GB、TB。触发容量必须大于目标容量。", "A relative path uses the program working directory.": "相对路径以程序工作目录为基准。", "Changes apply after saving. Active scans restart with the saved configuration.": "保存后生效。正在运行的扫描会使用新配置重新启动。",
	"Search matched settings": "找到匹配的配置项", "No settings match this search.": "没有匹配的配置项。",
	"Scanning once...": "正在扫描…", "Continuous scanning...": "持续扫描中…", "Stopped and audit log flushed": "已停止，审计日志已写入",
	"Stopped with error: ": "停止时发生错误：", "Scan complete. Audit log flushed.": "扫描完成，审计日志已写入", "Stopped. Audit log flushed.": "已停止，审计日志已写入",
	"Choose audit folder": "选择审计日志目录", "Audit log read errors": "审计日志读取错误", "Audit filter": "审计筛选条件",
	"Choose directory": "选择目录", "Update configuration": "更新配置", "Save configuration": "保存配置", "Stop current run": "停止当前任务",
	"Stop previous run": "停止先前任务",
	"强制预演":              "强制预演", "删除文件": "删除文件", "使用配置文件": "使用配置文件",
	"Config file": "配置文件", "Save": "保存",
	"Changes apply after saving. Active scans restart with the saved configuration. Installed services require a restart.": "保存后生效。桌面端扫描会使用新配置重新启动，已安装的系统服务需要手动重启。",
}

func translate(lang language, text string) string {
	if lang == languageChinese {
		if translated, ok := chineseText[text]; ok {
			return translated
		}
	}
	return text
}

func languagePreference(app fyne.App) language {
	stored := language(app.Preferences().StringWithFallback("language", string(languageEnglish)))
	if stored != languageChinese {
		return languageEnglish
	}
	return stored
}
