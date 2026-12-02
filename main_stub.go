//go:build !desktopgui

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "this binary was built without the desktop interface.")
	fmt.Fprintln(os.Stderr, "  desktop:  go build -tags desktopgui .")
	fmt.Fprintln(os.Stderr, "  headless: go build -o dircleaner-cli ./cmd/dircleaner")
	os.Exit(2)
}
