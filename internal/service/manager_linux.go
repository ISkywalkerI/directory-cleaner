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
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const defaultUnitDir = "/etc/systemd/system"

// Service configuration is snapshotted into /etc so the service account can
// read it regardless of the caller's home directory permissions. Relative
// paths (such as the default audit_log_dir) resolve against the state dir,
// which is writable by the service account.
const (
	defaultEtcDir   = "/etc/directory-cleaner"
	defaultStateDir = "/var/lib/directory-cleaner"
)

var accountNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

type Manager struct {
	command  Command
	unitDir  string
	etcDir   string
	stateDir string
}

func NewManager() *Manager {
	return &Manager{
		command:  commandOutput,
		unitDir:  defaultUnitDir,
		etcDir:   defaultEtcDir,
		stateDir: defaultStateDir,
	}
}

func newManager(command Command, unitDir string) *Manager {
	return &Manager{
		command:  command,
		unitDir:  unitDir,
		etcDir:   filepath.Join(unitDir, ".etc"),
		stateDir: filepath.Join(unitDir, ".state"),
	}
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

		// 已存在的 unit：仅允许覆盖自己管理的文件，用于"改完配置重新安装"。
		existing, readErr := os.ReadFile(unitPath)
		managed := false
		if readErr == nil {
			if !strings.Contains(string(existing), "# Managed by Directory Cleaner GUI") {
				return fmt.Errorf("systemd unit already exists and was left unchanged: %s", unitPath)
			}
			managed = true
		} else if !os.IsNotExist(readErr) {
			return readErr
		}

		// 把当前配置固化为系统副本：服务账号无需读取调用者的 home 目录。
		configData, err := os.ReadFile(options.Config)
		if err != nil {
			return fmt.Errorf("read configuration for the service: %w", err)
		}
		if err := os.MkdirAll(m.etcDir, 0o755); err != nil {
			return fmt.Errorf("create service config directory: %w", err)
		}
		serviceConfig := filepath.Join(m.etcDir, "config.yaml")
		if err := os.WriteFile(serviceConfig, configData, 0o644); err != nil {
			return fmt.Errorf("write service configuration: %w", err)
		}

		// 相对路径（例如默认 audit_log_dir: logs）以可写的 state 目录为基准。
		if err := os.MkdirAll(m.stateDir, 0o750); err != nil {
			return fmt.Errorf("create service state directory: %w", err)
		}
		if account, lookupErr := user.Lookup(options.User); lookupErr == nil {
			if uid, convErr := strconv.Atoi(account.Uid); convErr == nil {
				if gid, convErr := strconv.Atoi(account.Gid); convErr == nil {
					_ = os.Chown(m.stateDir, uid, gid)
				}
			}
		}

		serviceOptions := options
		serviceOptions.Config = serviceConfig
		serviceOptions.Root = m.stateDir
		serviceOptions.WritePaths = append(append([]string(nil), options.WritePaths...), m.stateDir)

		data := renderUnit(serviceOptions)
		if err := writeAtomic(unitPath, data); err != nil {
			return err
		}
		if _, err := m.command(ctx, "systemctl", "daemon-reload"); err != nil {
			_ = os.Remove(unitPath)
			_, _ = m.command(ctx, "systemctl", "daemon-reload")
			return err
		}
		if managed {
			if _, err := m.command(ctx, "systemctl", "restart", options.Name+".service"); err != nil {
				_ = os.Remove(unitPath)
				_, _ = m.command(ctx, "systemctl", "daemon-reload")
				return err
			}
			return nil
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
	executable, err := helperExecutable(options)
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
	// systemd 245（Ubuntu 20.04）不会为 WorkingDirectory= 去掉引号；写成带引号
	// 会使路径不再是绝对路径并报 bad unit file setting。该字段直接取整行值，
	// 路径中的空格无需引号，因此原样输出即可兼容 20.04/22.04/24.04。
	unit.WriteString("WorkingDirectory=" + options.Root + "\n")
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
	// Rename replaces an existing unit; os.Link would fail on reinstall.
	return os.Rename(tempPath, path)
}

func commandOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}
