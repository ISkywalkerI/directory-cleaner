package cleaner

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"dircleaner/internal/config"
)

type FileRecord struct {
	Path    string    `json:"path"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

type AuditEvent struct {
	Time         time.Time   `json:"time"`
	Directory    string      `json:"directory"`
	Path         string      `json:"path"`
	DryRun       bool        `json:"dry_run"`
	BeforeBytes  int64       `json:"before_bytes"`
	AfterBytes   int64       `json:"after_bytes"`
	DeletedBytes int64       `json:"deleted_bytes"`
	DeletedFiles int         `json:"deleted_files"`
	SkippedFiles int         `json:"skipped_files"`
	Failures     []string    `json:"failures,omitempty"`
	Action       string      `json:"action"`
	File         *FileRecord `json:"file,omitempty"`
	Reason       string      `json:"reason,omitempty"`
	CurrentBytes *int64      `json:"current_bytes,omitempty"`
	PlannedFiles *int        `json:"planned_files,omitempty"`
	PlannedBytes *int64      `json:"planned_bytes,omitempty"`
	PlannedFrom  *time.Time  `json:"planned_mod_time_from,omitempty"`
	PlannedTo    *time.Time  `json:"planned_mod_time_to,omitempty"`
	DeletedFrom  *time.Time  `json:"deleted_mod_time_from,omitempty"`
	DeletedTo    *time.Time  `json:"deleted_mod_time_to,omitempty"`
}

// Summary describes the outcome of a single scan cycle for one directory.
type Summary struct {
	Directory    string        `json:"directory"`
	Path         string        `json:"path"`
	DryRun       bool          `json:"dryRun"`
	TriggerBytes int64         `json:"triggerBytes"`
	TargetBytes  int64         `json:"targetBytes"`
	Files        int           `json:"files"`
	BeforeBytes  int64         `json:"beforeBytes"`
	AfterBytes   int64         `json:"afterBytes"`
	PlannedFiles int           `json:"plannedFiles"`
	PlannedBytes int64         `json:"plannedBytes"`
	DeletedFiles int           `json:"deletedFiles"`
	DeletedBytes int64         `json:"deletedBytes"`
	SkippedFiles int           `json:"skippedFiles"`
	Failures     []string      `json:"failures,omitempty"`
	StartedAt    time.Time     `json:"startedAt"`
	Duration     time.Duration `json:"-"`
	DurationMS   int64         `json:"durationMs"`
}

// RemovalOutcome reports what happened to a single candidate file.
type RemovalOutcome struct {
	Validated bool
	Deleted   bool
	DryRun    bool
	Err       error
}

// Observer receives progress callbacks from a scan cycle. Implementations must
// be safe for concurrent use: continuous mode scans directories in parallel.
type Observer interface {
	OnScanStarted(dir config.ResolvedDirectory, at time.Time)
	OnCollectProgress(dir config.ResolvedDirectory, files int, bytes int64, failures int)
	OnCollectFinished(dir config.ResolvedDirectory, files int, bytes int64, failures []string)
	OnWaitingStable(dir config.ResolvedDirectory, candidates int, wait time.Duration)
	OnFileRemoved(dir config.ResolvedDirectory, file FileRecord, out RemovalOutcome)
	OnScanFinished(dir config.ResolvedDirectory, s Summary)
}

// NopObserver ignores every callback.
type NopObserver struct{}

func (NopObserver) OnScanStarted(config.ResolvedDirectory, time.Time) {}

func (NopObserver) OnCollectProgress(config.ResolvedDirectory, int, int64, int) {}

func (NopObserver) OnCollectFinished(config.ResolvedDirectory, int, int64, []string) {}

func (NopObserver) OnWaitingStable(config.ResolvedDirectory, int, time.Duration) {}

func (NopObserver) OnFileRemoved(config.ResolvedDirectory, FileRecord, RemovalOutcome) {}

func (NopObserver) OnScanFinished(config.ResolvedDirectory, Summary) {}

type fileCandidate struct{ FileRecord }
type stabilityResult struct {
	ready  bool
	reason string
}
type removalResult struct {
	validated bool
	deleted   bool
}

type Scanner struct {
	logger          *Logger
	observer        Observer
	removeCandidate func(string, int64, time.Time, bool) (removalResult, error)
}

// NewScanner builds a scanner. The observer argument is optional.
func NewScanner(logger *Logger, observers ...Observer) *Scanner {
	observer := Observer(NopObserver{})
	if len(observers) > 0 && observers[0] != nil {
		observer = observers[0]
	}
	return &Scanner{logger: logger, observer: observer, removeCandidate: remove}
}

func (s *Scanner) Run(ctx context.Context, dir config.ResolvedDirectory) {
	ticker := time.NewTicker(dir.ScanInterval)
	defer ticker.Stop()
	s.scan(ctx, dir)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.scan(ctx, dir)
		}
	}
}

func (s *Scanner) RunOnce(ctx context.Context, dir config.ResolvedDirectory) Summary {
	return s.scan(ctx, dir)
}

func (s *Scanner) scan(ctx context.Context, dir config.ResolvedDirectory) Summary {
	start := time.Now()
	s.observer.OnScanStarted(dir, start)
	candidates, total, failures := collectWithContext(ctx, dir.Path, func(files int, bytes int64) {
		s.observer.OnCollectProgress(dir, files, bytes, 0)
	})
	if ctx.Err() != nil && !hasFailure(failures, "cancelled") {
		failures = append(failures, "cancelled")
	}
	s.observer.OnCollectFinished(dir, len(candidates), total, failures)
	summary := Summary{
		Directory:    dir.Name,
		Path:         dir.Path,
		DryRun:       dir.DryRun,
		TriggerBytes: dir.TriggerBytes,
		TargetBytes:  dir.TargetBytes,
		Files:        len(candidates),
		BeforeBytes:  total,
		AfterBytes:   total,
		Failures:     failures,
		StartedAt:    start,
	}
	event := AuditEvent{Time: start, Directory: dir.Name, Path: dir.Path, DryRun: dir.DryRun, BeforeBytes: total, AfterBytes: total, Failures: failures, Action: "scan"}
	finish := func() Summary {
		summary.Duration = time.Since(start)
		summary.DurationMS = summary.Duration.Milliseconds()
		s.observer.OnScanFinished(dir, summary)
		return summary
	}
	if total <= dir.TriggerBytes {
		_ = s.logger.Write(event)
		return finish()
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].ModTime.Before(candidates[j].ModTime) })
	stability := checkStabilityWith(ctx, candidates, dir, s.observer)
	remaining := total
	plannedFiles := 0
	var plannedBytes int64
	var plannedFrom, plannedTo *time.Time
	var deletedFrom, deletedTo *time.Time
	for index, candidate := range candidates {
		if remaining <= dir.TargetBytes {
			break
		}
		if ctx.Err() != nil {
			event.Failures = append(event.Failures, "cancelled")
			break
		}
		ready, reason := stability[index].ready, stability[index].reason
		if !ready {
			event.SkippedFiles++
			summary.SkippedFiles++
			event.Failures = append(event.Failures, candidate.Path+": "+reason)
			s.observer.OnFileRemoved(dir, candidate.FileRecord, RemovalOutcome{DryRun: dir.DryRun, Err: fmt.Errorf("%s", reason)})
			continue
		}
		result, err := s.removeCandidate(candidate.Path, candidate.Size, candidate.ModTime, dir.DryRun)
		s.observer.OnFileRemoved(dir, candidate.FileRecord, RemovalOutcome{Validated: result.validated, Deleted: result.deleted, DryRun: dir.DryRun, Err: err})
		if result.validated {
			plannedFiles++
			plannedBytes += candidate.Size
			if plannedFrom == nil || candidate.ModTime.Before(*plannedFrom) {
				modTime := candidate.ModTime
				plannedFrom = &modTime
			}
			if plannedTo == nil || candidate.ModTime.After(*plannedTo) {
				modTime := candidate.ModTime
				plannedTo = &modTime
			}
		}
		if err != nil {
			event.Failures = append(event.Failures, candidate.Path+": "+err.Error())
			continue
		}
		if !dir.DryRun {
			if deletedFrom == nil || candidate.ModTime.Before(*deletedFrom) {
				modTime := candidate.ModTime
				deletedFrom = &modTime
			}
			if deletedTo == nil || candidate.ModTime.After(*deletedTo) {
				modTime := candidate.ModTime
				deletedTo = &modTime
			}
		}
		fileEvent := event
		fileEvent.Action = "delete"
		fileEvent.File = &candidate.FileRecord
		remaining -= candidate.Size
		if dir.DryRun {
			fileEvent.Reason = "dry_run"
		} else {
			event.DeletedBytes += candidate.Size
			event.DeletedFiles++
		}
		if result.deleted || dir.DryRun {
			_ = s.logger.Write(fileEvent)
		}
	}
	if !dir.DryRun {
		event.AfterBytes = remaining
	}
	event.CurrentBytes = &total
	event.PlannedFiles = &plannedFiles
	event.PlannedBytes = &plannedBytes
	event.PlannedFrom = plannedFrom
	event.PlannedTo = plannedTo
	event.DeletedFrom = deletedFrom
	event.DeletedTo = deletedTo
	event.Action = "summary"
	_ = s.logger.Write(event)

	summary.AfterBytes = event.AfterBytes
	summary.PlannedFiles = plannedFiles
	summary.PlannedBytes = plannedBytes
	summary.DeletedFiles = event.DeletedFiles
	summary.DeletedBytes = event.DeletedBytes
	return finish()
}

func checkStabilityWith(ctx context.Context, candidates []fileCandidate, dir config.ResolvedDirectory, observer Observer) []stabilityResult {
	results := make([]stabilityResult, len(candidates))
	eligible := make([]int, 0, len(candidates))
	var eligibleMu sync.Mutex
	unsubmitted := runIndexed(ctx, len(candidates), dir.MaxWorkers, func(index int) {
		if ctx.Err() != nil {
			results[index] = stabilityResult{reason: "cancelled"}
			return
		}
		candidate := candidates[index]
		if time.Since(candidate.ModTime) < dir.MinAge {
			results[index] = stabilityResult{reason: "too_young"}
			return
		}
		if err := checkPlatformAccess(candidate.Path); err != nil {
			results[index] = stabilityResult{reason: "locked_or_inaccessible: " + err.Error()}
			return
		}
		eligibleMu.Lock()
		eligible = append(eligible, index)
		eligibleMu.Unlock()
	})
	for index := unsubmitted; index < len(candidates); index++ {
		results[index] = stabilityResult{reason: "cancelled"}
	}
	if ctx.Err() != nil || len(eligible) == 0 {
		return results
	}
	if dir.StableFor > 0 {
		observer.OnWaitingStable(dir, len(eligible), dir.StableFor)
		timer := time.NewTimer(dir.StableFor)
		select {
		case <-timer.C:
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			for _, index := range eligible {
				results[index] = stabilityResult{reason: "cancelled"}
			}
			return results
		}
	}

	unsubmitted = runIndexed(ctx, len(eligible), dir.MaxWorkers, func(position int) {
		index := eligible[position]
		if ctx.Err() != nil {
			results[index] = stabilityResult{reason: "cancelled"}
			return
		}
		candidate := candidates[index]
		ready, reason := verifyStable(ctx, candidate.Path, candidate.Size, candidate.ModTime)
		results[index] = stabilityResult{ready: ready, reason: reason}
	})
	for _, index := range eligible[unsubmitted:] {
		results[index] = stabilityResult{reason: "cancelled"}
	}
	return results
}

func checkStability(ctx context.Context, candidates []fileCandidate, dir config.ResolvedDirectory) []stabilityResult {
	return checkStabilityWith(ctx, candidates, dir, NopObserver{})
}

func runIndexed(ctx context.Context, count, maxWorkers int, fn func(int)) int {
	if count == 0 {
		return 0
	}
	workers := maxWorkers
	if workers > count {
		workers = count
	}
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				fn(index)
			}
		}()
	}
	next := 0
dispatch:
	for next < count {
		select {
		case jobs <- next:
			next++
		case <-ctx.Done():
			break dispatch
		}
	}
	close(jobs)
	wg.Wait()
	return next
}

func hasFailure(failures []string, reason string) bool {
	for _, item := range failures {
		if item == reason {
			return true
		}
	}
	return false
}

func collect(root string) ([]fileCandidate, int64, []string) {
	return collectWithContext(context.Background(), root, nil)
}

func collectWithContext(ctx context.Context, root string, onProgress func(files int, bytes int64)) ([]fileCandidate, int64, []string) {
	var files []fileCandidate
	var total int64
	var failures []string
	lastReport := time.Now()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return fs.SkipAll
		}
		if err != nil {
			failures = append(failures, path+": "+err.Error())
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, statErr := entry.Info()
		if statErr != nil {
			failures = append(failures, path+": "+statErr.Error())
			return nil
		}
		total += info.Size()
		files = append(files, fileCandidate{FileRecord: FileRecord{Path: path, Size: info.Size(), ModTime: info.ModTime()}})
		if onProgress != nil && (len(files)%512 == 0 || time.Since(lastReport) >= 100*time.Millisecond) {
			lastReport = time.Now()
			onProgress(len(files), total)
		}
		return nil
	})
	if err != nil && err != fs.SkipAll {
		failures = append(failures, root+": "+err.Error())
	}
	if onProgress != nil {
		onProgress(len(files), total)
	}
	return files, total, failures
}

// Usage is the current size of a directory tree.
type Usage struct {
	Path     string   `json:"path"`
	Files    int      `json:"files"`
	Bytes    int64    `json:"bytes"`
	Failures []string `json:"failures,omitempty"`
}

// Measure reports the current size of a directory without touching any file.
func Measure(ctx context.Context, root string) (Usage, error) {
	candidates, total, failures := collectWithContext(ctx, root, nil)
	if ctx.Err() != nil {
		return Usage{Path: root, Files: len(candidates), Bytes: total, Failures: failures}, ctx.Err()
	}
	return Usage{Path: root, Files: len(candidates), Bytes: total, Failures: failures}, nil
}

func stable(ctx context.Context, path string, expectedSize int64, expectedMod time.Time, wait time.Duration) (bool, string) {
	if err := checkPlatformAccess(path); err != nil {
		return false, "locked_or_inaccessible: " + err.Error()
	}
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return false, "cancelled"
		}
	}
	return verifyStable(ctx, path, expectedSize, expectedMod)
}

func verifyStable(ctx context.Context, path string, expectedSize int64, expectedMod time.Time) (bool, string) {
	if ctx.Err() != nil {
		return false, "cancelled"
	}
	info, err := os.Lstat(path)
	if err != nil {
		return false, "stat_failed: " + err.Error()
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return false, "symlink"
	}
	if info.Size() != expectedSize || !info.ModTime().Equal(expectedMod) {
		return false, "changed_during_observation"
	}
	if err := checkPlatformAccess(path); err != nil {
		return false, "locked_or_inaccessible: " + err.Error()
	}
	return true, ""
}

func remove(path string, expectedSize int64, expectedMod time.Time, dryRun bool) (removalResult, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return removalResult{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return removalResult{}, fmt.Errorf("symlink")
	}
	if info.Size() != expectedSize || !info.ModTime().Equal(expectedMod) {
		return removalResult{}, fmt.Errorf("changed_before_delete")
	}
	if err := checkPlatformAccess(path); err != nil {
		return removalResult{}, err
	}
	if dryRun {
		return removalResult{validated: true}, nil
	}
	if err := os.Remove(path); err != nil {
		return removalResult{validated: true}, err
	}
	return removalResult{validated: true, deleted: true}, nil
}
