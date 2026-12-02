//go:build desktopgui

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"dircleaner/internal/service"
)

// ServiceInfo reports the service registration and runtime state.
func (a *App) ServiceInfo() (ServiceInfo, error) {
	supported := runtime.GOOS == "windows" || runtime.GOOS == "linux"
	options, err := a.serviceOptions()
	if err != nil {
		return ServiceInfo{Supported: supported, Elevated: isElevated(), Helper: a.cliPath(), Status: err.Error()}, err
	}
	manager := service.NewManager()
	status, statusErr := manager.Status(context.Background(), options.Name)
	info := ServiceInfo{
		Supported:  supported,
		Installed:  installedFromStatus(status, statusErr),
		Status:     strings.TrimSpace(status),
		Name:       options.Name,
		Executable: options.Executable,
		Config:     options.Config,
		Root:       options.Root,
		User:       options.User,
		Group:      options.Group,
		WritePaths: options.WritePaths,
		Elevated:   isElevated(),
		Helper:     options.Helper,
		LegacyName: legacyServiceName,
	}
	if !strings.EqualFold(options.Name, legacyServiceName) {
		legacyStatus, legacyErr := manager.Status(context.Background(), legacyServiceName)
		info.LegacyInstalled = installedFromStatus(legacyStatus, legacyErr)
	}
	if statusErr != nil && info.Status == "" {
		info.Status = statusErr.Error()
	}
	if !strings.EqualFold(filepath.Base(options.Executable), cliBinaryName()) {
		info.Status = fmt.Sprintf("服务应指向无界面程序 %s", options.Executable)
	}
	return info, nil
}

// ServiceStatus re-reads the state of an installed service.
func (a *App) ServiceStatus(name string) (string, error) {
	name = a.serviceName(name)
	if !service.ValidName(name) {
		return "", fmt.Errorf("服务名称只能包含字母、数字、点、下划线、@ 与连字符")
	}
	output, err := service.NewManager().Status(context.Background(), name)
	if output == "" && err != nil {
		return "", err
	}
	return strings.TrimSpace(output), err
}

// ServiceAction performs install/start/stop/restart/uninstall.
func (a *App) ServiceAction(action string, name string) (ServiceInfo, error) {
	name = a.serviceName(name)
	options, err := a.serviceOptions()
	if err != nil {
		return ServiceInfo{}, err
	}
	options.Name = name
	verb := service.Action(strings.ToLower(strings.TrimSpace(action)))

	a.mu.Lock()
	if a.runner != nil && a.runner.State().Running {
		_ = a.runner.Stop(timeDuration(15000))
	}
	a.mu.Unlock()

	if err := service.Execute(context.Background(), verb, options); err != nil {
		return ServiceInfo{}, err
	}
	a.settings.ServiceName = name
	saveSettings(a.settings)
	return a.ServiceInfo()
}

func (a *App) serviceName(name string) string {
	name = strings.TrimSpace(name)
	if name != "" {
		return name
	}
	if a.settings.ServiceName != "" {
		return a.settings.ServiceName
	}
	return defaultServiceName
}

func (a *App) serviceOptions() (service.Options, error) {
	a.mu.Lock()
	configPath := a.configPath
	cfg := a.cfg
	exists := a.exists
	a.mu.Unlock()

	if !exists {
		return service.Options{}, fmt.Errorf("请先保存配置文件")
	}
	cli := a.cliPath()
	info, err := os.Stat(cli)
	if err != nil || info.IsDir() {
		return service.Options{}, fmt.Errorf("未找到无界面程序 %s，请与 GUI 放在同一目录", cli)
	}
	options := service.Options{
		Name:       a.serviceName(""),
		Root:       a.appDir,
		Executable: cli,
		Config:     configPath,
		User:       a.settings.ServiceUser,
		Group:      a.settings.ServiceGroup,
		Helper:     cli,
	}
	if runtime.GOOS == "windows" {
		options.User = ""
		options.Group = ""
	}
	if runtime.GOOS == "linux" {
		if options.User == "" {
			options.User = "directory-cleaner"
		}
		if options.Group == "" {
			options.Group = "directory-cleaner"
		}
		paths := []string{cfg.AuditLogDir}
		for _, dir := range cfg.Directories {
			paths = append(paths, dir.Path)
		}
		for _, path := range paths {
			if absolute, err := filepath.Abs(path); err == nil {
				options.WritePaths = append(options.WritePaths, absolute)
			}
		}
	}
	return options, nil
}

func cliBinaryName() string {
	if runtime.GOOS == "windows" {
		return "dircleaner-cli.exe"
	}
	return "dircleaner-cli"
}

func installedFromStatus(status string, err error) bool {
	return err == nil && !looksMissing(status)
}

func looksMissing(status string) bool {
	lower := strings.ToLower(status)
	for _, marker := range []string{"does not exist", "not-found", "loadstate=not-found", "failed to open service"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
