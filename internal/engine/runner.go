// Package engine orchestrates scan cycles and reports progress as events.
package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"dircleaner/internal/cleaner"
	"dircleaner/internal/config"
	"dircleaner/internal/event"
)

// Mode is the run style.
type Mode string

const (
	ModeOnce       Mode = "once"
	ModeContinuous Mode = "continuous"
)

// ErrAlreadyRunning is returned when Start is called twice.
var ErrAlreadyRunning = errors.New("a run is already in progress")

// StartOptions controls a run.
type StartOptions struct {
	Mode        Mode
	DryRun      *bool    // nil keeps the value from the configuration
	Directories []string // empty selects every configured directory
}

// DirState is the live status of one directory.
type DirState struct {
	Name         string           `json:"name"`
	Path         string           `json:"path"`
	Status       string           `json:"status"`
	Files        int              `json:"files"`
	Bytes        int64            `json:"bytes"`
	TriggerBytes int64            `json:"triggerBytes"`
	TargetBytes  int64            `json:"targetBytes"`
	DryRun       bool             `json:"dryRun"`
	LastScan     time.Time        `json:"lastScan"`
	LastError    string           `json:"lastError,omitempty"`
	LastSummary  *cleaner.Summary `json:"lastSummary,omitempty"`
}

// State is a snapshot of the engine.
type State struct {
	Running     bool                `json:"running"`
	Mode        Mode                `json:"mode,omitempty"`
	DryRun      bool                `json:"dryRun"`
	RunID       string              `json:"runId,omitempty"`
	StartedAt   time.Time           `json:"startedAt,omitempty"`
	AuditLog    string              `json:"auditLog,omitempty"`
	Directories map[string]DirState `json:"directories"`
	Order       []string            `json:"order"`
}

// Runner owns the audit logger and the scanner for one configuration.
type Runner struct {
	sink    *event.SafeSink
	logger  *cleaner.Logger
	scanner *cleaner.Scanner
	cfg     config.ResolvedConfig

	mu        sync.Mutex
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	running   bool
	mode      Mode
	runID     string
	startedAt time.Time
	dirs      map[string]DirState
	order     []string
	lastErr   error
}

// New creates a runner. The audit logger is opened immediately.
func New(cfg config.ResolvedConfig, sink event.Sink) (*Runner, error) {
	logger, err := cleaner.NewLogger(cfg.AuditLogDir, cfg.AuditLogMaxBytes)
	if err != nil {
		return nil, err
	}
	runner := &Runner{cfg: cfg, sink: event.NewSafe(sink), logger: logger}
	runner.resetStates()
	runner.scanner = cleaner.NewScanner(logger, &observer{runner: runner})
	return runner, nil
}

func (r *Runner) resetStates() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.dirs = make(map[string]DirState, len(r.cfg.Directories))
	r.order = make([]string, 0, len(r.cfg.Directories))
	for _, dir := range r.cfg.Directories {
		r.dirs[dir.Name] = DirState{
			Name: dir.Name, Path: dir.Path, Status: "idle",
			TriggerBytes: dir.TriggerBytes, TargetBytes: dir.TargetBytes, DryRun: dir.DryRun,
		}
		r.order = append(r.order, dir.Name)
	}
}

// State returns a consistent snapshot.
func (r *Runner) State() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	state := State{
		Running:     r.running,
		Mode:        r.mode,
		RunID:       r.runID,
		StartedAt:   r.startedAt,
		AuditLog:    r.logger.Path(),
		Directories: make(map[string]DirState, len(r.dirs)),
		Order:       append([]string(nil), r.order...),
	}
	for name, dir := range r.dirs {
		state.Directories[name] = dir
	}
	state.DryRun = true
	for _, dir := range r.cfg.Directories {
		if !dir.DryRun {
			state.DryRun = false
			break
		}
	}
	return state
}

