//go:build desktopgui

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultServiceName = "directory-cleaner"
	legacyServiceName  = "DirectoryCleaner"
)

type settings struct {
	Theme        string  `json:"theme"`
	ServiceName  string  `json:"serviceName"`
	ServiceUser  string  `json:"serviceUser"`
	ServiceGroup string  `json:"serviceGroup"`
	UI           UIState `json:"ui"`
}

func defaultSettings() settings {
	return settings{
		Theme:        "system",
		ServiceName:  defaultServiceName,
		ServiceUser:  "directory-cleaner",
		ServiceGroup: "directory-cleaner",
	}
}

// migrateServiceName moves the old mixed-case default to the lowercase name
// while preserving names the user typed themselves.
func migrateServiceName(name string) string {
	if strings.TrimSpace(name) == "" || name == legacyServiceName {
		return defaultServiceName
	}
	return name
}

func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "DirectoryCleaner", "settings.json")
}

func loadSettings() settings {
	result := defaultSettings()
	data, err := os.ReadFile(settingsPath())
	if err != nil {
		return result
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return defaultSettings()
	}
	defaults := defaultSettings()
	result.ServiceName = migrateServiceName(result.ServiceName)
	if result.ServiceUser == "" {
		result.ServiceUser = defaults.ServiceUser
	}
	if result.ServiceGroup == "" {
		result.ServiceGroup = defaults.ServiceGroup
	}
	if result.Theme == "" {
		result.Theme = defaults.Theme
	}
	return result
}

func saveSettings(value settings) {
	path := settingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0o644)
}
