package run

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"

	"github.com/whaaaley/via/src/paths"
)

type StartError struct {
	Executable string
	Err        error
}

func (e *StartError) Error() string {
	return "cannot run " + e.Executable + ": " + e.Err.Error()
}

func (e *StartError) Unwrap() error {
	return e.Err
}

// NotFound reports whether err says an executable was not found, rather than found and not started.
// Only a failed search counts: a script whose interpreter is missing is there itself, though starting it reports a missing file too.
func NotFound(err error) bool {
	var search *exec.Error
	return errors.As(err, &search) && (errors.Is(search, exec.ErrNotFound) || errors.Is(search, fs.ErrNotExist))
}

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

// lookPath finds exe for a command that starts in dir, or in via's own folder when dir is empty.
func lookPath(exe, dir string) (string, error) {
	search := exe
	var err error
	if dir != "" && strings.ContainsAny(exe, "/"+string(filepath.Separator)) && !filepath.IsAbs(exe) {
		if search, err = paths.Abs(paths.Join(dir, exe)); err != nil {
			return "", &StartError{Executable: exe, Err: err}
		}
	}
	path, err := exec.LookPath(search)
	if err == nil && dir != "" {
		// A relative PATH folder is searched from via's own folder, not from dir.
		path, err = paths.Abs(path)
	}
	if err != nil {
		return "", &StartError{Executable: exe, Err: err}
	}
	return path, nil
}

func exitCode(err error) (int, error) {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal()), nil
		}
		return exit.ExitCode(), nil
	}
	return 0, err
}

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

// catchSignals keeps via alive through the signals that would end it before its target.
// Go keeps SIGINT and SIGHUP ignored when via was started ignoring them, as under nohup, so those stay ignored here too.
func catchSignals() chan os.Signal {
	signals := make(chan os.Signal, 8)
	for _, s := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		if !signal.Ignored(s) {
			signal.Notify(signals, s)
		}
	}
	return signals
}

// arrived returns a signal already caught, or nil when none has arrived.
func arrived(signals <-chan os.Signal) os.Signal {
	select {
	case s := <-signals:
		return s
	default:
		return nil
	}
}

func signalCode(s os.Signal) int {
	return 128 + int(s.(syscall.Signal))
}

type process interface {
	Signal(os.Signal) error
}

// pass sends a signal to the first process still running, but never SIGINT, which a terminal sends to each command itself.
func pass(s os.Signal, processes ...process) {
	if s == syscall.SIGINT {
		return
	}
	for _, p := range processes {
		if p.Signal(s) == nil {
			return
		}
	}
}

// startPassing starts the target and sends it each signal caught while it started.
// That includes SIGINT, since a terminal sent it before there was a target to receive it.
func startPassing(signals <-chan os.Signal, target *exec.Cmd) error {
	if err := target.Start(); err != nil {
		return err
	}
	for s := arrived(signals); s != nil; s = arrived(signals) {
		_ = target.Process.Signal(s)
	}
	return nil
}

// waitPassing waits for the first command, passing each signal to it, or to the next command once it has been waited for.
func waitPassing(signals <-chan os.Signal, commands ...*exec.Cmd) error {
	processes := make([]process, len(commands))
	for i, command := range commands {
		processes[i] = command.Process
	}
	done := make(chan error, 1)
	go func() { done <- commands[0].Wait() }()
	for {
		select {
		case err := <-done:
			return err
		case s := <-signals:
			pass(s, processes...)
		}
	}
}

