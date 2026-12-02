package config

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type ByteSize int64

func (b *ByteSize) UnmarshalYAML(node *yaml.Node) error {
	value := strings.ToUpper(strings.TrimSpace(node.Value))
	multiplier := int64(1)
	for suffix, factor := range map[string]int64{"KB": 1 << 10, "MB": 1 << 20, "GB": 1 << 30, "TB": 1 << 40} {
		if strings.HasSuffix(value, suffix) {
			value = strings.TrimSpace(strings.TrimSuffix(value, suffix))
			multiplier = factor
			break
		}
	}
	number, err := strconv.ParseFloat(value, 64)
	bytes := number * float64(multiplier)
	if err != nil || number < 0 || math.IsNaN(bytes) || math.IsInf(bytes, 0) || bytes >= math.Exp2(63) {
		return fmt.Errorf("invalid byte size %q", node.Value)
	}
	*b = ByteSize(bytes)
	return nil
}

type Config struct {
	Version     int         `yaml:"version"`
	Defaults    Defaults    `yaml:"defaults"`
	Directories []Directory `yaml:"directories"`
}

type Defaults struct {
	ScanInterval     string    `yaml:"scan_interval"`
	StableFor        string    `yaml:"stable_for"`
	MinAge           string    `yaml:"min_age"`
	MaxWorkers       int       `yaml:"max_workers"`
	DryRun           *bool     `yaml:"dry_run"`
	AuditLogDir      string    `yaml:"audit_log_dir"`
	AuditLogMaxBytes *ByteSize `yaml:"audit_log_max_bytes"`
}

type Directory struct {
	Name         string   `yaml:"name"`
	Path         string   `yaml:"path"`
	TriggerBytes ByteSize `yaml:"trigger_bytes"`
	TargetBytes  ByteSize `yaml:"target_bytes"`
	ScanInterval string   `yaml:"scan_interval"`
	StableFor    string   `yaml:"stable_for"`
	MinAge       string   `yaml:"min_age"`
	MaxWorkers   int      `yaml:"max_workers"`
	DryRun       *bool    `yaml:"dry_run"`
}

type ResolvedDirectory struct {
	Name         string
	Path         string
	TriggerBytes int64
	TargetBytes  int64
	ScanInterval time.Duration
	StableFor    time.Duration
	MinAge       time.Duration
	MaxWorkers   int
	DryRun       bool
}

type ResolvedConfig struct {
	Directories      []ResolvedDirectory
	AuditLogDir      string
	AuditLogMaxBytes int64
}

func Load(path string) (ResolvedConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ResolvedConfig{}, fmt.Errorf("read config: %w", err)
	}
	return LoadBytes(data)
}

func LoadBytes(data []byte) (ResolvedConfig, error) {
	raw, err := Parse(data)
	if err != nil {
		return ResolvedConfig{}, err
	}
	return Resolve(raw)
}

func Parse(data []byte) (Config, error) {
	var raw Config
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	if _, err := Resolve(raw); err != nil {
		return Config{}, err
	}
	return raw, nil
}

func LoadRaw(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	raw, err := Parse(data)
	if err != nil {
		return Config{}, err
	}
	return raw, nil
}

func Save(path string, raw Config) error {
	data, err := Marshal(raw)
	if err != nil {
		return err
	}
	return SaveBytes(path, data)
}

func SaveBytes(path string, data []byte) error {
	if _, err := LoadBytes(data); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	file, err := os.CreateTemp(dir, ".directory-cleaner-*.yaml")
	if err != nil {
		return fmt.Errorf("create temporary config: %w", err)
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return fmt.Errorf("write config: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync config: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close config: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}

func Marshal(raw Config) ([]byte, error) {
	data, err := yaml.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	if _, err := LoadBytes(data); err != nil {
		return nil, err
	}
	return data, nil
}

func SetDirectoryPath(data []byte, index int, path string) ([]byte, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("config must be a YAML mapping")
	}
	root := document.Content[0]
	var directories *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "directories" {
			directories = root.Content[i+1]
			break
		}
	}
	if directories == nil || directories.Kind != yaml.SequenceNode || index < 0 || index >= len(directories.Content) {
		return nil, fmt.Errorf("directory index %d is unavailable", index)
	}
	entry := directories.Content[index]
	if entry.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("directory entry %d must be a mapping", index)
	}
	for i := 0; i+1 < len(entry.Content); i += 2 {
		if entry.Content[i].Value == "path" {
			entry.Content[i+1].Value = path
			entry.Content[i+1].Tag = "!!str"
			entry.Content[i+1].Style = yaml.DoubleQuotedStyle
			return yaml.Marshal(&document)
		}
	}
	entry.Content = append(entry.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "path"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: path, Style: yaml.DoubleQuotedStyle})
	return yaml.Marshal(&document)
}

