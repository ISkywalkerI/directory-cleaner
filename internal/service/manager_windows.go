//go:build windows

package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const cpOEM = 1 // CP_OEMCP

var (
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	procMultiByteToWideChar = kernel32.NewProc("MultiByteToWideChar")
	procGetOEMCP            = kernel32.NewProc("GetOEMCP")
)

type Manager struct{ runner Command }

func NewManager() *Manager { return &Manager{runner: commandOutput} }

func (m *Manager) Status(ctx context.Context, name string) (string, error) {
	if !validName(name) {
		return "", fmt.Errorf("invalid service name %q", name)
	}
	return m.command(ctx, "sc.exe", "query", name)
}

func (m *Manager) Perform(ctx context.Context, action Action, options Options) error {
	if !validAction(action) {
		return fmt.Errorf("unsupported service action %q", action)
	}
	if !validName(options.Name) {
		return fmt.Errorf("invalid service name %q", options.Name)
	}
	switch action {
	case Install:
		if options.Root == "" || options.Config == "" || options.Executable == "" {
			return fmt.Errorf("service install requires application directory, executable, and config")
		}
		script := filepath.Join(options.Root, "deploy", "install-nssm.ps1")
		if _, err := os.Stat(script); err != nil {
			return fmt.Errorf("find NSSM installer %s: %w", script, err)
		}
		_, err := m.command(ctx, "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script, "-Root", options.Root, "-ServiceName", options.Name, "-Config", options.Config)
		return err
	default:
		nssm, err := findNSSM(options.Root)
		if err != nil {
			return err
		}
		if err := m.ensureCleanerService(ctx, nssm, options); err != nil {
			return err
		}
		if action == Uninstall {
			_, _ = m.command(ctx, nssm, "stop", options.Name)
			_, err = m.command(ctx, nssm, "remove", options.Name, "confirm")
			return err
		}
		_, err = m.command(ctx, nssm, string(action), options.Name)
		return err
	}
}

func Execute(ctx context.Context, action Action, options Options) error {
	payload, err := json.Marshal(struct {
		Action  Action  `json:"action"`
		Options Options `json:"options"`
	}{action, options})
	if err != nil {
		return err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	executable, err := helperExecutable(options)
	if err != nil {
		return err
	}
	stdout, err := os.CreateTemp("", "dircleaner-service-*.out")
	if err != nil {
		return err
	}
	stdoutPath := stdout.Name()
	_ = stdout.Close()
	defer os.Remove(stdoutPath)
	stderr, err := os.CreateTemp("", "dircleaner-service-*.err")
	if err != nil {
		return err
	}
	stderrPath := stderr.Name()
	_ = stderr.Close()
	defer os.Remove(stderrPath)

	script := "$p = Start-Process -FilePath " + psQuote(executable) +
		" -ArgumentList @('--service-helper'," + psQuote(encoded) + ") -Verb RunAs -Wait -PassThru -RedirectStandardOutput " +
		psQuote(stdoutPath) + " -RedirectStandardError " + psQuote(stderrPath) + "; exit $p.ExitCode"
	commandText := base64.StdEncoding.EncodeToString([]byte(utf16LE(script)))
	output, err := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", commandText).CombinedOutput()
	stdoutData, _ := os.ReadFile(stdoutPath)
	stderrData, _ := os.ReadFile(stderrPath)
	detail := strings.TrimSpace(strings.Join([]string{
		strings.TrimSpace(string(stdoutData)),
		strings.TrimSpace(string(stderrData)),
		strings.TrimSpace(decodeOEM(output)),
	}, " "))
	if err != nil {
		return fmt.Errorf("elevated service action failed: %w: %s", err, detail)
	}
	return nil
}

func RunHelper(ctx context.Context, encoded string) error {
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("decode service request: %w", err)
	}
	var request struct {
		Action  Action  `json:"action"`
		Options Options `json:"options"`
	}
	if err := json.Unmarshal(payload, &request); err != nil {
		return fmt.Errorf("parse service request: %w", err)
	}
	return NewManager().Perform(ctx, request.Action, request.Options)
}

func findNSSM(root string) (string, error) {
	path := filepath.Join(root, "tools", "nssm.exe")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	path, err := exec.LookPath("nssm.exe")
	if err != nil {
		return "", fmt.Errorf("NSSM was not found beside the application or on PATH")
	}
	return path, nil
}

func (m *Manager) ensureCleanerService(ctx context.Context, nssm string, options Options) error {
	application, err := m.command(ctx, nssm, "get", options.Name, "Application")
	if err != nil {
		return fmt.Errorf("inspect service application: %w", err)
	}
	want, err := filepath.Abs(options.Executable)
	if err != nil {
		return err
	}
	got, err := filepath.Abs(strings.TrimSpace(application))
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Clean(got), filepath.Clean(want)) {
		return fmt.Errorf("service %q does not point to this Directory Cleaner executable", options.Name)
	}
	return nil
}

func (m *Manager) command(ctx context.Context, name string, args ...string) (string, error) {
	raw, err := m.runner(ctx, name, args...)
	output := decodeOEM(raw)
	if err != nil {
		return output, fmt.Errorf("%s %s: %w: %s", filepath.Base(name), strings.Join(args, " "), err, strings.TrimSpace(output))
	}
	return output, nil
}

func commandOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// decodeOEM converts console output from the active OEM code page to UTF-8.
// sc.exe and NSSM write text in that code page even when stdout is a pipe, so
// the raw bytes would otherwise reach the JSON bridge as mojibake.
func decodeOEM(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	size, _, _ := procMultiByteToWideChar.Call(cpOEM, 0,
		uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0, 0)
	if size == 0 {
		return string(data)
	}
	wide := make([]uint16, size)
	written, _, _ := procMultiByteToWideChar.Call(cpOEM, 0,
		uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)),
		uintptr(unsafe.Pointer(&wide[0])), uintptr(len(wide)))
	if written == 0 {
		return string(data)
	}
	return string(utf16.Decode(wide[:int(written)]))
}

func oemCodePage() uint32 {
	value, _, _ := procGetOEMCP.Call()
	return uint32(value)
}

func psQuote(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }

func utf16LE(value string) []byte {
	units := utf16.Encode([]rune(value))
	encoded := make([]byte, 0, len(units)*2)
	for _, unit := range units {
		encoded = append(encoded, byte(unit), byte(unit>>8))
	}
	return encoded
}
