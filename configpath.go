package main

import (
	"os"
	"path/filepath"
)

// defaultConfigPath returns the configuration path used when -config is not
// given. The application directory is preferred when it is writable, which
// keeps portable and per-user installs self-contained; read-only installs such
// as /opt fall back to the per-user configuration directory so the interface
// can still create and save a configuration.
func defaultConfigPath(appDir string) string {
	const name = "directory-cleaner.yaml"
	if appDir != "" && dirWritable(appDir) {
		return filepath.Join(appDir, name)
	}
	if userDir, err := os.UserConfigDir(); err == nil && userDir != "" {
		return filepath.Join(userDir, "DirectoryCleaner", name)
	}
	if appDir == "" {
		return name
	}
	return filepath.Join(appDir, name)
}

func dirWritable(dir string) bool {
	file, err := os.CreateTemp(dir, ".dircleaner-probe-*")
	if err != nil {
		return false
	}
	name := file.Name()
	_ = file.Close()
	_ = os.Remove(name)
	return true
}
