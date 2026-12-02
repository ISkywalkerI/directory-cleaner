package auditlog

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadKeepsValidRecordsAndReportsMalformedLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "audit.jsonl")
	data := "{\"time\":\"2026-01-01T00:00:00Z\",\"directory\":\"data\",\"action\":\"summary\",\"dry_run\":true}\nnot json\n"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	records, failures := Read(dir)
	if len(records) != 1 || records[0].Directory != "data" || records[0].Action != "summary" || !records[0].DryRun || len(failures) != 1 {
		t.Fatalf("records=%+v failures=%v", records, failures)
	}
	if records[0].Raw == "" || records[0].Source != path {
		t.Fatalf("raw event missing: %+v", records[0])
	}
}

func TestFilterUsesDirectoryActionAndInclusiveTimeBounds(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	records := []Record{
		{Time: from.Add(-time.Second), Directory: "data", Action: "summary"},
		{Time: from, Directory: "data", Action: "summary"},
		{Time: from.Add(time.Second), Directory: "logs", Action: "scan"},
	}
	filtered := Filter(records, "DATA", from, from)
	if len(filtered) != 1 || filtered[0].Directory != "data" {
		t.Fatalf("unexpected filtered events: %+v", filtered)
	}
}
