// Package run starts a target, in via's place or as a child, and says how it ended.
package run

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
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

// OutputError is a failure to write what the target printed, rather than one of the target.
type OutputError struct{ Err error }

func (e *OutputError) Error() string { return "cannot write output: " + e.Err.Error() }

func (e *OutputError) Unwrap() error { return e.Err }

// besideDir says whether exe names a file from dir, rather than one to search for or one that is the same from everywhere.
func besideDir(exe, dir string) bool {
	return dir != "" && strings.ContainsAny(exe, "/"+string(filepath.Separator)) && !filepath.IsAbs(exe)
}

// endedBy is the exit status of a command that a signal ended.
func endedBy(signal int) int { return 128 + signal }

// forwards says whether a signal goes on to a target. An interrupt goes only to one that hadn't started when it came.
// A terminal sends an interrupt to each running command itself.
func forwards(interrupt, started bool) bool { return !interrupt || !started }

// replaces says whether a target can take via's place on the system. Windows can't replace a process.
func replaces(system string) bool { return system != "windows" }

func succeeded(code int, err error) bool { return code == 0 && err == nil }

// outcome picks the target's own end, unless it succeeded and its filter has the last word.
func outcome(targetCode int, targetErr error, filterCode int, filterErr error) (int, error) {
	if !succeeded(targetCode, targetErr) {
		return targetCode, targetErr
	}
	return filterCode, filterErr
}

// writing adds a failure to write the target's output to how the target itself ended, which counts first.
// A reader that closed the output early, as head does, is no failure.
func writing(targetErr, writeErr error, closed bool) error {
	if targetErr != nil || writeErr == nil || closed {
		return targetErr
	}
	return &OutputError{Err: writeErr}
}

// both joins the target's error and find's, and leaves one that stands alone as it is.
func both(targetErr, findErr error) error {
	if findErr == nil {
		return targetErr
	}
	return errors.Join(targetErr, findErr)
}

// answer is what find printed. One that failed found nothing, as grep does without a match, and its stderr says why.
func answer(printed []byte, code int) []byte {
	if code != 0 {
		return nil
	}
	return printed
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

// watched passes on what a target prints and holds a copy.
// It takes all the target prints even once nobody reads what it passes on, since the value to keep may come last.
type watched struct {
	out     io.Writer
	printed bytes.Buffer
	err     error
	passed  bool
}

func (w *watched) Write(p []byte) (int, error) {
	w.printed.Write(p)
	if w.err == nil {
		_, w.err = w.out.Write(p)
	}
	return len(p), nil
}
