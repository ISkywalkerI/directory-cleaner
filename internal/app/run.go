package app

import (
	"context"
	"sync"

	"directory-cleaner/internal/cleaner"
	"directory-cleaner/internal/config"
)

// Run executes a resolved configuration once or continuously. A non-nil
// override forces every directory into preview or execution mode.
func Run(ctx context.Context, cfg config.ResolvedConfig, once bool, override *bool) error {
	if override != nil {
		for i := range cfg.Directories {
			cfg.Directories[i].DryRun = *override
		}
	}
	logger, err := cleaner.NewLogger(cfg.AuditLogDir, cfg.AuditLogMaxBytes)
	if err != nil {
		return err
	}
	scanner := cleaner.NewScanner(logger)
	if once {
		for _, dir := range cfg.Directories {
			scanner.RunOnce(ctx, dir)
		}
	} else {
		var wg sync.WaitGroup
		for _, dir := range cfg.Directories {
			wg.Add(1)
			go func(dir config.ResolvedDirectory) {
				defer wg.Done()
				scanner.Run(ctx, dir)
			}(dir)
		}
		wg.Wait()
	}
	return logger.Close()
}