// abandon ends a filter whose target will not start, since a signal arrived first, and returns that signal's exit status.
func abandon(s os.Signal, filter *exec.Cmd, input io.Closer, signals <-chan os.Signal) int {
	pass(s, filter.Process)
	input.Close()
	_ = waitPassing(signals, filter)
	return signalCode(s)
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

func Pipe(argv, output []string, outputDir string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	signals := catchSignals()
	defer signal.Stop(signals)
	return pipe(argv, output, outputDir, stdin, stdout, stderr, nil, signals)
}

// OutputError is a failure to write what the target printed, rather than one of the target.
type OutputError struct{ Err error }

func (e *OutputError) Error() string { return "cannot write output: " + e.Err.Error() }

func (e *OutputError) Unwrap() error { return e.Err }

// Watch runs the target, through its filter when it has one, and copies the target's output to seen as it is printed.
func Watch(argv, output []string, outputDir string, stdin io.Reader, stdout, stderr, seen io.Writer) (int, error) {
	signals := catchSignals()
	defer signal.Stop(signals)
	// A closed stdout fails the write instead of ending via, so the target is still waited for.
	closed := make(chan os.Signal, 1)
	signal.Notify(closed, syscall.SIGPIPE)
	defer signal.Stop(closed)
	if len(output) > 0 {
		return pipe(argv, output, outputDir, stdin, stdout, stderr, seen, signals)
	}
	path, err := lookPath(argv[0], "")
	if err != nil {
		return 0, err
	}
	command := exec.Command(path, argv[1:]...)
	command.Args[0] = argv[0]
	command.Stdin, command.Stdout, command.Stderr = stdin, io.MultiWriter(seen, stdout), stderr
	if s := arrived(signals); s != nil {
		return signalCode(s), nil
	}
	if err := startPassing(signals, command); err != nil {
		return 0, &StartError{Executable: argv[0], Err: err}
	}
	return watched(waitPassing(signals, command))
}

// watched reads what a target whose output was copied ended with.
// A reader that stopped early, such as head, closed the pipe on purpose, so that is no failure.
func watched(err error) (int, error) {
	code, err := exitCode(err)
	if err == nil || errors.Is(err, syscall.EPIPE) {
		return code, nil
	}
	return 0, &OutputError{Err: err}
}

// Find runs find in dir on what a target printed and returns what it prints.
// A find that fails found nothing, as grep does without a match, and its stderr says why.
func Find(find []string, dir string, printed io.Reader, stderr io.Writer) ([]byte, error) {
	path, err := lookPath(find[0], dir)
	if err != nil {
		return nil, err
	}
	command := exec.Command(path, find[1:]...)
	command.Args[0] = find[0]
	command.Dir, command.Stdin, command.Stderr = dir, printed, stderr
	found, err := command.Output()
	if code, err := exitCode(err); err != nil {
		return nil, &StartError{Executable: find[0], Err: err}
	} else if code != 0 {
		return nil, nil
	}
	return found, nil
}

func pipe(argv, output []string, outputDir string, stdin io.Reader, stdout, stderr, seen io.Writer, signals <-chan os.Signal) (int, error) {
	targetPath, err := lookPath(argv[0], "")
	if err != nil {
		return 0, err
	}
	filterPath, err := lookPath(output[0], outputDir)
	if err != nil {
		return 0, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	sharedStderr := stderr
	if _, ok := stderr.(*os.File); !ok && stderr != nil {
		sharedStderr = &syncWriter{w: stderr}
	}

	filterCmd := exec.Command(filterPath, output[1:]...)
	filterCmd.Args[0] = output[0]
	filterCmd.Dir = outputDir
	filterCmd.Stdin, filterCmd.Stdout, filterCmd.Stderr = r, stdout, sharedStderr

	targetCmd := exec.Command(targetPath, argv[1:]...)
	targetCmd.Args[0] = argv[0]
	targetCmd.Stdin, targetCmd.Stdout, targetCmd.Stderr = stdin, w, sharedStderr
	if seen != nil {
		targetCmd.Stdout = io.MultiWriter(seen, w)
	}

	if s := arrived(signals); s != nil {
		r.Close()
		w.Close()
		return signalCode(s), nil
	}
	if err := filterCmd.Start(); err != nil {
		r.Close()
		w.Close()
		return 0, &StartError{Executable: output[0], Err: err}
	}
	r.Close()

	if s := arrived(signals); s != nil {
		return abandon(s, filterCmd, w, signals), nil
	}
	if err := startPassing(signals, targetCmd); err != nil {
		w.Close()
		// The filter has nothing to read, and one that never reads its input would hold the refusal back for good.
		_ = filterCmd.Process.Kill()
		_ = filterCmd.Wait()
		return 0, &StartError{Executable: argv[0], Err: err}
	}
	var targetCode int
	var targetErr error
	if seen == nil {
		w.Close()
		targetCode, targetErr = exitCode(waitPassing(signals, targetCmd, filterCmd))
	} else {
		// via itself writes to the filter here, so the pipe stays open until the target's output ends.
		targetCode, targetErr = watched(waitPassing(signals, targetCmd, filterCmd))
		w.Close()
	}
	filterCode, filterErr := exitCode(waitPassing(signals, filterCmd))
	if targetErr != nil || targetCode != 0 {
		return targetCode, targetErr
	}
	return filterCode, filterErr
}
