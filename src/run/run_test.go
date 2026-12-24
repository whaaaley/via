//go:build unix

// The helpers below send each other signals, which Windows does not have.

package run

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	// A helper runs only while the test that started it does, so a VIA_HELPER left in the environment cannot replace the suite.
	mode := os.Getenv("VIA_HELPER")
	if _, err := os.Stat(os.Getenv("VIA_HELPER_LIVE")); err != nil {
		mode = ""
	}
	switch mode {
	case "echo":
		input, _ := io.ReadAll(os.Stdin)
		os.Stdout.WriteString("out:" + string(input) + ":" + strings.Join(os.Args[1:], ","))
		os.Stderr.WriteString("err")
		code, _ := strconv.Atoi(os.Getenv("VIA_CODE"))
		os.Exit(code)
	case "signal":
		syscall.Kill(os.Getpid(), syscall.SIGTERM)
		select {}
	case "pipe":
		runPipeHelper()
	case "pipe-signal":
		os.Setenv("VIA_HELPER", "pipe")
		code, err := Pipe([]string{os.Args[1], os.Args[2], os.Args[3]}, append([]string{os.Args[1]}, os.Args[4:]...), ".", os.Stdin, os.Stdout, os.Stderr)
		if err != nil {
			os.Stderr.WriteString(err.Error())
			os.Exit(1)
		}
		os.Exit(code)
	case "exec":
		os.Setenv("VIA_HELPER", os.Args[2])
		_, err := Exec([]string{os.Args[1], strconv.Itoa(os.Getpid())}, os.Stdin, os.Stdout, os.Stderr)
		os.Stderr.WriteString(err.Error())
		os.Exit(2)
	case "ignored":
		os.Stdout.WriteString(strconv.FormatBool(signal.Ignored(syscall.SIGINT) && signal.Ignored(syscall.SIGHUP)))
		os.Exit(0)
	case "pid":
		os.Stdout.WriteString(strconv.FormatBool(os.Args[1] == strconv.Itoa(os.Getpid())))
		os.Exit(7)
	}
	os.Exit(m.Run())
}

func runPipeHelper() {
	switch os.Args[1] {
	case "target":
		input, _ := io.ReadAll(os.Stdin)
		os.Stdout.WriteString("out:" + string(input) + ":" + strings.Join(os.Args[4:], ","))
		os.Stderr.WriteString(os.Args[3])
		code, _ := strconv.Atoi(os.Args[2])
		os.Exit(code)
	case "target-signal":
		os.Stdout.WriteString("partial")
		syscall.Kill(os.Getpid(), syscall.SIGTERM)
		select {}
	case "target-trap":
		number, _ := strconv.Atoi(os.Args[2])
		// via passes on even a SIGINT that arrives while it is still starting this process, so that signal is caught here too.
		caught := make(chan os.Signal, 2)
		signal.Notify(caught, syscall.Signal(number), syscall.SIGTERM)
		syscall.Kill(os.Getppid(), syscall.Signal(number))
		// The SIGTERM that follows gets back here only if via outlived the signal before it.
		syscall.Kill(os.Getppid(), syscall.SIGTERM)
		for s := range caught {
			if s == syscall.SIGTERM {
				break
			}
		}
		os.Stdout.WriteString("outlived")
		os.Exit(7)
	case "target-caught":
		caught := make(chan os.Signal, 1)
		number, _ := strconv.Atoi(os.Args[2])
		signal.Notify(caught, syscall.Signal(number))
		syscall.Kill(os.Getppid(), syscall.Signal(number))
		os.Stdout.WriteString((<-caught).String())
		os.Exit(7)
	case "target-touch":
		os.WriteFile(os.Args[2], []byte("ran"), 0o644)
		os.Exit(0)
	case "target-cwd":
		cwd, err := os.Getwd()
		if err != nil {
			os.Stderr.WriteString(err.Error())
			os.Exit(1)
		}
		os.Stdout.WriteString(cwd)
		os.Exit(0)
	case "target-stream":
		chunk := bytes.Repeat([]byte("x"), 4096)
		for range 1024 {
			if _, err := os.Stdout.Write(chunk); err != nil {
				os.Exit(42)
			}
		}
		os.Exit(0)
	case "filter":
		input, _ := io.ReadAll(os.Stdin)
		os.Stdout.WriteString("filtered:" + strings.Join(os.Args[4:], ",") + ":" + string(input))
		os.Stderr.WriteString(os.Args[3])
		code, _ := strconv.Atoi(os.Args[2])
		os.Exit(code)
	case "filter-file":
		data, err := os.ReadFile(os.Args[2])
		if err != nil {
			os.Stderr.WriteString(err.Error())
			os.Exit(1)
		}
		input, _ := io.ReadAll(os.Stdin)
		os.Stdout.WriteString("file:" + string(data) + ":" + string(input))
		os.Exit(0)
	case "filter-signal":
		io.ReadAll(os.Stdin)
		syscall.Kill(os.Getpid(), syscall.SIGTERM)
		select {}
	case "filter-quit":
		os.Stderr.WriteString(os.Args[3])
		code, _ := strconv.Atoi(os.Args[2])
		os.Exit(code)
	case "filter-late":
		// The target closes its output before via has waited for it, so the filter repeats the signal until via passes one on.
		io.ReadAll(os.Stdin)
		number, _ := strconv.Atoi(os.Args[2])
		caught := make(chan os.Signal, 1)
		signal.Notify(caught, syscall.Signal(number))
		for {
			syscall.Kill(os.Getppid(), syscall.Signal(number))
			select {
			case <-caught:
				os.Stdout.WriteString("passed on")
				os.Exit(9)
			case <-time.After(20 * time.Millisecond):
			}
		}
	case "filter-stuck":
		os.Stdout.WriteString("ready")
		// Go ends a program whose every goroutine is blocked, so a bare select would not stay stuck.
		time.Sleep(time.Minute)
	case "name":
		input, _ := io.ReadAll(os.Stdin)
		os.Stdout.WriteString(string(input) + os.Args[0] + ";")
		os.Exit(0)
	case "filter-touch":
		os.WriteFile(os.Args[2], []byte("ran"), 0o644)
		os.Exit(0)
	}
	os.Exit(1)
}

