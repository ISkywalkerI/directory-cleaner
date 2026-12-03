package config

import (
	"strings"
	"testing"
)

const testDocYAML = `version: 1

defaults:
  # 扫描周期
  scan_interval: 5m
  stable_for: 2m
  min_age: 10m
  max_workers: 1
  dry_run: true
  audit_log_dir: logs
  audit_log_max_bytes: 10MB

directories:
  # 主数据目录
  - name: data
    path: C:/data
    trigger_bytes: 100GB
    target_bytes: 80GB

  - name: cache
    path: C:/cache
    trigger_bytes: 10GB
    target_bytes: 5GB
    min_age: 1h
custom_key: keep-me
`

func newTestDoc(t *testing.T) *Doc {
	t.Helper()
	doc, err := ParseDoc("config.yaml", []byte(testDocYAML))
	if err != nil {
		t.Fatalf("parse doc: %v", err)
	}
	return doc
}

func TestDocApplyPreservesCommentsAndUnknownKeys(t *testing.T) {
	doc := newTestDoc(t)
	if err := doc.Apply([]Edit{
		{Path: "defaults.min_age", Value: "30m"},
		{Path: "directories[data].trigger_bytes", Value: "150GB"},
	}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	data, err := doc.Bytes()
	if err != nil {
		t.Fatalf("bytes: %v", err)
	}
	text := string(data)
	for _, want := range []string{"# 扫描周期", "# 主数据目录", "custom_key: keep-me", "min_age: 30m", "trigger_bytes: 150GB"} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected %q in output:\n%s", want, text)
		}
	}
	if _, err := doc.Resolved(); err != nil {
		t.Fatalf("edited document should validate: %v", err)
	}
}

func TestDocApplyEmptyValueRemovesKey(t *testing.T) {
	doc := newTestDoc(t)
	if err := doc.Apply([]Edit{{Path: "directories[cache].min_age", Value: ""}}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	raw, err := doc.Config()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if raw.Directories[1].MinAge != "" {
		t.Fatalf("expected min_age to be removed, got %q", raw.Directories[1].MinAge)
	}
	text := string(mustBytes(t, doc))
	if strings.Contains(text, "min_age: 1h") {
		t.Fatalf("min_age should be gone:\n%s", text)
	}
}

func TestDocAddRemoveAndRenameDirectory(t *testing.T) {
	doc := newTestDoc(t)
	name, err := doc.AddDirectory(Directory{Path: "D:/tmp", TriggerBytes: ByteSize(5 * byteGB), TargetBytes: ByteSize(byteGB)})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if name != "directory-3" {
		t.Fatalf("unexpected generated name %q", name)
	}
	if err := doc.Apply([]Edit{{Path: "directories[directory-3].scan_interval", Value: "30s"}}); err != nil {
		t.Fatalf("apply on new entry: %v", err)
	}
	if err := doc.RenameDirectory("directory-3", "temp"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	raw, err := doc.Config()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if len(raw.Directories) != 3 || raw.Directories[2].Name != "temp" {
		t.Fatalf("unexpected directories: %+v", raw.Directories)
	}
	if err := doc.RemoveDirectory("temp"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	raw, err = doc.Config()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if len(raw.Directories) != 2 {
		t.Fatalf("expected 2 directories, got %d", len(raw.Directories))
	}
}

func TestDocApplyRejectsUnknownPaths(t *testing.T) {
	doc := newTestDoc(t)
	for _, path := range []string{"defaults.unknown", "directories[missing].path", "other.key", "defaults"} {
		if err := doc.Apply([]Edit{{Path: path, Value: "x"}}); err == nil {
			t.Fatalf("expected %q to be rejected", path)
		}
	}
}

func TestDocSetOrDeleteCreatesMissingDefaults(t *testing.T) {
	doc, err := ParseDoc("config.yaml", []byte("version: 1\ndirectories:\n  - name: data\n    path: C:/data\n    trigger_bytes: 10GB\n    target_bytes: 5GB\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := doc.Apply([]Edit{{Path: "defaults.min_age", Value: "5m"}}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	raw, err := doc.Config()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if raw.Defaults.MinAge != "5m" {
		t.Fatalf("expected defaults mapping to be created, got %+v", raw.Defaults)
	}
}

func TestDocApplySupportsNamesWithSpaces(t *testing.T) {
	doc, err := ParseDoc("config.yaml", []byte("version: 1\ndirectories:\n  - name: Directory Cleaner logs\n    path: logs\n    trigger_bytes: 100MB\n    target_bytes: 50MB\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := doc.Apply([]Edit{{Path: "directories[Directory Cleaner logs].trigger_bytes", Value: "200MB"}}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	data := mustBytes(t, doc)
	if !strings.Contains(string(data), "trigger_bytes: 200MB") {
		t.Fatalf("edit not applied:\n%s", data)
	}
	if _, err := doc.Resolved(); err != nil {
		t.Fatalf("resolved: %v", err)
	}
}

func mustBytes(t *testing.T, doc *Doc) []byte {
	t.Helper()
	data, err := doc.Bytes()
	if err != nil {
		t.Fatalf("bytes: %v", err)
	}
	return data
}
