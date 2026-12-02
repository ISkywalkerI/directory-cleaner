package engine

import (
	"time"

	"dircleaner/internal/cleaner"
	"dircleaner/internal/config"
	"dircleaner/internal/event"
)

// observer translates cleaner callbacks into engine state updates plus events.
type observer struct {
	runner *Runner
}

func (o *observer) OnScanStarted(dir config.ResolvedDirectory, at time.Time) {
	o.runner.updateDir(dir.Name, func(state *DirState) {
		state.Status = "scanning"
		state.Files = 0
		state.Bytes = 0
		state.LastScan = at
		state.DryRun = dir.DryRun
	})
	o.runner.sink.Emit(event.Event{
		Kind: event.KindScanStarted, Directory: dir.Name, Path: dir.Path,
		DryRun: dir.DryRun, TriggerBytes: dir.TriggerBytes, TargetBytes: dir.TargetBytes, Time: at,
	})
}

func (o *observer) OnCollectProgress(dir config.ResolvedDirectory, files int, bytes int64, failures int) {
	o.runner.updateDir(dir.Name, func(state *DirState) {
		state.Files = files
		state.Bytes = bytes
		state.Status = "scanning"
	})
	o.runner.sink.Emit(event.Event{
		Kind: event.KindCollectTick, Directory: dir.Name, Path: dir.Path,
		DryRun: dir.DryRun, Files: files, Bytes: bytes, SkippedFiles: failures,
	})
}

func (o *observer) OnCollectFinished(dir config.ResolvedDirectory, files int, bytes int64, failures []string) {
	o.runner.updateDir(dir.Name, func(state *DirState) {
		state.Files = files
		state.Bytes = bytes
		if len(failures) > 0 {
			state.LastError = failures[0]
		}
	})
}

func (o *observer) OnWaitingStable(dir config.ResolvedDirectory, candidates int, wait time.Duration) {
	o.runner.updateDir(dir.Name, func(state *DirState) {
		state.Status = "waiting"
	})
	o.runner.sink.Emit(event.Event{
		Kind: event.KindWaitingStable, Directory: dir.Name, Path: dir.Path,
		DryRun: dir.DryRun, Files: candidates, DurationMS: wait.Milliseconds(),
	})
}

func (o *observer) OnFileRemoved(dir config.ResolvedDirectory, file cleaner.FileRecord, out cleaner.RemovalOutcome) {
	kind := event.KindFilePlanned
	reason := ""
	switch {
	case out.Err != nil:
		kind = event.KindFileSkipped
		reason = out.Err.Error()
	case out.Deleted && !out.DryRun:
		kind = event.KindFileDeleted
	}
	if kind != event.KindFileSkipped {
		o.runner.updateDir(dir.Name, func(state *DirState) {
			state.Status = "deleting"
		})
	}
	o.runner.sink.Emit(event.Event{
		Kind: kind, Directory: dir.Name, Path: file.Path, DryRun: dir.DryRun,
		Bytes: file.Size, Reason: reason,
	})
}

func (o *observer) OnScanFinished(dir config.ResolvedDirectory, summary cleaner.Summary) {
	o.runner.updateDir(dir.Name, func(state *DirState) {
		state.Status = "done"
		state.Files = summary.Files
		state.Bytes = summary.BeforeBytes
		state.LastScan = summary.StartedAt
		state.LastSummary = &summary
		if len(summary.Failures) > 0 && state.LastError == "" {
			state.LastError = summary.Failures[0]
		}
	})
	o.runner.sink.Emit(event.Event{
		Kind: event.KindScanFinished, Directory: dir.Name, Path: dir.Path, DryRun: summary.DryRun,
		Files: summary.Files, TotalBytes: summary.BeforeBytes, TriggerBytes: summary.TriggerBytes,
		TargetBytes: summary.TargetBytes, PlannedFiles: summary.PlannedFiles, PlannedBytes: summary.PlannedBytes,
		DeletedFiles: summary.DeletedFiles, DeletedBytes: summary.DeletedBytes,
		SkippedFiles: summary.SkippedFiles, RemainBytes: summary.AfterBytes,
		DurationMS: summary.DurationMS, Error: firstFailure(summary.Failures),
	})
}

func firstFailure(failures []string) string {
	if len(failures) == 0 {
		return ""
	}
	return failures[0]
}
