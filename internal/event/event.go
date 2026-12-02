// Package event defines the progress vocabulary shared by the engine, the CLI
// logger and the desktop frontend.
package event

import (
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Kind identifies what happened.
type Kind string

const (
	KindRunStarted    Kind = "run_started"
	KindRunFinished   Kind = "run_finished"
	KindScanStarted   Kind = "scan_started"
	KindCollectTick   Kind = "collect_progress"
	KindWaitingStable Kind = "waiting_stability"
	KindFilePlanned   Kind = "file_planned"
	KindFileDeleted   Kind = "file_deleted"
	KindFileSkipped   Kind = "file_skipped"
	KindScanFinished  Kind = "scan_finished"
	KindUsageProgress Kind = "usage_progress"
	KindEngineError   Kind = "error"
)

// Event is a single progress record. It intentionally mirrors the audit log
// fields so the UI can show the same numbers without re-reading JSONL.
type Event struct {
	Seq          uint64    `json:"seq"`
	Time         time.Time `json:"time"`
	Kind         Kind      `json:"kind"`
	RunID        string    `json:"runId,omitempty"`
	Directory    string    `json:"directory,omitempty"`
	Path         string    `json:"path,omitempty"`
	DryRun       bool      `json:"dryRun"`
	Files        int       `json:"files,omitempty"`
	Bytes        int64     `json:"bytes,omitempty"`
	TotalBytes   int64     `json:"totalBytes,omitempty"`
	TriggerBytes int64     `json:"triggerBytes,omitempty"`
	TargetBytes  int64     `json:"targetBytes,omitempty"`
	PlannedFiles int       `json:"plannedFiles,omitempty"`
	PlannedBytes int64     `json:"plannedBytes,omitempty"`
	DeletedFiles int       `json:"deletedFiles,omitempty"`
	DeletedBytes int64     `json:"deletedBytes,omitempty"`
	SkippedFiles int       `json:"skippedFiles,omitempty"`
	RemainBytes  int64     `json:"remainBytes,omitempty"`
	DurationMS   int64     `json:"durationMs,omitempty"`
	Reason       string    `json:"reason,omitempty"`
	Error        string    `json:"error,omitempty"`
	Message      string    `json:"message,omitempty"`
}

// Sink consumes events.
type Sink interface {
	Emit(Event)
}

// SinkFunc adapts a function to Sink.
type SinkFunc func(Event)

func (f SinkFunc) Emit(e Event) { f(e) }

// Nop discards every event.
type Nop struct{}

func (Nop) Emit(Event) {}

// Multi fans out to several sinks.
func Multi(sinks ...Sink) Sink {
	return SinkFunc(func(e Event) {
		for _, sink := range sinks {
			if sink != nil {
				sink.Emit(e)
			}
		}
	})
}

// SafeSink serializes emission and assigns monotonically increasing sequence
// numbers. Continuous mode scans directories in parallel, so every sink used by
// the engine must be wrapped in one.
type SafeSink struct {
	mu    sync.Mutex
	seq   atomic.Uint64
	inner Sink
}

func NewSafe(inner Sink) *SafeSink {
	if inner == nil {
		inner = Nop{}
	}
	return &SafeSink{inner: inner}
}

func (s *SafeSink) Emit(e Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.Seq == 0 {
		e.Seq = s.seq.Add(1)
	}
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	s.inner.Emit(e)
}

// Sanitize trims control characters so a message can be logged safely.
func Sanitize(text string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, text)
}
