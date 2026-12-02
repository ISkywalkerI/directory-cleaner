//go:build desktopgui

package main

import (
	"errors"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInstalledFromStatus(t *testing.T) {
	cases := []struct {
		name   string
		status string
		err    error
		want   bool
	}{
		{"windows running", "SERVICE_NAME: directory-cleaner\nSTATE : 4 RUNNING", nil, true},
		{"windows missing", "The specified service does not exist as an installed service.", errors.New("exit status 1060"), false},
		{"systemd present", "LoadState=loaded\nActiveState=active", nil, true},
		{"systemd missing", "LoadState=not-found\nActiveState=inactive", nil, false},
		{"error without output", "", errors.New("boom"), false},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			if got := installedFromStatus(item.status, item.err); got != item.want {
				t.Fatalf("installedFromStatus(%q, %v) = %t, want %t", item.status, item.err, got, item.want)
			}
		})
	}
}

func TestCLIBinaryNameIsRenamed(t *testing.T) {
	want := "dircleaner-cli"
	if runtime.GOOS == "windows" {
		want += ".exe"
	}
	if got := cliBinaryName(); got != want {
		t.Fatalf("cliBinaryName() = %q, want %q", got, want)
	}
	app := &App{appDir: t.TempDir()}
	if base := filepath.Base(app.cliPath()); base != want {
		t.Fatalf("cliPath() base = %q, want %q", base, want)
	}
}

func TestServiceNameFallsBackToLowercaseDefault(t *testing.T) {
	app := &App{}
	if got := app.serviceName(""); got != defaultServiceName {
		t.Fatalf("serviceName fallback = %q, want %q", got, defaultServiceName)
	}
	if got := app.serviceName("custom"); got != "custom" {
		t.Fatalf("explicit service name lost: %q", got)
	}
}