func Resolve(raw Config) (ResolvedConfig, error) {
	if raw.Version != 1 {
		return ResolvedConfig{}, fmt.Errorf("unsupported config version %d", raw.Version)
	}
	if len(raw.Directories) == 0 {
		return ResolvedConfig{}, fmt.Errorf("directories must contain at least one entry")
	}

	defaults := raw.Defaults
	if defaults.ScanInterval == "" {
		defaults.ScanInterval = "5m"
	}
	if defaults.StableFor == "" {
		defaults.StableFor = "2m"
	}
	if defaults.MinAge == "" {
		defaults.MinAge = "10m"
	}
	if defaults.MaxWorkers == 0 {
		defaults.MaxWorkers = 1
	}
	if defaults.AuditLogDir == "" {
		defaults.AuditLogDir = "logs"
	}
	auditLogMaxBytes := int64(10 * 1024 * 1024)
	if defaults.AuditLogMaxBytes != nil {
		auditLogMaxBytes = int64(*defaults.AuditLogMaxBytes)
	}
	defaultDryRun := true
	if defaults.DryRun != nil {
		defaultDryRun = *defaults.DryRun
	}
	defaultScan, err := time.ParseDuration(defaults.ScanInterval)
	if err != nil || defaultScan <= 0 {
		return ResolvedConfig{}, fmt.Errorf("invalid defaults.scan_interval %q", defaults.ScanInterval)
	}
	defaultStable, err := time.ParseDuration(defaults.StableFor)
	if err != nil || defaultStable < 0 {
		return ResolvedConfig{}, fmt.Errorf("invalid defaults.stable_for %q", defaults.StableFor)
	}
	defaultAge, err := time.ParseDuration(defaults.MinAge)
	if err != nil || defaultAge < 0 {
		return ResolvedConfig{}, fmt.Errorf("invalid defaults.min_age %q", defaults.MinAge)
	}
	if defaults.MaxWorkers < 1 {
		return ResolvedConfig{}, fmt.Errorf("defaults.max_workers must be at least 1")
	}

	resolved := ResolvedConfig{AuditLogDir: filepath.Clean(defaults.AuditLogDir), AuditLogMaxBytes: auditLogMaxBytes}
	seen := make(map[string]bool)
	for i, item := range raw.Directories {
		if item.Name == "" {
			item.Name = fmt.Sprintf("directory-%d", i+1)
		}
		if seen[item.Name] {
			return ResolvedConfig{}, fmt.Errorf("duplicate directory name %q", item.Name)
		}
		seen[item.Name] = true
		if item.Path == "" {
			return ResolvedConfig{}, fmt.Errorf("%s.path is required", item.Name)
		}
		if item.TriggerBytes <= 0 || item.TargetBytes < 0 || item.TargetBytes >= item.TriggerBytes {
			return ResolvedConfig{}, fmt.Errorf("%s requires trigger_bytes > target_bytes >= 0", item.Name)
		}
		scan, stable, age := defaultScan, defaultStable, defaultAge
		if item.ScanInterval != "" {
			scan, err = time.ParseDuration(item.ScanInterval)
			if err != nil || scan <= 0 {
				return ResolvedConfig{}, fmt.Errorf("%s.scan_interval is invalid", item.Name)
			}
		}
		if item.StableFor != "" {
			stable, err = time.ParseDuration(item.StableFor)
			if err != nil || stable < 0 {
				return ResolvedConfig{}, fmt.Errorf("%s.stable_for is invalid", item.Name)
			}
		}
		if item.MinAge != "" {
			age, err = time.ParseDuration(item.MinAge)
			if err != nil || age < 0 {
				return ResolvedConfig{}, fmt.Errorf("%s.min_age is invalid", item.Name)
			}
		}
		workers := defaults.MaxWorkers
		if item.MaxWorkers != 0 {
			workers = item.MaxWorkers
		}
		if workers < 1 {
			return ResolvedConfig{}, fmt.Errorf("%s.max_workers must be at least 1", item.Name)
		}
		dryRun := defaultDryRun
		if item.DryRun != nil {
			dryRun = *item.DryRun
		}
		resolved.Directories = append(resolved.Directories, ResolvedDirectory{Name: item.Name, Path: filepath.Clean(item.Path), TriggerBytes: int64(item.TriggerBytes), TargetBytes: int64(item.TargetBytes), ScanInterval: scan, StableFor: stable, MinAge: age, MaxWorkers: workers, DryRun: dryRun})
	}
	return resolved, nil
}
