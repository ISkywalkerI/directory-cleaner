//go:build !desktopgui

package main

import "fmt"

func main() {
	fmt.Println("Build the desktop interface with: go build -tags desktopgui ./cmd/dircleaner-gui")
}
