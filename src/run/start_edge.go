package run

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

// Exec replaces via with the target, so every signal reaches the target itself and its exit status is via's own.
// It returns only when the target cannot start, or on Windows, which cannot replace a process and runs a child instead.
func Exec(argv []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	if runtime.GOOS == "windows" {
		return Run(argv, stdin, stdout, stderr)
	}
	path, err := lookPath(argv[0], "")
	if err != nil {
		return 0, err
	}
	return 0, &StartError{Executable: argv[0], Err: syscall.Exec(path, argv, os.Environ())}
}

func Run(argv []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	path, err := lookPath(argv[0], "")
	if err != nil {
		return 0, err
	}
	command := exec.Command(path, argv[1:]...)
	command.Args[0] = argv[0]
	command.Stdin, command.Stdout, command.Stderr = stdin, stdout, stderr
	if err := command.Start(); err != nil {
		return 0, &StartError{Executable: argv[0], Err: err}
	}
	return exitCode(command.Wait())
}

func exitCode(err error) (int, error) {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return endedBy(int(status.Signal())), nil
		}
		return exit.ExitCode(), nil
	}
	return 0, err
}
