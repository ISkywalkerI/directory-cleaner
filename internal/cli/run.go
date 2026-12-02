package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"dircleaner/internal/buildinfo"
	"dircleaner/internal/config"
	"dircleaner/internal/engine"
	"dircleaner/internal/event"
)

// Run executes one headless session using the parsed flags.
func Run(ctx context.Context, options Options) error {
	cfg, err := config.Load(options.Config)
	if err != nil {
		return ConfigError{Err: err}
	}
	runner, err := engine.New(cfg, &LogSink{Out: os.Stdout})
	if err != nil {
		return err
	}
	defer runner.Close()

	state := runner.State()
	fmt.Fprintf(os.Stdout, "dircleaner-cli %s  config=%s  audit_log=%s\n", buildinfo.Version, options.Config, state.AuditLog)

	mode := engine.ModeContinuous
	if options.Once {
		mode = engine.ModeOnce
	}
	if err := runner.Start(ctx, engine.StartOptions{Mode: mode, DryRun: DryRunOverride(options)}); err != nil {
		return err
	}
	runner.Wait()
	return nil
}

// LogSink prints a compact human readable trace for headless runs.
type LogSink struct {
	Out io.Writer
	mu  sync.Mutex
}

func (l *LogSink) Emit(e event.Event) {
	if l.Out == nil {
		return
	}
	switch e.Kind {
	case event.KindRunStarted:
		l.printf("== run started  mode=%s  dry_run=%t  directories=%d\n", e.Message, e.DryRun, e.Files)
	case event.KindScanStarted:
		l.printf("scan %s  %s\n", e.Directory, e.Path)
	case event.KindWaitingStable:
		l.printf("  waiting %s for %d stable candidate(s)\n", time.Duration(e.DurationMS)*time.Millisecond, e.Files)
	case event.KindFileSkipped:
		l.printf("  skip   %s  (%s)\n", e.Path, event.Sanitize(e.Reason))
	case event.KindScanFinished:
		status := "under trigger"
		if e.TotalBytes > e.TriggerBytes {
			status = "over trigger"
		}
		l.printf("  %s: %s %s / trigger %s -> %s; planned %d file(s) %s; deleted %d file(s) %s; skipped %d\n",
			e.Directory, status, config.ByteSize(e.TotalBytes).Human(), config.ByteSize(e.TriggerBytes).Human(),
			config.ByteSize(e.RemainBytes).Human(), e.PlannedFiles, config.ByteSize(e.PlannedBytes).Human(),
			e.DeletedFiles, config.ByteSize(e.DeletedBytes).Human(), e.SkippedFiles)
		if e.Error != "" {
			l.printf("  warning: %s\n", event.Sanitize(e.Error))
		}
	case event.KindEngineError:
		l.printf("  error  %s: %s\n", e.Directory, event.Sanitize(e.Error))
	case event.KindRunFinished:
		message := "== run finished"
		if e.Error != "" {
			message += " with error: " + e.Error
		}
		l.printf("%s  duration=%s\n", message, time.Duration(e.DurationMS)*time.Millisecond)
	}
}

func (l *LogSink) printf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(l.Out, format, args...)
}
