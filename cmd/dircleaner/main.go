// Command dircleaner builds the headless binary released as dircleaner-cli.
package main

import (
	"os"

	"dircleaner/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], cli.VariantCLI, nil))
}
