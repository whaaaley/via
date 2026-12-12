// Package cli reads via's arguments and runs the command they name.
package cli

import (
	"fmt"
	"io"
)

const usage = "usage: via <name> [flags...] [-- <passthrough...>] | via help"

// Run handles one via invocation and returns its exit code.
func Run(args []string, dir string, stdout io.Writer) int {
	fmt.Fprintln(stdout, usage)
	return 2
}
