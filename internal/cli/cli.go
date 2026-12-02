// Package cli implements flag parsing and dual-mode dispatch shared by the
// headless binary and the desktop binary.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"dircleaner/internal/buildinfo"
	"dircleaner/internal/service"
)

// ConfigError marks configuration loading and validation failures so they can
// exit with code 2 instead of 1.
type ConfigError struct{ Err error }

func (e ConfigError) Error() string { return e.Err.Error() }

func (e ConfigError) Unwrap() error { return e.Err }

// Variant selects how a binary behaves when no CLI flags are given.
type Variant int

const (
	// VariantCLI always runs headless and never opens a window.
	VariantCLI Variant = iota
	// VariantDesktop opens the window unless CLI flags request a headless run.
	VariantDesktop
)

// Main runs the requested mode and returns a process exit code.
func Main(args []string, variant Variant, gui func(Options) error) int {
	options, err := Parse(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dircleaner-cli: "+err.Error())
		fmt.Fprint(os.Stderr, Usage())
		return 2
	}
	if options.ShowHelp {
		fmt.Fprint(os.Stdout, Usage())
		return 0
	}
	if options.Version {
		name := "dircleaner-cli"
		if variant == VariantDesktop {
			name = "dircleaner-gui"
		}
		fmt.Println(buildinfo.String(name))
		return 0
	}
	if options.Helper != "" {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		if err := service.RunHelper(ctx, options.Helper); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}

	headless := variant == VariantCLI || options.Once || options.DryRun || options.Execute || options.Headless
	if !headless {
		if gui == nil {
			fmt.Fprintln(os.Stderr, "this build has no desktop interface; run dircleaner-cli for headless mode")
			return 2
		}
		if err := gui(options); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := Run(ctx, options); err != nil {
		fmt.Fprintln(os.Stderr, err)
		var configErr ConfigError
		if errors.As(err, &configErr) {
			return 2
		}
		return 1
	}
	return 0
}

// DryRunOverride converts the mutually exclusive flags into a tri-state.
func DryRunOverride(options Options) *bool {
	if options.DryRun || options.Execute {
		value := options.DryRun
		return &value
	}
	return nil
}