// Start launches a run in the background and returns immediately.
func (r *Runner) Start(ctx context.Context, options StartOptions) error {
	mode := options.Mode
	if mode == "" {
		mode = ModeContinuous
	}
	dirs := r.effectiveDirectories(options)

	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return ErrAlreadyRunning
	}
	if len(dirs) == 0 {
		r.mu.Unlock()
		return fmt.Errorf("no directories selected")
	}
	runCtx, cancel := context.WithCancel(ctx)
	r.cancel = cancel
	r.running = true
	r.mode = mode
	r.startedAt = time.Now()
	r.runID = r.startedAt.Format("20060102-150405")
	r.lastErr = nil
	for _, dir := range dirs {
		state := r.dirs[dir.Name]
		state.Status = "pending"
		state.DryRun = dir.DryRun
		state.LastError = ""
		r.dirs[dir.Name] = state
	}
	runID := r.runID
	r.mu.Unlock()

	dryRun := true
	if len(dirs) > 0 {
		dryRun = dirs[0].DryRun
	}
	r.sink.Emit(event.Event{Kind: event.KindRunStarted, RunID: runID, DryRun: dryRun, Files: len(dirs), Message: string(mode)})

	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		if mode == ModeOnce {
			for _, dir := range dirs {
				if runCtx.Err() != nil {
					break
				}
				r.scanner.RunOnce(runCtx, dir)
			}
		} else {
			var group sync.WaitGroup
			for _, dir := range dirs {
				group.Add(1)
				go func(dir config.ResolvedDirectory) {
					defer group.Done()
					r.scanner.Run(runCtx, dir)
				}(dir)
			}
			group.Wait()
		}
		r.finishRun(runID)
		cancel()
	}()
	return nil
}

func (r *Runner) finishRun(runID string) {
	r.mu.Lock()
	running := r.running
	r.running = false
	r.cancel = nil
	lastErr := r.lastErr
	started := r.startedAt
	r.mu.Unlock()
	if !running {
		return
	}
	message := ""
	if lastErr != nil {
		message = lastErr.Error()
	}
	r.sink.Emit(event.Event{Kind: event.KindRunFinished, RunID: runID, DurationMS: time.Since(started).Milliseconds(), Error: message})
}

// Stop cancels the current run and waits for goroutines to drain.
func (r *Runner) Stop(timeout time.Duration) error {
	r.mu.Lock()
	cancel := r.cancel
	r.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	select {
	case <-done:
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("等待扫描停止超时")
	}
}

// Wait blocks until the current run finishes.
func (r *Runner) Wait() { r.wg.Wait() }

// ScanOnce runs a single serial scan and returns the summaries.
func (r *Runner) ScanOnce(ctx context.Context, options StartOptions) ([]cleaner.Summary, error) {
	options.Mode = ModeOnce
	dirs := r.effectiveDirectories(options)
	if len(dirs) == 0 {
		return nil, fmt.Errorf("no directories selected")
	}
	summaries := make([]cleaner.Summary, 0, len(dirs))
	for _, dir := range dirs {
		if ctx.Err() != nil {
			return summaries, ctx.Err()
		}
		summaries = append(summaries, r.scanner.RunOnce(ctx, dir))
	}
	return summaries, nil
}

func (r *Runner) effectiveDirectories(options StartOptions) []config.ResolvedDirectory {
	selected := make(map[string]bool, len(options.Directories))
	for _, name := range options.Directories {
		selected[name] = true
	}
	result := make([]config.ResolvedDirectory, 0, len(r.cfg.Directories))
	for _, dir := range r.cfg.Directories {
		if len(selected) > 0 && !selected[dir.Name] {
			continue
		}
		if options.DryRun != nil {
			dir.DryRun = *options.DryRun
		}
		result = append(result, dir)
	}
	return result
}

// Close stops the run and flushes the audit log.
func (r *Runner) Close() error {
	_ = r.Stop(10 * time.Second)
	return r.logger.Close()
}

func (r *Runner) updateDir(name string, update func(*DirState)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if state, ok := r.dirs[name]; ok {
		update(&state)
		r.dirs[name] = state
	}
}

func (r *Runner) setError(name string, err error) {
	if err == nil {
		return
	}
	r.mu.Lock()
	r.lastErr = err
	r.mu.Unlock()
	r.updateDir(name, func(state *DirState) {
		state.LastError = err.Error()
		state.Status = "error"
	})
}
