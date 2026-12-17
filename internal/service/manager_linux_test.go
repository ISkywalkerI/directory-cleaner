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

func writeUserConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "user-config.yaml")
	if err := os.WriteFile(path, []byte("version: 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRenderUnitQuotesPathsAndProtectsConfiguredDirectories(t *testing.T) {
	unit := string(renderUnit(Options{
		Name: "cleaner", Root: "/opt/Directory Cleaner", Executable: "/opt/Directory Cleaner/dircleaner-cli",
		Config: "/etc/directory cleaner/config.yaml", User: "directory-cleaner", Group: "directory-cleaner",
		WritePaths: []string{"/srv/data", "/var/log/cleaner", "/srv/data"},
	}))
	for _, want := range []string{`WorkingDirectory=/opt/Directory Cleaner`, `ExecStart="/opt/Directory Cleaner/dircleaner-cli" -config "/etc/directory cleaner/config.yaml"`, `ReadWritePaths="/srv/data"`, `ReadWritePaths="/var/log/cleaner"`} {
		if !strings.Contains(unit, want) {
			t.Fatalf("unit missing %q:\n%s", want, unit)
		}
	}
	// systemd 245（Ubuntu 20.04）不会为 WorkingDirectory= 去引号，带引号会导致服务无法加载。
	if strings.Contains(unit, `WorkingDirectory="`) {
		t.Fatalf("WorkingDirectory must not be quoted for systemd 245 compatibility:\n%s", unit)
	}
	if strings.Count(unit, `ReadWritePaths="/srv/data"`) != 1 {
		t.Fatalf("duplicate write path emitted:\n%s", unit)
	}
}

func TestInstallSystemdScriptWritesUnquotedWorkingDirectory(t *testing.T) {
	script, err := os.ReadFile(filepath.Join("..", "..", "deploy", "install-systemd.sh"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(script)
	// 与 GUI 生成的 unit 保持一致：systemd 245 的 WorkingDirectory= 不去引号。
	if !strings.Contains(text, "\nWorkingDirectory=$STATE_DIR\n") {
		t.Fatalf("install-systemd.sh must emit an unquoted WorkingDirectory:\n%s", text)
	}
	if strings.Contains(text, "WorkingDirectory="+`$(quote`) {
		t.Fatal("install-systemd.sh must not quote WorkingDirectory")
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
	options := Options{Name: "directory-cleaner-test", Root: "/opt/directory-cleaner", Executable: "/opt/directory-cleaner/dircleaner-cli", Config: writeUserConfig(t), User: "directory-cleaner", Group: "directory-cleaner"}
	if err := manager.Perform(context.Background(), Install, options); err == nil {
		t.Fatal("service activation failure was ignored")
	}
	if _, err := os.Stat(filepath.Join(unitDir, options.Name+".service")); !os.IsNotExist(err) {
		t.Fatalf("failed install left a partial unit: %v", err)
	}
}

func TestManagerInstallSnapshotsConfigAndIsIdempotent(t *testing.T) {
	unitDir := t.TempDir()
	config := writeUserConfig(t)
	var calls [][]string
	manager := newManager(func(_ context.Context, command string, args ...string) ([]byte, error) {
		calls = append(calls, append([]string{command}, args...))
		return nil, nil
	}, unitDir)
	options := Options{Name: "directory-cleaner-test", Root: "/opt/directory-cleaner", Executable: "/opt/directory-cleaner/dircleaner-cli", Config: config, User: "directory-cleaner", Group: "directory-cleaner", WritePaths: []string{"/srv/data"}}

	if err := manager.Perform(context.Background(), Install, options); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0][1] != "daemon-reload" || calls[1][1] != "enable" {
		t.Fatalf("unexpected commands: %v", calls)
	}

	unitPath := filepath.Join(unitDir, options.Name+".service")
	data, err := os.ReadFile(unitPath)
	if err != nil {
		t.Fatal(err)
	}
	unit := string(data)
	serviceConfig := filepath.Join(unitDir, ".etc", "config.yaml")
	stateDir := filepath.Join(unitDir, ".state")
	for _, want := range []string{
		`WorkingDirectory=` + stateDir,
		`ExecStart="` + options.Executable + `" -config "` + serviceConfig + `"`,
		`ReadWritePaths="/srv/data"`,
		`ReadWritePaths="` + stateDir + `"`,
	} {
		if !strings.Contains(unit, want) {
			t.Fatalf("unit missing %q:\n%s", want, unit)
		}
	}
	copied, err := os.ReadFile(serviceConfig)
	if err != nil {
		t.Fatalf("service configuration was not snapshotted: %v", err)
	}
	if string(copied) != "version: 1\n" {
		t.Fatalf("unexpected service configuration: %q", copied)
	}

	// 再次安装同一服务：覆盖 unit 并 restart，而不是报错。
	if err := manager.Perform(context.Background(), Install, options); err != nil {
		t.Fatalf("reinstall should update the managed unit: %v", err)
	}
	if len(calls) != 4 || calls[3][1] != "restart" {
		t.Fatalf("reinstall should restart the service, got %v", calls)
	}

	if err := manager.Perform(context.Background(), Uninstall, options); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(unitPath); !os.IsNotExist(err) {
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
	err := manager.Perform(context.Background(), Stop, Options{Name: name, Executable: "/opt/directory-cleaner/dircleaner-cli"})
	if err == nil || calls != 0 {
		t.Fatalf("unowned service was stopped: err=%v calls=%d", err, calls)
	}
	options := Options{Name: name, Root: "/opt/directory-cleaner", Executable: "/opt/directory-cleaner/dircleaner-cli", Config: writeUserConfig(t), User: "directory-cleaner", Group: "directory-cleaner"}
	if err := manager.Perform(context.Background(), Install, options); err == nil || calls != 0 {
		t.Fatalf("unowned unit was overwritten: err=%v calls=%d", err, calls)
	}
}
