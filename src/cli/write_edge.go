package cli

import (
	"io"
	"os"
	"os/signal"
	"syscall"
)

// write catches SIGPIPE while it writes, so a pipe whose reading end is closed fails the write rather than ending via.
func write(w io.Writer, text string) error {
	closed := make(chan os.Signal, 1)
	signal.Notify(closed, syscall.SIGPIPE)
	defer signal.Stop(closed)
	_, err := io.WriteString(w, text)
	return err
}
