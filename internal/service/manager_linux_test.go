//go:build linux

package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderUnitQuotesPathsAndProtectsConfiguredDirectories(t *testing.T) {
	unit := string(renderUnit(Options{
		Name: "cleaner", Root: "/opt/Directory Cleaner", Executable: "/opt/Directory Cleaner/dircleaner",
		Config: "/etc/directory cleaner/config.yaml", User: "directory-cleaner", Group: "directory-cleaner",
		WritePaths: []string{"/srv/data", "/var/log/cleaner", "/srv/data"},
	}))
	for _, want := range []string{`WorkingDirectory="/opt/Directory Cleaner"`, `ExecStart="/opt/Directory Cleaner/dircleaner" -config "/etc/directory cleaner/config.yaml"`, `ReadWritePaths="/srv/data"`, `ReadWritePaths="/var/log/cleaner"`} {
		if !strings.Contains(unit, want) {
			t.Fatalf("unit missing %q:\n%s", want, unit)
		}
	}
	if strings.Count(unit, `ReadWritePaths="/srv/data"`) != 1 {
		t.Fatalf("duplicate write path emitted:\n%s", unit)
	}
}

func TestManagerRollsBackUnitWhenServiceActivationFails(t *testing.T) {
	unitDir := t.TempDir()
	manager := newManager(func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if len(args) > 0 && args[0] == "enable" {
			return []byte("failed to start"), errors.New("start failed")
		}
		return nil, nil
	}, unitDir)
	options := Options{Name: "directory-cleaner-test", Root: "/opt/directory-cleaner", Executable: "/opt/directory-cleaner/dircleaner", Config: "/etc/directory-cleaner/config.yaml", User: "directory-cleaner", Group: "directory-cleaner"}
	if err := manager.Perform(context.Background(), Install, options); err == nil {
		t.Fatal("service activation failure was ignored")
	}
	if _, err := os.Stat(filepath.Join(unitDir, options.Name+".service")); !os.IsNotExist(err) {
		t.Fatalf("failed install left a partial unit: %v", err)
	}
}

func TestManagerInstallAndUninstallOnlyOwnedUnits(t *testing.T) {
	unitDir := t.TempDir()
	var calls [][]string
	manager := newManager(func(_ context.Context, command string, args ...string) ([]byte, error) {
		calls = append(calls, append([]string{command}, args...))
		return nil, nil
	}, unitDir)
	options := Options{Name: "directory-cleaner-test", Root: "/opt/directory-cleaner", Executable: "/opt/directory-cleaner/dircleaner", Config: "/etc/directory-cleaner/config.yaml", User: "directory-cleaner", Group: "directory-cleaner", WritePaths: []string{"/srv/data"}}
	if err := manager.Perform(context.Background(), Install, options); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0][1] != "daemon-reload" || calls[1][1] != "enable" {
		t.Fatalf("unexpected commands: %v", calls)
	}
	if err := manager.Perform(context.Background(), Install, options); err == nil {
		t.Fatal("existing unit was overwritten")
	}
	if err := manager.Perform(context.Background(), Uninstall, options); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(unitDir, options.Name+".service")); !os.IsNotExist(err) {
		t.Fatalf("unit remains after uninstall: %v", err)
	}
}

func TestManagerRefusesUnownedUnitActions(t *testing.T) {
	unitDir := t.TempDir()
	name := "other-service"
	if err := os.WriteFile(filepath.Join(unitDir, name+".service"), []byte("[Service]\nExecStart=/usr/bin/other\n"), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	manager := newManager(func(context.Context, string, ...string) ([]byte, error) {
		calls++
		return nil, nil
	}, unitDir)
	err := manager.Perform(context.Background(), Stop, Options{Name: name, Executable: "/opt/directory-cleaner/dircleaner"})
	if err == nil || calls != 0 {
		t.Fatalf("unowned service was stopped: err=%v calls=%d", err, calls)
	}
}
