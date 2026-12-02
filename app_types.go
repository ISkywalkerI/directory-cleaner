package main

import (
	"os"
	"time"

	"dircleaner/internal/cleaner"
	"dircleaner/internal/config"
	"dircleaner/internal/engine"
)

// Bootstrap is returned once when the interface starts.
type Bootstrap struct {
	ConfigPath       string `json:"configPath"`
	ConfigExists     bool   `json:"configExists"`
	Version          string `json:"version"`
	Commit           string `json:"commit"`
	Built            string `json:"built"`
	Platform         string `json:"platform"`
	OS               string `json:"os"`
	AppDir           string `json:"appDir"`
	CLIPath          string `json:"cliPath"`
	Elevated         bool   `json:"elevated"`
	ServiceSupported bool   `json:"serviceSupported"`
	ServiceName      string `json:"serviceName"`
	Theme            string `json:"theme"`
}

// DefaultsView is the resolved defaults block for display.
type DefaultsView struct {
	ScanIntervalMS   int64  `json:"scanIntervalMs"`
	StableForMS      int64  `json:"stableForMs"`
	MinAgeMS         int64  `json:"minAgeMs"`
	MaxWorkers       int    `json:"maxWorkers"`
	DryRun           bool   `json:"dryRun"`
	AuditLogDir      string `json:"auditLogDir"`
	AuditLogMaxBytes int64  `json:"auditLogMaxBytes"`
}

// DirView is a resolved directory entry for display.
type DirView struct {
	Name           string `json:"name"`
	Path           string `json:"path"`
	TriggerBytes   int64  `json:"triggerBytes"`
	TargetBytes    int64  `json:"targetBytes"`
	ScanIntervalMS int64  `json:"scanIntervalMs"`
	StableForMS    int64  `json:"stableForMs"`
	MinAgeMS       int64  `json:"minAgeMs"`
	MaxWorkers     int    `json:"maxWorkers"`
	DryRun         bool   `json:"dryRun"`
	Exists         bool   `json:"exists"`
}

// ConfigSnapshot is the full configuration state sent to the interface.
type ConfigSnapshot struct {
	Path       string        `json:"path"`
	Raw        string        `json:"raw"`
	Exists     bool          `json:"exists"`
	ParseError string        `json:"parseError,omitempty"`
	Config     config.Config `json:"config"`
	Defaults   DefaultsView  `json:"defaults"`
	Resolved   []DirView     `json:"resolved"`
	Warnings   []string      `json:"warnings"`
}

// SaveRequest carries every pending edit from the interface.
type SaveRequest struct {
	Path   string             `json:"path"`
	Edits  []config.Edit      `json:"edits"`
	Add    []config.Directory `json:"add"`
	Remove []string           `json:"remove"`
}

// SaveResult is returned after a successful write.
type SaveResult struct {
	ConfigSnapshot
	Restarted bool `json:"restarted"`
}

// RunRequest describes a start or scan action.
type RunRequest struct {
	Mode        string   `json:"mode"`
	UseOverride bool     `json:"useOverride"`
	DryRun      bool     `json:"dryRun"`
	Directories []string `json:"directories"`
}

// AuditQuery mirrors auditlog.Query with JSON tags.
type AuditQuery struct {
	Needle    string    `json:"needle"`
	Directory string    `json:"directory"`
	Action    string    `json:"action"`
	From      time.Time `json:"from"`
	To        time.Time `json:"to"`
	Limit     int       `json:"limit"`
	Offset    int       `json:"offset"`
}

// ServiceInfo describes the installed background service.
type ServiceInfo struct {
	Supported       bool     `json:"supported"`
	Installed       bool     `json:"installed"`
	Status          string   `json:"status"`
	Name            string   `json:"name"`
	Executable      string   `json:"executable"`
	Config          string   `json:"config"`
	Root            string   `json:"root"`
	User            string   `json:"user"`
	Group           string   `json:"group"`
	WritePaths      []string `json:"writePaths"`
	Elevated        bool     `json:"elevated"`
	Helper          string   `json:"helper"`
	LegacyName      string   `json:"legacyName,omitempty"`
	LegacyInstalled bool     `json:"legacyInstalled"`
}

// UIState persists window geometry and the last page.
type UIState struct {
	Theme     string `json:"theme"`
	Page      string `json:"page"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	Maximised bool   `json:"maximised"`
	LastDir   string `json:"lastDir"`
}

// Helpers converting resolved values into display shapes.

func defaultsView(cfg config.ResolvedConfig) DefaultsView {
	view := DefaultsView{AuditLogDir: cfg.AuditLogDir, AuditLogMaxBytes: cfg.AuditLogMaxBytes}
	if len(cfg.Directories) > 0 {
		view.ScanIntervalMS = cfg.Directories[0].ScanInterval.Milliseconds()
		view.StableForMS = cfg.Directories[0].StableFor.Milliseconds()
		view.MinAgeMS = cfg.Directories[0].MinAge.Milliseconds()
		view.MaxWorkers = cfg.Directories[0].MaxWorkers
		view.DryRun = cfg.Directories[0].DryRun
	}
	return view
}

func dirViews(cfg config.ResolvedConfig) []DirView {
	views := make([]DirView, 0, len(cfg.Directories))
	for _, dir := range cfg.Directories {
		info, err := statPath(dir.Path)
		views = append(views, DirView{
			Name: dir.Name, Path: dir.Path,
			TriggerBytes: dir.TriggerBytes, TargetBytes: dir.TargetBytes,
			ScanIntervalMS: dir.ScanInterval.Milliseconds(),
			StableForMS:    dir.StableFor.Milliseconds(),
			MinAgeMS:       dir.MinAge.Milliseconds(),
			MaxWorkers:     dir.MaxWorkers,
			DryRun:         dir.DryRun,
			Exists:         err == nil && info,
		})
	}
	return views
}

func summaryView(summaries []cleaner.Summary) []cleaner.Summary { return summaries }

func stateOf(runner *engine.Runner) engine.State {
	if runner == nil {
		return engine.State{Directories: map[string]engine.DirState{}}
	}
	return runner.State()
}

// statPath reports whether path exists and is a directory.
func statPath(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}