// command is ended after a minute, so a lost signal fails the test rather than hanging it.
func command(t *testing.T, name string, args ...string) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, name, args...)
	// The helper starts processes of its own, so the whole group ends with it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	return cmd
}

func helper(t *testing.T, mode string, code string) string {
	t.Helper()
	t.Setenv("VIA_HELPER", mode)
	t.Setenv("VIA_HELPER_LIVE", t.TempDir())
	t.Setenv("VIA_CODE", code)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

// aliases links each name to exe in a folder that becomes the whole PATH, so a command called by that name sees it as argv[0].
func aliases(t *testing.T, exe string, names ...string) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		if err := os.Symlink(exe, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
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

	t.Run("gives the target the name it was called by", func(t *testing.T) {
		aliases(t, helper(t, "pipe", "0"), "via-target")
		var stdout bytes.Buffer

		if code, err := Run([]string{"via-target", "name"}, strings.NewReader(""), &stdout, io.Discard); err != nil || code != 0 || stdout.String() != "via-target;" {
			t.Fatalf("Run = %d, %v, and the target saw %q", code, err, stdout.String())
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

func TestPipe(t *testing.T) {
	t.Run("pipes target stdout to filter stdin and passes stdin and both stderrs through", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		var stdout, stderr bytes.Buffer

		code, err := Pipe(
			[]string{exe, "target", "0", "terr\n", "a b"},
			[]string{exe, "filter", "0", "ferr\n", "f1"},
			t.TempDir(),
			strings.NewReader("in"),
			&stdout,
			&stderr,
		)

		if err != nil || code != 0 || stdout.String() != "filtered:f1:out:in:a b" || !strings.Contains(stderr.String(), "terr\n") || !strings.Contains(stderr.String(), "ferr\n") {
			t.Fatalf("Pipe = %d, %v, stdout %q, stderr %q", code, err, stdout.String(), stderr.String())
		}
	})

	t.Run("gives the target and filter the names they were called by", func(t *testing.T) {
		aliases(t, helper(t, "pipe", "0"), "via-target", "via-filter")
		var stdout bytes.Buffer

		code, err := Pipe([]string{"via-target", "name"}, []string{"via-filter", "name"}, ".", strings.NewReader(""), &stdout, io.Discard)

		if err != nil || code != 0 || stdout.String() != "via-target;via-filter;" {
			t.Fatalf("Pipe = %d, %v, and the commands saw %q", code, err, stdout.String())
		}
	})

	t.Run("runs the filter in outputDir while keeping the target in the caller's working directory", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		callerDir := t.TempDir()
		t.Chdir(callerDir)
		configDir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(configDir, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(exe, filepath.Join(configDir, "bin", "filter")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(configDir, "prog.txt"), []byte("rule"), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer

		code, err := Pipe(
			[]string{exe, "target-cwd"},
			[]string{"./bin/filter", "filter-file", "prog.txt"},
			configDir,
			strings.NewReader(""),
			&stdout,
			&stderr,
		)

		want := "file:rule:" + callerDir
		if err != nil || code != 0 || stdout.String() != want || stderr.String() != "" {
			t.Fatalf("Pipe = %d, %v, stdout %q, stderr %q; want stdout %q", code, err, stdout.String(), stderr.String(), want)
		}
	})

	t.Run("resolves a relative filter executable when outputDir is relative or dot without searching PATH", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		root := t.TempDir()
		t.Chdir(root)
		t.Setenv("PATH", "")
		if err := os.Symlink(exe, filepath.Join(root, "filter")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "prog.txt"), []byte("dot"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "sub", "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(exe, filepath.Join(root, "sub", "bin", "filter")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "sub", "prog.txt"), []byte("rel"), 0o644); err != nil {
			t.Fatal(err)
		}

		for _, tc := range []struct {
			name, outputDir, filterExe, want string
		}{
			{"dot outputDir with ./filter", ".", "./filter", "file:dot:out:in:x"},
			{"relative outputDir with ./bin/filter", "sub", "./bin/filter", "file:rel:out:in:x"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				code, err := Pipe(
					[]string{exe, "target", "0", "", "x"},
					[]string{tc.filterExe, "filter-file", "prog.txt"},
					tc.outputDir,
					strings.NewReader("in"),
					&stdout,
					&stderr,
				)
				if err != nil || code != 0 || stdout.String() != tc.want || stderr.String() != "" {
					t.Fatalf("Pipe = %d, %v, stdout %q, stderr %q; want %q", code, err, stdout.String(), stderr.String(), tc.want)
				}
			})
		}
	})

	t.Run("finds a filter in a relative PATH folder from via's own folder", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		t.Chdir(t.TempDir())
		for _, dir := range []string{"bin", "conf"} {
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(exe, filepath.Join("bin", "via-test-filter")); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", "bin")
		// Go refuses a relative PATH folder unless this setting allows it.
		t.Setenv("GODEBUG", "execerrdot=0")
		var stdout bytes.Buffer

		code, err := Pipe([]string{exe, "target", "0", "", "x"}, []string{"via-test-filter", "filter", "0", ""}, "conf", strings.NewReader("in"), &stdout, io.Discard)

		if err != nil || code != 0 || stdout.Len() == 0 {
			t.Fatalf("Pipe = %d, %v, stdout %q; want the filter in bin to run", code, err, stdout.String())
		}
	})

	t.Run("follows a symlink before the .. after it", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		root := t.TempDir()
		t.Chdir(root)
		if err := os.MkdirAll(filepath.Join(root, "real", "conf", "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "real", "other", "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		for link, to := range map[string]string{"real/conf/jump": "../other/sub", "real/other/jumped": exe, "conf": "real/conf", "deep": "real/conf/sub", "real/filter": exe, "real/conf/filter": exe} {
			if err := os.Symlink(to, filepath.Join(root, link)); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(root, "real", "conf", "prog.txt"), []byte("real"), 0o644); err != nil {
			t.Fatal(err)
		}

		for _, tc := range []struct{ target, outputDir, filter string }{
			{exe, "conf", "../filter"},
			{exe, "deep/..", "./filter"},
			{exe, filepath.Join(root, "conf"), "./jump/../jumped"},
			{"deep/../filter", "conf", "./filter"},
		} {
			var stdout, stderr bytes.Buffer
			code, err := Pipe([]string{tc.target, "target", "0", "", "x"}, []string{tc.filter, "filter-file", "prog.txt"}, tc.outputDir, strings.NewReader("in"), &stdout, &stderr)
			if err != nil || code != 0 || stdout.String() != "file:real:out:in:x" || stderr.String() != "" {
				t.Errorf("%+v: Pipe = %d, %v, stdout %q, stderr %q; want the files under real", tc, code, err, stdout.String(), stderr.String())
			}
		}
	})

	for _, tc := range []struct {
		name           string
		target, filter []string
		code           int
		stderr         string
	}{
		{"returns the target exit status over the filter exit status", []string{"target", "7", ""}, []string{"filter", "3", ""}, 7, ""},
		{"returns 128 plus signal when the target is signaled", []string{"target-signal"}, []string{"filter", "0", ""}, 128 + int(syscall.SIGTERM), ""},
		{"returns the filter exit status when the target exits 0 and the filter fails", []string{"target", "0", ""}, []string{"filter", "9", "parse error\n"}, 9, "parse error\n"},
		{"returns 128 plus signal when the target exits 0 and the filter is signaled", []string{"target", "0", ""}, []string{"filter-signal"}, 128 + int(syscall.SIGTERM), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exe := helper(t, "pipe", "0")
			var stderr bytes.Buffer

			code, err := Pipe(append([]string{exe}, tc.target...), append([]string{exe}, tc.filter...), t.TempDir(), strings.NewReader(""), io.Discard, &stderr)

			if err != nil || code != tc.code || stderr.String() != tc.stderr {
				t.Fatalf("Pipe = %d, %v, stderr %q; want %d, nil, %q", code, err, stderr.String(), tc.code, tc.stderr)
			}
		})
	}

	t.Run("delivers a broken pipe to a writing target when the filter exits early", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		var stderr bytes.Buffer

		code, err := Pipe(
			[]string{exe, "target-stream"},
			[]string{exe, "filter-quit", "9", "bad input\n"},
			t.TempDir(),
			strings.NewReader(""),
			io.Discard,
			&stderr,
		)

		if err != nil || (code != 128+int(syscall.SIGPIPE) && code != 42) || stderr.String() != "bad input\n" {
			t.Fatalf("Pipe = %d, %v, stderr %q; want broken pipe exit (141 or 42) with stderr", code, err, stderr.String())
		}
	})

	t.Run("a missing filter executable returns StartError without running the target", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		marker := filepath.Join(t.TempDir(), "target-ran")

		_, err := Pipe(
			[]string{exe, "target-touch", marker},
			[]string{"via-test-no-such-filter"},
			t.TempDir(),
			strings.NewReader(""),
			io.Discard,
			io.Discard,
		)

		var startErr *StartError
		if !errors.As(err, &startErr) || startErr.Executable != "via-test-no-such-filter" {
			t.Fatalf("Pipe error = %v; want StartError for via-test-no-such-filter", err)
		}
		if _, statErr := os.Stat(marker); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("target ran despite missing filter executable")
		}
	})

	t.Run("a target that cannot start returns StartError past a filter that never reads", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		target := filepath.Join(t.TempDir(), "target")
		if err := os.WriteFile(target, []byte("#!/via-test-no-such-interpreter\n"), 0o755); err != nil {
			t.Fatal(err)
		}

		start := time.Now()

		_, err := Pipe([]string{target}, []string{exe, "filter-stuck"}, t.TempDir(), strings.NewReader(""), io.Discard, io.Discard)

		if took := time.Since(start); took > 30*time.Second {
			t.Fatalf("Pipe took %v; want it to end the filter rather than wait for it", took)
		}
		var startErr *StartError
		if !errors.As(err, &startErr) || startErr.Executable != target {
			t.Fatalf("Pipe error = %v; want StartError for %s", err, target)
		}
	})

	t.Run("a missing target executable returns StartError without running the filter", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		marker := filepath.Join(t.TempDir(), "filter-ran")

		_, err := Pipe(
			[]string{"via-test-no-such-target"},
			[]string{exe, "filter-touch", marker},
			t.TempDir(),
			strings.NewReader(""),
			io.Discard,
			io.Discard,
		)

		var startErr *StartError
		if !errors.As(err, &startErr) || startErr.Executable != "via-test-no-such-target" {
			t.Fatalf("Pipe error = %v; want StartError for via-test-no-such-target", err)
		}
		if _, statErr := os.Stat(marker); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("filter ran despite missing target executable")
		}
	})
}

