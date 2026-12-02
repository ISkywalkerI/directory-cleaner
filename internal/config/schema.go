package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FieldKind drives how the UI renders and validates a single setting.
type FieldKind string

const (
	KindDuration FieldKind = "duration"
	KindBytes    FieldKind = "bytes"
	KindInt      FieldKind = "int"
	KindBool     FieldKind = "bool"
	KindText     FieldKind = "text"
	KindPath     FieldKind = "path"
)

// FieldSpec describes one editable configuration key.
type FieldSpec struct {
	Key         string    `json:"key"`
	Kind        FieldKind `json:"kind"`
	Group       string    `json:"group"`
	Required    bool      `json:"required"`
	Inheritable bool      `json:"inheritable"`
	Default     string    `json:"default,omitempty"`
}

// DefaultFieldSpecs lists every key inside the defaults block.
func DefaultFieldSpecs() []FieldSpec {
	return []FieldSpec{
		{Key: "scan_interval", Kind: KindDuration, Group: "cleanup", Default: "5m"},
		{Key: "stable_for", Kind: KindDuration, Group: "cleanup", Default: "2m"},
		{Key: "min_age", Kind: KindDuration, Group: "cleanup", Default: "10m"},
		{Key: "max_workers", Kind: KindInt, Group: "cleanup", Default: "1"},
		{Key: "dry_run", Kind: KindBool, Group: "cleanup", Default: "true"},
		{Key: "audit_log_dir", Kind: KindPath, Group: "audit", Default: "logs"},
		{Key: "audit_log_max_bytes", Kind: KindBytes, Group: "audit", Default: "10MB"},
	}
}

// DirectoryFieldSpecs lists every key of a directories entry.
func DirectoryFieldSpecs() []FieldSpec {
	return []FieldSpec{
		{Key: "name", Kind: KindText, Group: "identity", Required: true},
		{Key: "path", Kind: KindPath, Group: "identity", Required: true},
		{Key: "trigger_bytes", Kind: KindBytes, Group: "capacity", Required: true},
		{Key: "target_bytes", Kind: KindBytes, Group: "capacity", Required: true},
		{Key: "scan_interval", Kind: KindDuration, Group: "cleanup", Inheritable: true},
		{Key: "stable_for", Kind: KindDuration, Group: "cleanup", Inheritable: true},
		{Key: "min_age", Kind: KindDuration, Group: "cleanup", Inheritable: true},
		{Key: "max_workers", Kind: KindInt, Group: "cleanup", Inheritable: true},
		{Key: "dry_run", Kind: KindBool, Group: "cleanup", Inheritable: true},
	}
}

// CheckValue validates a single raw value the same way the YAML loader would.
// An empty value is always accepted and means "inherit" or "use default".
func CheckValue(kind FieldKind, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	switch kind {
	case KindDuration:
		parsed, err := time.ParseDuration(value)
		if err != nil {
			return fmt.Errorf("时长格式无效，例如 30s、5m、1h")
		}
		if parsed < 0 {
			return fmt.Errorf("时长不能为负数")
		}
	case KindBytes:
		if _, err := ParseByteSize(value); err != nil {
			return fmt.Errorf("容量格式无效，例如 100MB、1.5GB")
		}
	case KindInt:
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("必须是整数")
		}
		if parsed < 1 {
			return fmt.Errorf("必须至少为 1")
		}
	case KindBool:
		if _, err := strconv.ParseBool(value); err != nil {
			return fmt.Errorf("必须是 true 或 false")
		}
	}
	return nil
}
