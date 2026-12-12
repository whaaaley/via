package run

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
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

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

func lookPath(exe, dir string) (string, error) {
	target := exe
	if dir != "" && strings.Contains(exe, "/") && !filepath.IsAbs(exe) {
		abs, err := filepath.Abs(filepath.Join(dir, exe))
		if err != nil {
			return "", &StartError{Executable: exe, Err: err}
		}
		target = abs
	}
	path, err := exec.LookPath(target)
	if err != nil {
		return "", &StartError{Executable: exe, Err: err}
	}
	if !filepath.IsAbs(path) {
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", &StartError{Executable: exe, Err: err}
		}
		path = abs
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

	if err := filterCmd.Start(); err != nil {
		r.Close()
		w.Close()
		return 0, &StartError{Executable: output[0], Err: err}
	}
	r.Close()

	if err := targetCmd.Start(); err != nil {
		w.Close()
		_ = filterCmd.Wait()
		return 0, &StartError{Executable: argv[0], Err: err}
	}
	w.Close()

	targetCode, targetErr := exitCode(targetCmd.Wait())
	filterCode, filterErr := exitCode(filterCmd.Wait())
	if targetErr != nil {
		return 0, targetErr
	}
	if targetCode != 0 {
		return targetCode, nil
	}
	if filterErr != nil {
		return 0, filterErr
	}
	return filterCode, nil
}
