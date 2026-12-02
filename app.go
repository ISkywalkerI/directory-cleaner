//go:build desktopgui

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"dircleaner/internal/buildinfo"
	"dircleaner/internal/config"
	"dircleaner/internal/engine"
	"dircleaner/internal/event"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const eventBufferSize = 2000

// App is the Wails backend object. Every exported method is available to the
// frontend as window.go.main.App.<Method>.
type App struct {
	ctx        context.Context
	configPath string
	appDir     string
	theme      string
	uiState    UIState

	mu       sync.Mutex
	doc      *config.Doc
	cfg      config.ResolvedConfig
	cfgErr   error
	exists   bool
	runner   *engine.Runner
	runMode  engine.Mode
	loadErr  error
	settings settings

	eventMu sync.Mutex
	buffer  []event.Event
	events  chan event.Event
}

// NewApp creates the backend for a configuration path.
func NewApp(configPath string) *App {
	return &App{
		configPath: configPath,
		theme:      "system",
		settings:   defaultSettings(),
		events:     make(chan event.Event, 1024),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if executable, err := os.Executable(); err == nil {
		a.appDir = filepath.Dir(executable)
		_ = os.Chdir(a.appDir)
	}
	if strings.TrimSpace(a.configPath) == "" {
		a.configPath = defaultConfigPath(a.appDir)
	}
	if absolute, err := filepath.Abs(a.configPath); err == nil {
		a.configPath = absolute
	}
	a.settings = loadSettings()
	if a.settings.Theme != "" {
		a.theme = a.settings.Theme
	}
	a.uiState = a.settings.UI
	go a.pump()
	if err := a.reload(); err != nil {
		a.loadErr = err
	}
}

func (a *App) domReady(ctx context.Context) {
	a.applyTheme(a.theme)
}

func (a *App) shutdown(ctx context.Context) {
	a.mu.Lock()
	a.closeRunnerLocked()
	a.mu.Unlock()
	a.settings.Theme = a.theme
	a.settings.UI = a.uiState
	saveSettings(a.settings)
}

func (a *App) pump() {
	for e := range a.events {
		wailsruntime.EventsEmit(a.ctx, "engine:event", e)
	}
}

// emit receives engine events from background goroutines.
func (a *App) emit(e event.Event) {
	a.eventMu.Lock()
	a.buffer = append(a.buffer, e)
	if len(a.buffer) > eventBufferSize {
		a.buffer = append([]event.Event(nil), a.buffer[len(a.buffer)-eventBufferSize:]...)
	}
	a.eventMu.Unlock()
	select {
	case a.events <- e:
	default:
	}
}

// RecentEvents replays events the interface may have missed.
func (a *App) RecentEvents(afterSeq uint64, limit int) ([]event.Event, error) {
	a.eventMu.Lock()
	defer a.eventMu.Unlock()
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	result := make([]event.Event, 0, limit)
	for _, e := range a.buffer {
		if e.Seq <= afterSeq {
			continue
		}
		result = append(result, e)
		if len(result) >= limit {
			break
		}
	}
	return result, nil
}

// Bootstrap returns the one-time application metadata.
func (a *App) Bootstrap() (Bootstrap, error) {
	a.mu.Lock()
	exists := a.exists
	a.mu.Unlock()
	return Bootstrap{
		ConfigPath:       a.configPath,
		ConfigExists:     exists,
		Version:          buildinfo.Version,
		Commit:           buildinfo.Commit,
		Built:            buildinfo.BuildTime,
		Platform:         runtime.GOOS + "/" + runtime.GOARCH,
		OS:               runtime.GOOS,
		AppDir:           a.appDir,
		CLIPath:          a.cliPath(),
		Elevated:         isElevated(),
		ServiceSupported: runtime.GOOS == "windows" || runtime.GOOS == "linux",
		ServiceName:      a.settings.ServiceName,
		Theme:            a.theme,
	}, nil
}

// SetTheme switches between system, light and dark.
func (a *App) SetTheme(mode string) {
	if mode != "light" && mode != "dark" {
		mode = "system"
	}
	a.theme = mode
	a.applyTheme(mode)
}

func (a *App) applyTheme(mode string) {
	switch mode {
	case "light":
		wailsruntime.WindowSetLightTheme(a.ctx)
	case "dark":
		wailsruntime.WindowSetDarkTheme(a.ctx)
	default:
		wailsruntime.WindowSetSystemDefaultTheme(a.ctx)
	}
}

// CompleteWindowSetup restores geometry persisted from the previous session.
func (a *App) CompleteWindowSetup(state UIState) {
	if state.Width > 640 && state.Height > 480 {
		wailsruntime.WindowSetSize(a.ctx, state.Width, state.Height)
	}
	if state.Maximised {
		wailsruntime.WindowMaximise(a.ctx)
	}
	a.uiState = state
}

// SaveUIState stores interface preferences for the next launch.
func (a *App) SaveUIState(state UIState) {
	a.uiState = state
	if state.Theme != "" {
		a.theme = state.Theme
	}
	a.settings.UI = state
	a.settings.Theme = a.theme
	saveSettings(a.settings)
}

// Minimise, ToggleMaximise and Close drive the custom title bar.
func (a *App) Minimise() { wailsruntime.WindowMinimise(a.ctx) }

func (a *App) ToggleMaximise() { wailsruntime.WindowToggleMaximise(a.ctx) }

func (a *App) Close() { wailsruntime.Quit(a.ctx) }

func (a *App) IsMaximised() bool { return wailsruntime.WindowIsMaximised(a.ctx) }

// IsElevated reports whether the process already runs with admin rights.
func (a *App) IsElevated() bool { return isElevated() }

func (a *App) cliPath() string {
	name := "dircleaner-cli"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(a.appDir, name)
}

func (a *App) reload() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.reloadLocked()
}