func TestExec(t *testing.T) {
	t.Run("replaces the process and keeps the target's exit status", func(t *testing.T) {
		exe := helper(t, "exec", "0")

		out, err := command(t, exe, exe, "pid").Output()

		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 7 || string(out) != "true" {
			t.Fatalf("Exec printed %q, %v; want true with exit 7", out, err)
		}
	})

	t.Run("lets a signal end the process itself", func(t *testing.T) {
		exe := helper(t, "exec", "0")

		err := command(t, exe, exe, "signal").Run()

		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("Exec = %v; want an end by SIGTERM", err)
		}
		if status := exit.Sys().(syscall.WaitStatus); !status.Signaled() || status.Signal() != syscall.SIGTERM {
			t.Fatalf("Exec = %v; want an end by SIGTERM", err)
		}
	})

	t.Run("keeps an ignored SIGINT and SIGHUP ignored", func(t *testing.T) {
		exe := helper(t, "exec", "0")
		signal.Ignore(syscall.SIGINT, syscall.SIGHUP)
		defer signal.Reset(syscall.SIGINT, syscall.SIGHUP)

		out, err := command(t, exe, exe, "ignored").Output()

		if err != nil || string(out) != "true" {
			t.Fatalf("Exec printed %q, %v; want true", out, err)
		}
	})

	t.Run("returns a StartError when the executable is missing", func(t *testing.T) {
		_, err := Exec([]string{"via-no-such-command"}, nil, nil, nil)

		var start *StartError
		if !errors.As(err, &start) || start.Executable != "via-no-such-command" {
			t.Fatalf("Exec = %v; want a StartError naming via-no-such-command", err)
		}
	})
}

