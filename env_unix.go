//go:build !windows

package main

import (
	"os"
	"os/exec"
	"runtime"
)

func isElevated() bool { return os.Geteuid() == 0 }

func openPath(path string) error {
	command := "xdg-open"
	if runtime.GOOS == "darwin" {
		command = "open"
	}
	return exec.Command(command, path).Start()
}