func (a *App) reloadLocked() error {
	doc, err := config.LoadDoc(a.configPath)
	exists := true
	if err != nil {
		if !os.IsNotExist(err) {
			a.doc = nil
			a.cfgErr = err
			a.exists = false
			a.closeRunnerLocked()
			return err
		}
		exists = false
		doc, err = config.NewDoc(a.configPath)
		if err != nil {
			return err
		}
	}
	a.doc = doc
	a.exists = exists
	resolved, err := doc.Resolved()
	if err != nil {
		a.cfgErr = err
		a.closeRunnerLocked()
		return nil
	}
	a.cfgErr = nil
	a.cfg = resolved
	return a.rebuildRunnerLocked(resolved)
}

func (a *App) closeRunnerLocked() {
	if a.runner != nil {
		_ = a.runner.Close()
		a.runner = nil
	}
}

func (a *App) rebuildRunnerLocked(cfg config.ResolvedConfig) error {
	a.closeRunnerLocked()
	runner, err := engine.New(cfg, event.SinkFunc(a.emit))
	if err != nil {
		a.cfgErr = err
		return err
	}
	a.runner = runner
	return nil
}

func (a *App) snapshot() ConfigSnapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	return buildSnapshot(a.configPath, a.doc, a.cfg, a.cfgErr, a.exists)
}

func buildSnapshot(path string, doc *config.Doc, cfg config.ResolvedConfig, cfgErr error, exists bool) ConfigSnapshot {
	snapshot := ConfigSnapshot{Path: path, Exists: exists}
	if doc != nil {
		if data, err := doc.Bytes(); err == nil {
			snapshot.Raw = string(data)
		}
		if raw, err := doc.Config(); err == nil {
			snapshot.Config = raw
		}
	}
	if cfgErr != nil {
		snapshot.ParseError = cfgErr.Error()
		snapshot.Warnings = []string{cfgErr.Error()}
		return snapshot
	}
	snapshot.Defaults = defaultsView(cfg)
	snapshot.Resolved = dirViews(cfg)
	snapshot.Warnings = configWarnings(cfg)
	return snapshot
}

func configWarnings(cfg config.ResolvedConfig) []string {
	var warnings []string
	seen := make(map[string]bool)
	appendUnique := func(text string) {
		if seen[text] {
			return
		}
		seen[text] = true
		warnings = append(warnings, text)
	}
	auditDir, _ := filepath.Abs(cfg.AuditLogDir)
	for _, dir := range cfg.Directories {
		if !dir.DryRun {
			appendUnique(fmt.Sprintf("「%s」已启用真实删除", dir.Name))
		}
		if info, err := os.Stat(dir.Path); err != nil {
			appendUnique(fmt.Sprintf("「%s」路径不存在：%s", dir.Name, dir.Path))
		} else if !info.IsDir() {
			appendUnique(fmt.Sprintf("「%s」不是目录：%s", dir.Name, dir.Path))
		}
		absolute, err := filepath.Abs(dir.Path)
		if err != nil {
			continue
		}
		if absolute == auditDir || strings.HasPrefix(auditDir+string(os.PathSeparator), absolute+string(os.PathSeparator)) {
			appendUnique(fmt.Sprintf("审计日志目录位于「%s」内，日志文件也会被计入清理", dir.Name))
		}
	}
	return warnings
}