// recorded stands in for a process, keeping each signal sent to it and refusing them all once it has ended.
type recorded struct {
	ended bool
	got   []os.Signal
}

func (r *recorded) Signal(s os.Signal) error {
	if r.ended {
		return os.ErrProcessDone
	}
	r.got = append(r.got, s)
	return nil
}

func TestPass(t *testing.T) {
	for _, tc := range []struct {
		name           string
		signal         os.Signal
		ended          bool
		target, filter []os.Signal
	}{
		{"SIGTERM goes to the target alone", syscall.SIGTERM, false, []os.Signal{syscall.SIGTERM}, nil},
		{"SIGHUP goes to the target alone", syscall.SIGHUP, false, []os.Signal{syscall.SIGHUP}, nil},
		{"SIGTERM goes to the filter once the target has ended", syscall.SIGTERM, true, nil, []os.Signal{syscall.SIGTERM}},
		{"SIGINT goes to neither", syscall.SIGINT, false, nil, nil},
		{"SIGINT goes to neither once the target has ended", syscall.SIGINT, true, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target, filter := &recorded{ended: tc.ended}, &recorded{}

			pass(tc.signal, target, filter)

			if !slices.Equal(target.got, tc.target) || !slices.Equal(filter.got, tc.filter) {
				t.Fatalf("target got %v and filter got %v; want %v and %v", target.got, filter.got, tc.target, tc.filter)
			}
		})
	}
}

