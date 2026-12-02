//go:build desktopgui

package main

import (
	"context"
	"fmt"
	"time"

	"dircleaner/internal/cleaner"
	"dircleaner/internal/engine"
)

func timeDuration(milliseconds int) time.Duration {
	if milliseconds <= 0 {
		return 15 * time.Second
	}
	return time.Duration(milliseconds) * time.Millisecond
}

// RunState returns the current engine state.
func (a *App) RunState() engine.State {
	a.mu.Lock()
	runner := a.runner
	a.mu.Unlock()
	return stateOf(runner)
}

// StartRun launches a scan in the background.
func (a *App) StartRun(request RunRequest) (engine.State, error) {
	mode := engine.Mode(request.Mode)
	if mode != engine.ModeOnce && mode != engine.ModeContinuous {
		return engine.State{}, fmt.Errorf("未知运行模式 %q", request.Mode)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.runner == nil {
		return engine.State{}, fmt.Errorf("配置不可用：%v", a.cfgErr)
	}
	options := engine.StartOptions{Mode: mode, Directories: request.Directories}
	if request.UseOverride {
		value := request.DryRun
		options.DryRun = &value
	}
	if err := a.runner.Start(context.Background(), options); err != nil {
		return a.runner.State(), err
	}
	a.runMode = mode
	return a.runner.State(), nil
}

// StopRun cancels the current run and waits for the audit log to flush.
func (a *App) StopRun(timeoutMS int) (engine.State, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.runner == nil {
		return engine.State{}, nil
	}
	timeout := timeDuration(timeoutMS)
	if err := a.runner.Stop(timeout); err != nil {
		return a.runner.State(), err
	}
	a.runMode = ""
	return a.runner.State(), nil
}

// ScanOnce scans the selected directories and waits for the result.
func (a *App) ScanOnce(request RunRequest) ([]cleaner.Summary, error) {
	a.mu.Lock()
	runner := a.runner
	a.mu.Unlock()
	if runner == nil {
		return nil, fmt.Errorf("配置不可用")
	}
	options := engine.StartOptions{Directories: request.Directories}
	if request.UseOverride {
		value := request.DryRun
		options.DryRun = &value
	}
	return runner.ScanOnce(context.Background(), options)
}

// Measure reports current directory usage without deleting anything.
func (a *App) Measure(names []string) (map[string]cleaner.Usage, error) {
	a.mu.Lock()
	runner := a.runner
	a.mu.Unlock()
	if runner == nil {
		return nil, fmt.Errorf("配置不可用")
	}
	return runner.Measure(context.Background(), names)
}
