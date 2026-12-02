package engine

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"dircleaner/internal/config"
	"dircleaner/internal/event"
)

func testConfig(t *testing.T, dirs ...config.ResolvedDirectory) config.ResolvedConfig {
	t.Helper()
	return config.ResolvedConfig{
		Directories:      dirs,
		AuditLogDir:      filepath.Join(t.TempDir(), "logs"),
		AuditLogMaxBytes: 0,
	}
}

func writeFixture(t *testing.T, root, name string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.WriteFile(path, make([]byte, 4096), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	return path
}

type collector struct {
	mu     sync.Mutex
	events []event.Event
}

func (c *collector) Emit(e event.Event) {
	c.mu.Lock()
	c.events = append(c.events, e)
	c.mu.Unlock()
}

func (c *collector) kinds() []event.Kind {
	c.mu.Lock()
	defer c.mu.Unlock()
	kinds := make([]event.Kind, len(c.events))
	for i, e := range c.events {
		kinds[i] = e.Kind
	}
	return kinds
}

func (c *collector) last(kind event.Kind) (event.Event, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := len(c.events) - 1; i >= 0; i-- {
		if c.events[i].Kind == kind {
			return c.events[i], true
		}
	}
	return event.Event{}, false
}

func TestRunnerOnceEmitsOrderedEvents(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(data, 0755); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, data, "a.log")
	cfg := testConfig(t, config.ResolvedDirectory{
		Name: "data", Path: data, TriggerBytes: 1, TargetBytes: 0,
		ScanInterval: time.Hour, MaxWorkers: 1, DryRun: true,
	})
	sink := &collector{}
	runner, err := New(cfg, sink)
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	if err := runner.Start(context.Background(), StartOptions{Mode: ModeOnce}); err != nil {
		t.Fatal(err)
	}
	runner.Wait()

	kinds := sink.kinds()
	if len(kinds) < 5 {
		t.Fatalf("expected several events, got %v", kinds)
	}
	if kinds[0] != event.KindRunStarted {
		t.Fatalf("first event should be run_started, got %v", kinds[0])
	}
	if kinds[len(kinds)-1] != event.KindRunFinished {
		t.Fatalf("last event should be run_finished, got %v", kinds)
	}
	if _, ok := sink.last(event.KindScanFinished); !ok {
		t.Fatalf("missing scan_finished in %v", kinds)
	}
	if _, ok := sink.last(event.KindFilePlanned); !ok {
		t.Fatalf("expected planned file event in %v", kinds)
	}

	sink.mu.Lock()
	previous := uint64(0)
	for _, e := range sink.events {
		if e.Seq <= previous {
			t.Fatalf("sequence numbers must increase, got %d after %d", e.Seq, previous)
		}
		previous = e.Seq
	}
	sink.mu.Unlock()

	state := runner.State()
	if state.Running {
		t.Fatal("runner should be idle after a once run")
	}
	if dir := state.Directories["data"]; dir.Status != "done" || dir.LastSummary == nil {
		t.Fatalf("unexpected directory state: %+v", dir)
	}
}

func TestRunnerContinuousStopsCleanly(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(data, 0755); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, data, "a.log")
	cfg := testConfig(t, config.ResolvedDirectory{
		Name: "data", Path: data, TriggerBytes: 1, TargetBytes: 0,
		ScanInterval: time.Hour, MaxWorkers: 1, DryRun: true,
	})
	sink := &collector{}
	runner, err := New(cfg, sink)
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	if err := runner.Start(context.Background(), StartOptions{Mode: ModeContinuous}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if !runner.State().Running {
		t.Fatal("expected continuous run to be active")
	}
	if err := runner.Stop(5 * time.Second); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if runner.State().Running {
		t.Fatal("expected runner to stop")
	}
	if _, ok := sink.last(event.KindRunFinished); !ok {
		t.Fatal("expected run_finished event")
	}
}

func TestRunnerDryRunOverride(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(data, 0755); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, data, "a.log")
	cfg := testConfig(t, config.ResolvedDirectory{
		Name: "data", Path: data, TriggerBytes: 1, TargetBytes: 0,
		ScanInterval: time.Hour, MaxWorkers: 1, DryRun: false,
	})
	runner, err := New(cfg, event.Nop{})
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	override := true
	if err := runner.Start(context.Background(), StartOptions{Mode: ModeOnce, DryRun: &override}); err != nil {
		t.Fatal(err)
	}
	runner.Wait()
	summary := runner.State().Directories["data"].LastSummary
	if summary == nil || !summary.DryRun {
		t.Fatalf("expected dry-run override, got %+v", summary)
	}
	if _, err := os.Stat(filepath.Join(data, "a.log")); err != nil {
		t.Fatalf("dry-run must not delete files: %v", err)
	}
}

func TestRunnerRejectsConcurrentStart(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(data, 0755); err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(t, config.ResolvedDirectory{
		Name: "data", Path: data, TriggerBytes: 1, TargetBytes: 0,
		ScanInterval: time.Hour, MaxWorkers: 1, DryRun: true,
	})
	runner, err := New(cfg, event.Nop{})
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	if err := runner.Start(context.Background(), StartOptions{Mode: ModeContinuous}); err != nil {
		t.Fatal(err)
	}
	if err := runner.Start(context.Background(), StartOptions{Mode: ModeOnce}); err != ErrAlreadyRunning {
		t.Fatalf("expected ErrAlreadyRunning, got %v", err)
	}
	if err := runner.Stop(5 * time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestSafeSinkAssignsUniqueSequence(t *testing.T) {
	var mu sync.Mutex
	seen := make(map[uint64]bool)
	sink := event.NewSafe(event.SinkFunc(func(e event.Event) {
		mu.Lock()
		defer mu.Unlock()
		if seen[e.Seq] {
			t.Fatalf("duplicate sequence %d", e.Seq)
		}
		seen[e.Seq] = true
	}))
	var group sync.WaitGroup
	for i := 0; i < 50; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			sink.Emit(event.Event{Kind: event.KindCollectTick})
		}()
	}
	group.Wait()
	if len(seen) != 50 {
		t.Fatalf("expected 50 events, got %d", len(seen))
	}
}