func TestPipeSignal(t *testing.T) {
	reset := func() {
		// A caught signal is reset to its default in a child, so the helper ignores none of them even when go test runs under nohup.
		signal.Notify(make(chan os.Signal, 1), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	}
	for _, tc := range []struct {
		name, target string
		signal       syscall.Signal
		start        func()
		want         string
	}{
		{"passes SIGTERM to the target", "target-caught", syscall.SIGTERM, reset, syscall.SIGTERM.String()},
		{"passes SIGHUP to the target", "target-caught", syscall.SIGHUP, reset, syscall.SIGHUP.String()},
		{"outlives SIGINT", "target-trap", syscall.SIGINT, reset, "outlived"},
		{"outlives a SIGHUP it was started ignoring", "target-trap", syscall.SIGHUP, func() { signal.Ignore(syscall.SIGHUP) }, "outlived"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exe := helper(t, "pipe-signal", "0")
			tc.start()
			defer signal.Reset(syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

			out, err := command(t, exe, exe, tc.target, strconv.Itoa(int(tc.signal)), "filter", "0", "").Output()

			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 7 || string(out) != "filtered::"+tc.want {
				t.Fatalf("Pipe printed %q, %v; want %q with exit 7", out, err, "filtered::"+tc.want)
			}
		})
	}

	for _, tc := range []struct {
		name, want string
		signal     syscall.Signal
	}{
		{"passes SIGTERM to the filter once the target has exited", "passed on", syscall.SIGTERM},
		{"passes SIGHUP to the filter once the target has exited", "passed on", syscall.SIGHUP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exe := helper(t, "pipe-signal", "0")
			reset()
			defer signal.Reset(syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

			out, err := command(t, exe, exe, "target-touch", os.DevNull, "filter-late", strconv.Itoa(int(tc.signal))).Output()

			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 9 || string(out) != tc.want {
				t.Fatalf("Pipe printed %q, %v; want %q with exit 9", out, err, tc.want)
			}
		})
	}

	t.Run("passes the signal to a filter started before it arrived", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		filter := command(t, exe, "filter-stuck")
		input, err := filter.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		output, err := filter.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := filter.Start(); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(output, make([]byte, len("ready"))); err != nil {
			t.Fatal(err)
		}

		code := abandon(syscall.SIGTERM, filter, input, nil)

		if status := filter.ProcessState.Sys().(syscall.WaitStatus); code != 128+int(syscall.SIGTERM) || !status.Signaled() || status.Signal() != syscall.SIGTERM {
			t.Fatalf("abandon = %d with the filter %v; want %d and a signalled filter", code, filter.ProcessState, 128+int(syscall.SIGTERM))
		}
	})

	t.Run("passes a SIGINT caught while the target started", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		reset()
		defer signal.Reset(syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		signals := make(chan os.Signal, 1)
		signals <- syscall.SIGINT
		target := command(t, exe, "filter-stuck")

		if err := startPassing(signals, target); err != nil {
			t.Fatal(err)
		}

		code, err := exitCode(target.Wait())
		if err != nil || code != 128+int(syscall.SIGINT) {
			t.Fatalf("the target ended with %d, %v; want %d", code, err, 128+int(syscall.SIGINT))
		}
	})

	t.Run("catches no signal via was started ignoring", func(t *testing.T) {
		signal.Ignore(syscall.SIGINT, syscall.SIGHUP)
		defer signal.Reset(syscall.SIGINT, syscall.SIGHUP)

		signals := catchSignals()
		defer signal.Stop(signals)

		if !signal.Ignored(syscall.SIGINT) || !signal.Ignored(syscall.SIGHUP) {
			t.Fatal("catchSignals caught an ignored signal")
		}
	})

	t.Run("starts neither process once a signal has arrived", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		dir := t.TempDir()
		target, filter := filepath.Join(dir, "target"), filepath.Join(dir, "filter")
		signals := make(chan os.Signal, 1)
		signals <- syscall.SIGTERM

		code, err := pipe([]string{exe, "target-touch", target}, []string{exe, "filter-touch", filter}, dir, strings.NewReader(""), io.Discard, io.Discard, nil, signals)

		if err != nil || code != 128+int(syscall.SIGTERM) {
			t.Fatalf("pipe = %d, %v; want %d, nil", code, err, 128+int(syscall.SIGTERM))
		}
		for _, path := range []string{target, filter} {
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("%s ran: %v", filepath.Base(path), err)
			}
		}
	})

	t.Run("never tries to start a filter once a signal has arrived", func(t *testing.T) {
		exe := helper(t, "pipe", "0")
		filter := filepath.Join(t.TempDir(), "filter")
		if err := os.WriteFile(filter, []byte("not a program"), 0o755); err != nil {
			t.Fatal(err)
		}
		signals := make(chan os.Signal, 1)
		signals <- syscall.SIGTERM

		if code, err := pipe([]string{exe, "target"}, []string{filter}, ".", strings.NewReader(""), io.Discard, io.Discard, nil, signals); err != nil || code != 128+int(syscall.SIGTERM) {
			t.Fatalf("pipe = %d, %v; want %d, nil before the filter's start fails", code, err, 128+int(syscall.SIGTERM))
		}
	})
}

func TestUnrunnableFile(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad")
	if err := os.WriteFile(bad, []byte{0, 1, 2, 3}, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := helper(t, "echo", "0")
	starts := map[string]func() (int, error){
		"Run":  func() (int, error) { return Run([]string{bad}, strings.NewReader(""), io.Discard, io.Discard) },
		"Exec": func() (int, error) { return Exec([]string{bad}, strings.NewReader(""), io.Discard, io.Discard) },
		"Pipe's filter": func() (int, error) {
			return Pipe([]string{exe}, []string{bad}, ".", strings.NewReader(""), io.Discard, io.Discard)
		},
	}
	for name, start := range starts {
		t.Run(name+" refuses a file the system cannot run", func(t *testing.T) {
			_, err := start()

			var startErr *StartError
			if !errors.As(err, &startErr) || startErr.Executable != bad || !errors.Is(err, syscall.ENOEXEC) {
				t.Fatalf("err = %v, want a StartError for %s wrapping ENOEXEC", err, bad)
			}
		})
	}
}
