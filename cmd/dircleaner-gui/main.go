//go:build desktopgui

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"directory-cleaner/internal/gui"
	"directory-cleaner/internal/service"
	"fyne.io/fyne/v2/app"
)

var (
	version   = "dev"
	commit    = "unknown"
	buildTime = "unknown"
)

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	configPath := flag.String("config", "directory-cleaner.yaml", "YAML configuration path")
	serviceHelper := flag.Bool("service-helper", false, "internal privileged service operation")
	flag.Parse()
	if *showVersion {
		fmt.Printf("dircleaner-gui %s commit=%s built=%s platform=%s/%s\n", version, commit, buildTime, runtime.GOOS, runtime.GOARCH)
		return
	}
	if *serviceHelper {
		if len(flag.Args()) != 1 {
			fmt.Fprintln(os.Stderr, "missing privileged service request")
			os.Exit(2)
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		if err := service.RunHelper(ctx, flag.Arg(0)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if executable, err := os.Executable(); err == nil {
		_ = os.Chdir(filepath.Dir(executable))
	}
	application := app.NewWithID("com.directory-cleaner.desktop")
	gui.Show(application, gui.Options{
		Version: version, Commit: commit, Built: buildTime, Config: *configPath,
	})
}
