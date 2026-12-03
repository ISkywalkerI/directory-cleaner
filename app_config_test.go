//go:build desktopgui

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dircleaner/internal/config"
)

const saveFixture = `version: 1

defaults:
  # 全局扫描周期
  scan_interval: 5m
  stable_for: 2m
  min_age: 10m
  max_workers: 1
  dry_run: true
  audit_log_dir: logs
  audit_log_max_bytes: 10MB

directories:
  - name: data
    path: ./data
    trigger_bytes: 100GB
    target_bytes: 80GB
  - name: cache
    path: ./cache
    trigger_bytes: 10GB
    target_bytes: 5GB
`

func newTestApp(t *testing.T) (*App, string, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"data", "cache"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	configPath := filepath.Join(root, "config.yaml")
	if err := os.WriteFile(configPath, []byte(saveFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	app := NewApp(configPath)
	app.appDir = root
	app.settings = defaultSettings()
	if err := app.reload(); err != nil {
		t.Fatalf("reload: %v", err)
	}
	t.Cleanup(func() {
		app.mu.Lock()
		if app.runner != nil {
			_ = app.runner.Close()
			app.runner = nil
		}
		app.mu.Unlock()
	})
	return app, configPath, root
}

func TestSaveConfigPreservesCommentsAndAppliesEdits(t *testing.T) {
	app, path, _ := newTestApp(t)
	result, err := app.SaveConfig(SaveRequest{
		Edits: []config.Edit{
			{Path: "defaults.min_age", Value: "30m"},
			{Path: "directories[data].trigger_bytes", Value: "150GB"},
			{Path: "directories[data].dry_run", Value: "false"},
		},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if result.Restarted {
		t.Fatal("nothing was running, so no restart expected")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"# 全局扫描周期", "min_age: 30m", "trigger_bytes: 150GB", "dry_run: false"} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected %q in saved config:\n%s", want, text)
		}
	}
	if !strings.Contains(text, "max_workers: 1") {
		t.Fatalf("unrelated keys must stay untouched:\n%s", text)
	}
	dir := result.Resolved[0]
	if dir.TriggerBytes != 150*1024*1024*1024 || dir.DryRun {
		t.Fatalf("unexpected resolved directory: %+v", dir)
	}
}

func TestSaveConfigRejectsInvalidValues(t *testing.T) {
	app, path, _ := newTestApp(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = app.SaveConfig(SaveRequest{
		Edits: []config.Edit{{Path: "directories[data].target_bytes", Value: "200GB"}},
	})
	if err == nil {
		t.Fatal("expected trigger_bytes > target_bytes validation to fail")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("invalid edits must not be written to disk")
	}
}

func TestSaveConfigAddsAndRemovesDirectories(t *testing.T) {
	app, path, root := newTestApp(t)
	if err := os.MkdirAll(filepath.Join(root, "extra"), 0o755); err != nil {
		t.Fatal(err)
	}
	result, err := app.SaveConfig(SaveRequest{
		Add:    []config.Directory{{Name: "extra", Path: "./extra", TriggerBytes: 4 * 1024 * 1024 * 1024, TargetBytes: 1024 * 1024 * 1024}},
		Remove: []string{"cache"},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if len(result.Resolved) != 2 {
		t.Fatalf("expected two directories, got %+v", result.Resolved)
	}
	names := []string{result.Resolved[0].Name, result.Resolved[1].Name}
	if names[0] != "data" || names[1] != "extra" {
		t.Fatalf("unexpected directory order: %v", names)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "name: cache") {
		t.Fatalf("removed directory still present:\n%s", data)
	}
	if !strings.Contains(string(data), "name: extra") {
		t.Fatalf("added directory missing:\n%s", data)
	}
}

func TestSaveConfigClearsOverrideForInheritance(t *testing.T) {
	app, path, _ := newTestApp(t)
	if _, err := app.SaveConfig(SaveRequest{
		Edits: []config.Edit{{Path: "directories[data].scan_interval", Value: "30s"}},
	}); err != nil {
		t.Fatalf("set override: %v", err)
	}
	result, err := app.SaveConfig(SaveRequest{
		Edits: []config.Edit{{Path: "directories[data].scan_interval", Value: ""}},
	})
	if err != nil {
		t.Fatalf("clear override: %v", err)
	}
	if got := result.Config.Directories[0].ScanInterval; got != "" {
		t.Fatalf("expected inherited value, got %q", got)
	}
	if result.Resolved[0].ScanIntervalMS != 300000 {
		t.Fatalf("expected 5m inheritance, got %d ms", result.Resolved[0].ScanIntervalMS)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "scan_interval: 30s") {
		t.Fatalf("override key should be removed:\n%s", data)
	}
}

// The shipped configuration intentionally manages its own audit log directory,
// so that layout must not surface as a startup banner.
func TestConfigWarningsIgnoreAuditLogDirectory(t *testing.T) {
	root := t.TempDir()
	logs := filepath.Join(root, "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		t.Fatal(err)
	}
	warnings := configWarnings(config.ResolvedConfig{
		AuditLogDir: logs,
		Directories: []config.ResolvedDirectory{{Name: "logs", Path: logs, DryRun: true}},
	})
	for _, warning := range warnings {
		if strings.Contains(warning, "审计日志") {
			t.Fatalf("audit log warning should not be emitted, got %q", warning)
		}
	}
}

// The installer template must start clean and carry the intended defaults.
func TestShippedConfigStartsWithoutWarnings(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("packaging", "common", "directory-cleaner.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := config.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Resolve(raw)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	if warnings := configWarnings(cfg); len(warnings) != 0 {
		t.Fatalf("shipped config should not warn on startup, got %v", warnings)
	}
	dir := cfg.Directories[0]
	if dir.Name != "Directory Cleaner logs" {
		t.Fatalf("shipped log monitor should have a readable name, got %q", dir.Name)
	}
	if dir.TriggerBytes != 100*1024*1024 || dir.TargetBytes != 80*1024*1024 {
		t.Fatalf("unexpected shipped capacity: trigger=%d target=%d", dir.TriggerBytes, dir.TargetBytes)
	}
	if dir.ScanInterval != time.Hour || dir.StableFor != 10*time.Second || dir.MinAge != 24*time.Hour || dir.MaxWorkers != 4 {
		t.Fatalf("unexpected shipped defaults: %+v", dir)
	}
}
