package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

// Options holds every command line flag understood by both binaries.
type Options struct {
	Config   string
	Once     bool
	DryRun   bool
	Execute  bool
	Headless bool
	Version  bool
	Helper   string
	ShowHelp bool

	explicit map[string]bool
}

// Parse reads arguments without printing anything to the terminal.
func Parse(args []string) (Options, error) {
	options := Options{Config: "directory-cleaner.yaml"}
	fs := flag.NewFlagSet("dircleaner-cli", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&options.Config, "config", options.Config, "YAML configuration path")
	fs.BoolVar(&options.Once, "once", false, "scan once and exit")
	fs.BoolVar(&options.DryRun, "dry-run", false, "override all directories to dry-run")
	fs.BoolVar(&options.Execute, "execute", false, "override all directories to delete")
	fs.BoolVar(&options.Headless, "headless", false, "run without opening a window")
	fs.BoolVar(&options.Version, "version", false, "print version and exit")
	fs.StringVar(&options.Helper, "service-helper", "", "internal privileged service operation")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			options.ShowHelp = true
			return options, nil
		}
		return options, err
	}
	options.explicit = make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { options.explicit[f.Name] = true })
	if fs.NArg() > 0 {
		return options, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if options.DryRun && options.Execute {
		return options, fmt.Errorf("-dry-run and -execute are mutually exclusive")
	}
	return options, nil
}

// Requested reports whether a flag was explicitly provided.
func (o Options) Requested(name string) bool { return o.explicit[name] }

// Usage renders the help text shared by both binaries.
func Usage() string {
	lines := []string{
		"Directory Cleaner - keep directories under a capacity budget.",
		"",
		"Usage:",
		"  dircleaner-cli [-config path] [-once] [-dry-run|-execute]",
		"  dircleaner-gui [-config path]        # open the desktop window",
		"",
		"Flags:",
		"  -config string    YAML configuration path (default \"directory-cleaner.yaml\")",
		"  -once            scan once and exit",
		"  -dry-run         force preview mode for every directory",
		"  -execute         force real deletion for every directory",
		"  -headless        never open a window (GUI build)",
		"  -version         print version and exit",
		"",
		"Without flags the CLI runs continuously and opens no window.",
	}
	return strings.Join(lines, "\n") + "\n"
}
