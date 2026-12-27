package run

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// Watch runs the target, through its filter when it has one, and returns what find prints when given the target's output.
// Find runs in outputDir once the target has exited 0, whatever its filter did, and is looked up before the target starts.
func Watch(argv, output, find []string, outputDir string, stdin io.Reader, stdout, stderr io.Writer) ([]byte, int, error) {
	findPath, err := lookPath(find[0], outputDir)
	if err != nil {
		return nil, 0, err
	}
	signals := catchSignals()
	defer signal.Stop(signals)
	// A closed stdout fails the write instead of ending via.
	closed := make(chan os.Signal, 1)
	signal.Notify(closed, syscall.SIGPIPE)
	defer signal.Stop(closed)

	seen := &watched{out: stdout}
	code, err := target(argv, output, outputDir, stdin, stdout, stderr, seen, signals)
	if !seen.passed {
		return nil, code, err
	}
	found, findErr := search(findPath, find, outputDir, seen, stderr)
	return found, code, errors.Join(err, findErr)
}

// target runs the target, through its filter when it has one, and leaves in seen what it printed.
func target(argv, output []string, outputDir string, stdin io.Reader, stdout, stderr io.Writer, seen *watched, signals <-chan os.Signal) (int, error) {
	if len(output) > 0 {
		return pipe(argv, output, outputDir, stdin, stdout, stderr, seen, signals)
	}
	code, err := beside(argv, stdin, stderr, seen, signals)
	if err == nil && seen.err != nil && !errors.Is(seen.err, syscall.EPIPE) {
		return code, &OutputError{Err: seen.err}
	}
	return code, err
}

// search runs find on what the target printed.
func search(path string, find []string, dir string, seen *watched, stderr io.Writer) ([]byte, error) {
	command := exec.Command(path, find[1:]...)
	command.Args[0] = find[0]
	command.Dir, command.Stdin, command.Stderr = dir, &seen.printed, stderr
	found, err := command.Output()
	code, err := exitCode(err)
	if err != nil {
		return nil, &StartError{Executable: find[0], Err: err}
	}
	// A find that fails found nothing, as grep does without a match, and its stderr says why.
	if code != 0 {
		return nil, nil
	}
	return found, nil
}

// beside runs a target without a filter as a child, so via is there to read its output.
func beside(argv []string, stdin io.Reader, stderr io.Writer, seen *watched, signals <-chan os.Signal) (int, error) {
	path, err := lookPath(argv[0], "")
	if err != nil {
		return 0, err
	}
	command := exec.Command(path, argv[1:]...)
	command.Args[0] = argv[0]
	command.Stdin, command.Stdout, command.Stderr = stdin, seen, stderr
	if s := arrived(signals); s != nil {
		return signalCode(s), nil
	}
	if err := startPassing(signals, command); err != nil {
		return 0, &StartError{Executable: argv[0], Err: err}
	}
	code, err := exitCode(waitPassing(signals, command))
	seen.passed = succeeded(code, err)
	return code, err
}
