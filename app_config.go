//go:build desktopgui

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"dircleaner/internal/config"
	"dircleaner/internal/engine"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// LoadConfig returns the current configuration snapshot.
func (a *App) LoadConfig() (ConfigSnapshot, error) { return a.snapshot(), nil }

// ReloadConfig re-reads the file from disk, discarding pending edits.
func (a *App) ReloadConfig() (ConfigSnapshot, error) {
	if err := a.reload(); err != nil {
		return a.snapshot(), err
	}
	return a.snapshot(), nil
}

// OpenConfig switches to another configuration file.
func (a *App) OpenConfig(path string) (ConfigSnapshot, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return a.snapshot(), fmt.Errorf("请选择一个配置文件")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return a.snapshot(), err
	}
	a.mu.Lock()
	a.closeRunnerLocked()
	a.configPath = absolute
	err = a.reloadLocked()
	snapshot := buildSnapshot(a.configPath, a.doc, a.cfg, a.cfgErr, a.exists)
	a.mu.Unlock()
	if err != nil {
		return snapshot, err
	}
	return snapshot, nil
}

// CreateConfig writes the built-in template and switches to it.
func (a *App) CreateConfig(path string) (ConfigSnapshot, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		path = a.configPath
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return a.snapshot(), err
	}
	if _, err := os.Stat(absolute); err == nil {
		return a.snapshot(), fmt.Errorf("文件已存在：%s", absolute)
	}
	doc, err := config.NewDoc(absolute)
	if err != nil {
		return a.snapshot(), err
	}
	if err := doc.SaveAs(absolute); err != nil {
		return a.snapshot(), err
	}
	return a.OpenConfig(absolute)
}

// SaveConfig applies pending edits, validates them and writes the file.
func (a *App) SaveConfig(request SaveRequest) (SaveResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	target := a.configPath
	if strings.TrimSpace(request.Path) != "" {
		absolute, err := filepath.Abs(strings.TrimSpace(request.Path))
		if err != nil {
			return SaveResult{}, err
		}
		target = absolute
	}

	doc := a.doc
	if doc == nil || target != a.configPath {
		loaded, err := config.LoadDoc(target)
		if err != nil {
			if !os.IsNotExist(err) {
				return SaveResult{}, err
			}
			loaded, err = config.NewDoc(target)
			if err != nil {
				return SaveResult{}, err
			}
		}
		doc = loaded
	}

	for _, entry := range request.Add {
		if _, err := doc.AddDirectory(entry); err != nil {
			return SaveResult{}, err
		}
	}
	for _, name := range request.Remove {
		if err := doc.RemoveDirectory(name); err != nil {
			return SaveResult{}, err
		}
	}
	if err := doc.Apply(request.Edits); err != nil {
		return SaveResult{}, err
	}
	resolved, err := doc.Resolved()
	if err != nil {
		return SaveResult{}, err
	}

	restarted := a.runner != nil && a.runMode == engine.ModeContinuous && a.runner.State().Running
	a.closeRunnerLocked()
	if err := doc.SaveAs(target); err != nil {
		return SaveResult{}, err
	}
	a.doc = doc
	a.configPath = target
	a.exists = true
	a.cfg = resolved
	a.cfgErr = nil
	if err := a.rebuildRunnerLocked(resolved); err != nil {
		return SaveResult{}, err
	}
	if restarted && a.runner != nil {
		if err := a.runner.Start(context.Background(), engine.StartOptions{Mode: engine.ModeContinuous}); err != nil {
			a.cfgErr = err
		}
	}
	snapshot := buildSnapshot(a.configPath, a.doc, a.cfg, a.cfgErr, a.exists)
	return SaveResult{ConfigSnapshot: snapshot, Restarted: restarted}, nil
}

// PickDirectory opens a native folder picker.
func (a *App) PickDirectory(start string) (string, error) {
	if strings.TrimSpace(start) == "" {
		start = a.appDir
	}
	return wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            "选择要清理的目录",
		DefaultDirectory: start,
	})
}

// PickConfigFile opens a native file picker for YAML files.
func (a *App) PickConfigFile() (string, error) {
	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            "选择配置文件",
		DefaultDirectory: a.appDir,
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "YAML 配置", Pattern: "*.yaml;*.yml"},
			{DisplayName: "所有文件", Pattern: "*.*"},
		},
	})
}

// OpenConfigFolder reveals the configuration file in the system file manager.
func (a *App) OpenConfigFolder() error {
	return openPath(filepath.Dir(a.configPath))
}

// OpenAuditFolder reveals the audit log directory.
func (a *App) OpenAuditFolder() error {
	dir := a.cfg.AuditLogDir
	if strings.TrimSpace(dir) == "" {
		dir = "logs"
	}
	if absolute, err := filepath.Abs(dir); err == nil {
		dir = absolute
	}
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("审计日志目录不存在：%s", dir)
	}
	return openPath(dir)
}

// ResolvedPaths exposes the absolute paths the engine will touch.
func (a *App) ResolvedPaths() map[string]string {
	a.mu.Lock()
	defer a.mu.Unlock()
	paths := map[string]string{"config": a.configPath}
	if absolute, err := filepath.Abs(a.cfg.AuditLogDir); err == nil {
		paths["auditLog"] = absolute
	}
	for _, dir := range a.cfg.Directories {
		if absolute, err := filepath.Abs(dir.Path); err == nil {
			paths["dir:"+dir.Name] = absolute
		}
	}
	return paths
}
