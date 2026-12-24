//go:build unix

package run

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestWatch(t *testing.T) {
	for _, tc := range []struct {
		name           string
		target, output []string
		code           int
		stdout, seen   string
	}{
		{"copies the target's output", []string{"target", "0", "", "a"}, nil, 0, "out:in:a", "out:in:a"},
		{"returns the target's exit status", []string{"target", "3", "", "a"}, nil, 3, "out:in:a", "out:in:a"},
		{"copies what the target printed rather than the filter", []string{"target", "0", "", "a"}, []string{"filter", "0", ""}, 0, "filtered::out:in:a", "out:in:a"},
		{"returns a failing filter's exit status", []string{"target", "0", "", "a"}, []string{"filter", "4", ""}, 4, "filtered::out:in:a", "out:in:a"},
		{"a signal exit is 128 plus the signal number", []string{"target-signal"}, nil, 128 + int(syscall.SIGTERM), "partial", "partial"},
		{"outlives a signal it passes on", []string{"target-caught", "15"}, nil, 7, syscall.SIGTERM.String(), syscall.SIGTERM.String()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exe := helper(t, "pipe", "0")
			var stdout, seen bytes.Buffer
			output := tc.output
			if output != nil {
				output = append([]string{exe}, output...)
			}

			code, err := Watch(append([]string{exe}, tc.target...), output, t.TempDir(), strings.NewReader("in"), &stdout, io.Discard, &seen)

			if err != nil || code != tc.code || stdout.String() != tc.stdout || seen.String() != tc.seen {
				t.Fatalf("Watch = %d, %v, stdout %q, seen %q; want %d, %q, %q", code, err, stdout.String(), seen.String(), tc.code, tc.stdout, tc.seen)
			}
		})
	}

	t.Run("ends when the filter or the reader stops early", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		if code, err := Watch([]string{exe, "target-stream"}, []string{exe, "filter-quit", "9", ""}, t.TempDir(), nil, io.Discard, io.Discard, io.Discard); err != nil || code == 0 {
			t.Fatalf("Watch with a filter = %d, %v; want a failure", code, err)
		}
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		r.Close()
		if code, err := Watch([]string{exe, "target-stream"}, nil, "", nil, w, io.Discard, io.Discard); err != nil || code == 0 {
			t.Fatalf("Watch with a closed stdout = %d, %v; want a failure", code, err)
		}
	})

	t.Run("a stdout that cannot be written is an OutputError", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		full := writer(func([]byte) (int, error) { return 0, syscall.ENOSPC })

		_, err := Watch([]string{exe, "target", "0", "", "a"}, nil, "", nil, full, io.Discard, io.Discard)

		var output *OutputError
		if !errors.As(err, &output) || !errors.Is(err, syscall.ENOSPC) {
			t.Fatalf("Watch error = %v; want an OutputError", err)
		}
	})

	t.Run("a missing executable is an error", func(t *testing.T) {
		if _, err := Watch([]string{"via-no-such-command"}, nil, "", nil, io.Discard, io.Discard, io.Discard); !NotFound(err) {
			t.Fatalf("Watch error = %v", err)
		}
	})
}

type writer func([]byte) (int, error)

func (w writer) Write(p []byte) (int, error) { return w(p) }

func TestFind(t *testing.T) {
	exe := helper(t, "pipe", "0")
	large := strings.Repeat("x", 1<<20)
	for _, tc := range []struct {
		name string
		find []string
		want string
	}{
		{"returns what find prints", []string{exe, "filter", "0", ""}, "filtered::" + large},
		{"a find that fails found nothing", []string{exe, "filter", "1", ""}, ""},
		{"a find that stops reading early is still read", []string{exe, "target-cwd"}, "dir"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, _ := os.MkdirTemp(t.TempDir(), "")
			got, err := Find(tc.find, dir, strings.NewReader(large), io.Discard)
			if tc.want == "dir" {
				tc.want = dir
			}
			if err != nil || string(got) != tc.want {
				t.Fatalf("Find = %d bytes, %v; want %d", len(got), err, len(tc.want))
			}
		})
	}
	if _, err := Find([]string{"via-no-such-command"}, t.TempDir(), nil, io.Discard); !NotFound(err) {
		t.Fatalf("Find error = %v", err)
	}
}
