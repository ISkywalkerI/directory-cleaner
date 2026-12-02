package engine

import (
	"context"

	"dircleaner/internal/cleaner"
	"dircleaner/internal/event"
)

// Measure reports the current size of the selected directories without
// deleting anything. Progress is reported through usage_progress events.
func (r *Runner) Measure(ctx context.Context, names []string) (map[string]cleaner.Usage, error) {
	selected := make(map[string]bool, len(names))
	for _, name := range names {
		selected[name] = true
	}
	result := make(map[string]cleaner.Usage, len(r.cfg.Directories))
	for _, dir := range r.cfg.Directories {
		if len(selected) > 0 && !selected[dir.Name] {
			continue
		}
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		usage, err := cleaner.Measure(ctx, dir.Path)
		if err != nil {
			r.sink.Emit(event.Event{Kind: event.KindEngineError, Directory: dir.Name, Path: dir.Path, Error: err.Error()})
			result[dir.Name] = usage
			continue
		}
		result[dir.Name] = usage
		r.sink.Emit(event.Event{
			Kind: event.KindUsageProgress, Directory: dir.Name, Path: dir.Path,
			Files: usage.Files, Bytes: usage.Bytes, DryRun: dir.DryRun,
		})
	}
	return result, nil
}
