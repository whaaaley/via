//go:build unix

package run

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestWatch(t *testing.T) {
	const caught = "terminated"
	for _, tc := range []struct {
		name                 string
		target, output, find []string
		code                 int
		stdout, found        string
	}{
		{"gives find the target's output", []string{"target", "0", "", "a"}, nil, []string{"filter", "0", ""}, 0, "out:in:a", "filtered::out:in:a"},
		{"a failed target is not searched", []string{"target", "3", "", "a"}, nil, []string{"filter", "0", ""}, 3, "out:in:a", ""},
		{"a find that fails found nothing", []string{"target", "0", "", "a"}, nil, []string{"filter", "1", ""}, 0, "out:in:a", ""},
		{"find reads what the target printed rather than the filter", []string{"target", "0", "", "a"}, []string{"filter", "0", ""}, []string{"filter", "0", ""}, 0, "filtered::out:in:a", "filtered::out:in:a"},
		{"a failing filter loses no value", []string{"target", "0", "", "a"}, []string{"filter", "4", ""}, []string{"filter", "0", ""}, 4, "filtered::out:in:a", "filtered::out:in:a"},
		{"a signal exit is 128 plus the signal number", []string{"target-signal"}, nil, []string{"filter", "0", ""}, 128 + int(syscall.SIGTERM), "partial", ""},
		{"outlives a signal it passes on", []string{"target-caught", "15"}, nil, []string{"filter", "0", ""}, 7, caught, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exe := helper(t, "pipe", "0")
			run := func(args []string) []string {
				if args == nil {
					return nil
				}
				return append([]string{exe}, args...)
			}
			var stdout bytes.Buffer

			found, code, err := Watch(run(tc.target), run(tc.output), run(tc.find), t.TempDir(), strings.NewReader("in"), &stdout, io.Discard)

			if err != nil || code != tc.code || stdout.String() != tc.stdout || string(found) != tc.found {
				t.Fatalf("Watch = %q, %d, %v, stdout %q; want %q, %d, %q", found, code, err, stdout.String(), tc.found, tc.code, tc.stdout)
			}
		})
	}

	// The target prints 4 MiB, far more than a pipe holds.
	whole := "filtered::" + strings.Repeat("x", 4<<20)

	t.Run("reads all the output when the filter stops early", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		found, code, err := Watch([]string{exe, "target-stream"}, []string{exe, "filter-quit", "9", ""}, []string{exe, "filter", "0", ""}, t.TempDir(), nil, io.Discard, io.Discard)
		if err != nil || code != 9 || string(found) != whole {
			t.Fatalf("Watch = %d bytes, %d, %v; want %d bytes and the filter's 9", len(found), code, err, len(whole))
		}
	})

	t.Run("reads all the output when nobody reads stdout", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		r.Close()
		found, code, err := Watch([]string{exe, "target-stream"}, nil, []string{exe, "filter", "0", ""}, t.TempDir(), nil, w, io.Discard)
		if err != nil || code != 0 || string(found) != whole {
			t.Fatalf("Watch = %d bytes, %d, %v; want %d bytes", len(found), code, err, len(whole))
		}
	})

	t.Run("a stdout that cannot be written is an OutputError and loses no value", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		full := writer(func([]byte) (int, error) { return 0, syscall.ENOSPC })

		found, _, err := Watch([]string{exe, "target", "0", "", "a"}, nil, []string{exe, "filter", "0", ""}, t.TempDir(), nil, full, io.Discard)

		var output *OutputError
		if !errors.As(err, &output) || !errors.Is(err, syscall.ENOSPC) || string(found) != "filtered::out::a" {
			t.Fatalf("Watch = %q, %v; want the value and an OutputError", found, err)
		}
	})

	t.Run("a find that stops reading early is still read", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		dir := t.TempDir()
		found, _, err := Watch([]string{exe, "target-stream"}, nil, []string{exe, "target-cwd"}, dir, nil, io.Discard, io.Discard)
		if err != nil || string(found) != dir {
			t.Fatalf("Watch = %q, %v; want %q", found, err, dir)
		}
	})

	t.Run("a missing find runs no target", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		touched := filepath.Join(t.TempDir(), "ran")
		_, _, err := Watch([]string{exe, "target-touch", touched}, nil, []string{"via-no-such-command"}, t.TempDir(), nil, io.Discard, io.Discard)
		if _, statErr := os.Stat(touched); !NotFound(err) || statErr == nil {
			t.Fatalf("Watch error = %v, and the target's file: %v", err, statErr)
		}
	})
}

type writer func([]byte) (int, error)

func (w writer) Write(p []byte) (int, error) { return w(p) }
