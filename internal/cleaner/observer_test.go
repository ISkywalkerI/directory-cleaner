package cleaner

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"dircleaner/internal/config"
)

type recordingObserver struct {
	mu        sync.Mutex
	started   int
	progress  int
	finished  int
	removals  int
	summaries []Summary
}

func (o *recordingObserver) OnScanStarted(config.ResolvedDirectory, time.Time) {
	o.mu.Lock()
	o.started++
	o.mu.Unlock()
}

func (o *recordingObserver) OnCollectProgress(config.ResolvedDirectory, int, int64, int) {
	o.mu.Lock()
	o.progress++
	o.mu.Unlock()
}

func (o *recordingObserver) OnCollectFinished(config.ResolvedDirectory, int, int64, []string) {}

func (o *recordingObserver) OnWaitingStable(config.ResolvedDirectory, int, time.Duration) {}

func (o *recordingObserver) OnFileRemoved(config.ResolvedDirectory, FileRecord, RemovalOutcome) {
	o.mu.Lock()
	o.removals++
	o.mu.Unlock()
}

func (o *recordingObserver) OnScanFinished(_ config.ResolvedDirectory, s Summary) {
	o.mu.Lock()
	o.finished++
	o.summaries = append(o.summaries, s)
	o.mu.Unlock()
}

func TestObserverReceivesScanLifecycle(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(data, 0755); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	for _, name := range []string{"a.log", "b.log"} {
		path := filepath.Join(data, name)
		if err := os.WriteFile(path, make([]byte, 4096), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	logger, err := NewLogger(filepath.Join(root, "logs"), 0)
	if err != nil {
		t.Fatal(err)
	}
	observer := &recordingObserver{}
	summary := NewScanner(logger, observer).RunOnce(context.Background(), config.ResolvedDirectory{
		Name: "data", Path: data, TriggerBytes: 1024, TargetBytes: 0, MaxWorkers: 1, DryRun: true,
	})
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	observer.mu.Lock()
	defer observer.mu.Unlock()
	if observer.started != 1 || observer.finished != 1 {
		t.Fatalf("expected one start and one finish, got %d/%d", observer.started, observer.finished)
	}
	if observer.removals == 0 {
		t.Fatal("expected per-file callbacks")
	}
	if summary.BeforeBytes != 8192 || summary.PlannedFiles != 2 || summary.PlannedBytes != 8192 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	if len(observer.summaries) != 1 || observer.summaries[0].Directory != "data" {
		t.Fatalf("unexpected finished summaries: %+v", observer.summaries)
	}
}

func TestMeasureSkipsSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "file.bin")
	if err := os.WriteFile(target, make([]byte, 100), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "link.bin")); err != nil {
		t.Skip("symlink unavailable")
	}
	usage, err := Measure(context.Background(), root)
	if err != nil {
		t.Fatalf("measure: %v", err)
	}
	if usage.Files != 1 || usage.Bytes != 100 {
		t.Fatalf("unexpected usage: %+v", usage)
	}
}

func TestCollectStopsOnCancelledContext(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	files, total, _ := collectWithContext(ctx, root, nil)
	if len(files) != 0 || total != 0 {
		t.Fatalf("expected cancelled collect to stop early, got %d files %d bytes", len(files), total)
	}
}
