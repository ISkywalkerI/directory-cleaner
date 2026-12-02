//go:build windows

package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsServiceNameValidationAndPowerShellEncoding(t *testing.T) {
	if !validName("DirectoryCleaner-1") || validName("bad name;Remove-Service") {
		t.Fatal("service name validation is unsafe")
	}
	encoded := utf16LE("service ✓")
	if len(encoded)%2 != 0 || len(encoded) == 0 || !strings.Contains(string(encoded), "\x13\x27") {
		t.Fatalf("unexpected UTF-16LE encoding: %x", encoded)
	}
}

func TestWindowsManagerInstallAndActionUseValidatedCommands(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "deploy"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "deploy", "install-nssm.ps1"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "tools"), 0700); err != nil {
		t.Fatal(err)
	}
	nssm := filepath.Join(root, "tools", "nssm.exe")
	if err := os.WriteFile(nssm, nil, 0600); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "dircleaner-cli.exe")
	var commands [][]string
	manager := &Manager{runner: func(_ context.Context, command string, args ...string) ([]byte, error) {
		commands = append(commands, append([]string{command}, args...))
		if len(args) >= 3 && args[0] == "get" && args[2] == "Application" {
			return []byte(executable), nil
		}
		return nil, nil
	}}
	options := Options{Name: "directory-cleaner", Root: root, Executable: executable, Config: filepath.Join(root, "directory-cleaner.yaml")}
	if err := manager.Perform(context.Background(), Install, options); err != nil {
		t.Fatal(err)
	}
	if err := manager.Perform(context.Background(), Start, options); err != nil {
		t.Fatal(err)
	}
	if len(commands) != 3 || !strings.HasSuffix(commands[0][0], "powershell.exe") || commands[1][1] != "get" || commands[2][1] != "start" {
		t.Fatalf("unexpected service commands: %v", commands)
	}
}

func TestWindowsManagerRejectsUnrelatedService(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "tools"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tools", "nssm.exe"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	manager := &Manager{runner: func(context.Context, string, ...string) ([]byte, error) {
		return []byte(filepath.Join(root, "other.exe")), nil
	}}
	err := manager.Perform(context.Background(), Start, Options{Name: "Other", Root: root, Executable: filepath.Join(root, "dircleaner-cli.exe")})
	if err == nil {
		t.Fatal("unrelated service was controlled")
	}
}
