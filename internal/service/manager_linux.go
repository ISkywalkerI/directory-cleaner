//go:build linux

package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const defaultUnitDir = "/etc/systemd/system"

var accountNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

type Manager struct {
	command Command
	unitDir string
}

func NewManager() *Manager {
	return &Manager{command: commandOutput, unitDir: defaultUnitDir}
}

func newManager(command Command, unitDir string) *Manager {
	return &Manager{command: command, unitDir: unitDir}
}

func (m *Manager) Status(ctx context.Context, name string) (string, error) {
	if !validName(name) {
		return "", fmt.Errorf("invalid service name %q", name)
	}
	output, err := m.command(ctx, "systemctl", "show", "--no-page", name+".service", "--property=LoadState", "--property=ActiveState", "--property=UnitFileState")
	if err != nil {
		return strings.TrimSpace(string(output)), err
	}
	return strings.TrimSpace(string(output)), nil
}

func (m *Manager) Perform(ctx context.Context, action Action, options Options) error {
	if !validAction(action) {
		return fmt.Errorf("unsupported service action %q", action)
	}
	if !validName(options.Name) {
		return fmt.Errorf("invalid service name %q", options.Name)
	}
	unitPath := filepath.Join(m.unitDir, options.Name+".service")
	switch action {
	case Install:
		if options.Executable == "" || options.Config == "" || options.Root == "" || options.User == "" || options.Group == "" {
			return errors.New("service install requires executable, config, working directory, user, and group")
		}
		if !accountNamePattern.MatchString(options.User) || !accountNamePattern.MatchString(options.Group) {
			return errors.New("service user and group may contain only letters, digits, dot, underscore, and hyphen")
		}
		if _, err := os.Stat(unitPath); err == nil {
			return fmt.Errorf("systemd unit already exists and was left unchanged: %s", unitPath)
		} else if !os.IsNotExist(err) {
			return err
		}
		data := renderUnit(options)
		if err := writeAtomic(unitPath, data); err != nil {
			return err
		}
		if _, err := m.command(ctx, "systemctl", "daemon-reload"); err != nil {
			_ = os.Remove(unitPath)
			_, _ = m.command(ctx, "systemctl", "daemon-reload")
			return err
		}
		if _, err := m.command(ctx, "systemctl", "enable", "--now", options.Name+".service"); err != nil {
			_, _ = m.command(ctx, "systemctl", "disable", "--now", options.Name+".service")
			_ = os.Remove(unitPath)
			_, _ = m.command(ctx, "systemctl", "daemon-reload")
			return err
		}
		return nil
	case Uninstall:
		data, err := os.ReadFile(unitPath)
		if err != nil {
			return fmt.Errorf("read systemd unit: %w", err)
		}
		if !strings.Contains(string(data), "# Managed by Directory Cleaner GUI") {
			return errors.New("unit is not managed by Directory Cleaner GUI and was left unchanged")
		}
		if _, err := m.command(ctx, "systemctl", "disable", "--now", options.Name+".service"); err != nil {
			return err
		}
		if err := os.Remove(unitPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove systemd unit: %w", err)
		}
		_, err = m.command(ctx, "systemctl", "daemon-reload")
		return err
	default:
		if err := m.ensureCleanerUnit(unitPath, options.Executable); err != nil {
			return err
		}
		_, err := m.command(ctx, "systemctl", string(action), options.Name+".service")
		return err
	}
}

func Execute(ctx context.Context, action Action, options Options) error {
	if os.Geteuid() == 0 {
		return NewManager().Perform(ctx, action, options)
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	payload, err := json.Marshal(struct {
		Action  Action  `json:"action"`
		Options Options `json:"options"`
	}{action, options})
	if err != nil {
		return err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	output, err := exec.CommandContext(ctx, "pkexec", executable, "--service-helper", encoded).CombinedOutput()
	if err != nil {
		return fmt.Errorf("privileged service action failed: %w: %s", err, strings.TrimSpace(string(output)))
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

func (m *Manager) ensureCleanerUnit(path, executable string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read systemd unit: %w", err)
	}
	if !strings.Contains(string(data), "ExecStart=") || !strings.Contains(strings.ToLower(filepath.Base(executable)), "dircleaner") || !strings.Contains(string(data), executable) {
		return errors.New("selected unit is not a Directory Cleaner service")
	}
	return nil
}

func renderUnit(options Options) []byte {
	var unit strings.Builder
	unit.WriteString("# Managed by Directory Cleaner GUI\n[Unit]\nDescription=Directory Cleaner\nAfter=local-fs.target\n\n[Service]\nType=simple\n")
	unit.WriteString("WorkingDirectory=" + systemdQuote(options.Root) + "\n")
	unit.WriteString("ExecStart=" + systemdQuote(options.Executable) + " -config " + systemdQuote(options.Config) + "\n")
	unit.WriteString("Restart=on-failure\nRestartSec=10\nUser=" + options.User + "\nGroup=" + options.Group + "\n")
	unit.WriteString("NoNewPrivileges=true\nProtectSystem=full\n")
	paths := append([]string(nil), options.WritePaths...)
	sort.Strings(paths)
	seen := make(map[string]bool, len(paths))
	for _, path := range paths {
		if filepath.IsAbs(path) && !seen[path] {
			seen[path] = true
			unit.WriteString("ReadWritePaths=" + systemdQuote(path) + "\n")
		}
	}
	unit.WriteString("\n[Install]\nWantedBy=multi-user.target\n")
	return []byte(unit.String())
}

func systemdQuote(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", "\\n", "\t", "\\t").Replace(value) + `"`
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".directory-cleaner-*.service")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Chmod(0644); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Link(tempPath, path); err != nil {
		return err
	}
	if err := os.Remove(tempPath); err != nil {
		return err
	}
	return nil
}

func commandOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}
