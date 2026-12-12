// Package cli reads gloss's arguments and runs the command they name.
package cli

import (
	"fmt"
	"io"
)

const usage = "usage: gloss <name> [flags...] [-- <passthrough...>] | gloss help"

// Run handles one gloss invocation and returns its exit code.
func Run(args []string, dir string, stdout io.Writer) int {
	fmt.Fprintln(stdout, usage)
	return 2
}
