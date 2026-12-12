package run

import (
	"bytes"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestMain(m *testing.M) {
	switch os.Getenv("VIA_HELPER") {
	case "echo":
		input, _ := io.ReadAll(os.Stdin)
		os.Stdout.WriteString("out:" + string(input) + ":" + strings.Join(os.Args[1:], ","))
		os.Stderr.WriteString("err")
		code, _ := strconv.Atoi(os.Getenv("VIA_CODE"))
		os.Exit(code)
	case "signal":
		syscall.Kill(os.Getpid(), syscall.SIGTERM)
		select {}
	}
	os.Exit(m.Run())
}

func helper(t *testing.T, mode string, code string) string {
	t.Helper()
	t.Setenv("VIA_HELPER", mode)
	t.Setenv("VIA_CODE", code)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

func TestRun(t *testing.T) {
	t.Run("passes stdin, stdout, stderr and arguments through", func(t *testing.T) {
		exe := helper(t, "echo", "0")
		var stdout, stderr bytes.Buffer

		code, err := Run([]string{exe, "a b", "c"}, strings.NewReader("in"), &stdout, &stderr)

		if err != nil || code != 0 || stdout.String() != "out:in:a b,c" || stderr.String() != "err" {
			t.Fatalf("Run = %d, %v, stdout %q, stderr %q", code, err, stdout.String(), stderr.String())
		}
	})

	t.Run("returns the target's non-zero exit status", func(t *testing.T) {
		exe := helper(t, "echo", "7")

		code, err := Run([]string{exe}, strings.NewReader(""), io.Discard, io.Discard)

		if err != nil || code != 7 {
			t.Fatalf("Run = %d, %v; want 7, nil", code, err)
		}
	})

	t.Run("a signal exit is 128 plus the signal number", func(t *testing.T) {
		exe := helper(t, "signal", "0")

		code, err := Run([]string{exe}, strings.NewReader(""), io.Discard, io.Discard)

		if err != nil || code != 128+int(syscall.SIGTERM) {
			t.Fatalf("Run = %d, %v; want %d, nil", code, err, 128+int(syscall.SIGTERM))
		}
	})

	t.Run("a missing executable is an error", func(t *testing.T) {
		_, err := Run([]string{"via-test-no-such-executable"}, strings.NewReader(""), io.Discard, io.Discard)

		if err == nil {
			t.Fatal("Run error = nil; want a start error")
		}
	})

	t.Run("a path that is not executable is an error", func(t *testing.T) {
		path := t.TempDir() + "/plain"
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}

		_, err := Run([]string{path}, strings.NewReader(""), io.Discard, io.Discard)

		if err == nil {
			t.Fatal("Run error = nil; want a start error")
		}
	})
}
