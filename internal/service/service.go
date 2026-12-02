package service

import (
	"context"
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
