//go:build windows

package main

import (
	"os/exec"

	"golang.org/x/sys/windows"
)

func isElevated() bool {
	var token windows.Token
	process, err := windows.GetCurrentProcess()
	if err != nil {
		return false
	}
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return false
	}
	defer token.Close()
	return token.IsElevated()
}

func openPath(path string) error {
	return exec.Command("explorer.exe", path).Start()
}
