package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"directory-cleaner/internal/config"
)

func TestRunOnceFlushesAuditAndHonorsOverride(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	audit := filepath.Join(root, "logs")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"old", "middle", "new"} {
		if err := os.WriteFile(filepath.Join(data, name), []byte("1234"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.ResolvedConfig{
		AuditLogDir:      audit,
		AuditLogMaxBytes: 1024 * 1024,
		Directories: []config.ResolvedDirectory{{
			Name: "data", Path: data, TriggerBytes: 10, TargetBytes: 4,
			ScanInterval: time.Second, MaxWorkers: 1, DryRun: false,
		}},
	}
	preview := true
	if err := Run(context.Background(), cfg, true, &preview); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(data); err != nil || len(entries) != 3 {
		t.Fatalf("preview changed data: entries=%d err=%v", len(entries), err)
	}
	logs, err := filepath.Glob(filepath.Join(audit, "*.jsonl"))
	if err != nil || len(logs) != 1 {
		t.Fatalf("audit logs=%v err=%v", logs, err)
	}
	file, err := os.Open(logs[0])
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var event struct {
		Action string `json:"action"`
		DryRun bool   `json:"dry_run"`
	}
	if err := json.NewDecoder(file).Decode(&event); err != nil {
		t.Fatal(err)
	}
	if event.Action != "delete" || !event.DryRun {
		t.Fatalf("override not reflected in flushed audit: %+v", event)
	}
}
