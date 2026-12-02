package service

import (
	"context"
	"errors"
	"os"
	"regexp"
)

type Options struct {
	Name       string
	Root       string
	Executable string
	Config     string
	User       string
	Group      string
	WritePaths []string
	// Helper is the program re-launched with elevated privileges. The desktop
	// build points it at the headless binary so UAC/pkexec never starts a GUI.
	Helper string
}

// ErrUnsupported is returned on platforms without service management.
var ErrUnsupported = errors.New("service management is not supported on this platform")

func helperExecutable(options Options) (string, error) {
	if options.Helper != "" {
		return options.Helper, nil
	}
	return os.Executable()
}

type Action string

const (
	Install   Action = "install"
	Start     Action = "start"
	Stop      Action = "stop"
	Restart   Action = "restart"
	Uninstall Action = "uninstall"
)

func validAction(action Action) bool {
	switch action {
	case Install, Start, Stop, Restart, Uninstall:
		return true
	default:
		return false
	}
}

type Command func(context.Context, string, ...string) ([]byte, error)

var namePattern = regexp.MustCompile(`^[A-Za-z0-9_.@-]+$`)

func validName(name string) bool { return namePattern.MatchString(name) }

// ValidName reports whether a service name is safe to pass to the service
// manager.
func ValidName(name string) bool { return validName(name) }
