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
	case "touch":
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
		// Go ends a program whose every goroutine is blocked, so a bare select would not stay stuck.
		time.Sleep(time.Minute)
	case "name":
		input, _ := io.ReadAll(os.Stdin)
		os.Stdout.WriteString(string(input) + os.Args[0] + ";")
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

func helper(t *testing.T, mode string) string {
	t.Helper()
	t.Setenv("VIA_HELPER", mode)
	t.Setenv("VIA_HELPER_LIVE", t.TempDir())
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

// ended is how a target and its filter ended, and what they printed.
type ended struct {
	code        int
	out, errOut string
	err         error
}

// through pipes the target into the filter, which runs in dir, with "in" on the target's stdin.
func through(target, filter []string, dir string) ended {
	var stdout, stderr bytes.Buffer
	code, err := Pipe(target, filter, dir, strings.NewReader("in"), &stdout, &stderr)
	return ended{code, stdout.String(), stderr.String(), err}
}

func TestRun(t *testing.T) {
	t.Run("gives the target the name it was called by", func(t *testing.T) {
		aliases(t, helper(t, "pipe"), "via-target")
		var stdout bytes.Buffer

		if code, err := Run([]string{"via-target", "name"}, strings.NewReader(""), &stdout, io.Discard); err != nil || code != 0 || stdout.String() != "via-target;" {
			t.Fatalf("Run = %d, %v, and the target saw %q", code, err, stdout.String())
		}
	})

	for _, tc := range []struct {
		name string
		args []string
		want ended
	}{
		{"passes stdin, stdout, stderr, arguments and the exit status through", []string{"target", "7", "err", "a b", "c"}, ended{code: 7, out: "out:in:a b,c", errOut: "err"}},
		{"a signal exit is 128 plus the signal number", []string{"target-signal"}, ended{code: 128 + int(syscall.SIGTERM), out: "partial"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code, err := Run(append([]string{helper(t, "pipe")}, tc.args...), strings.NewReader("in"), &stdout, &stderr)

			if got := (ended{code, stdout.String(), stderr.String(), err}); got != tc.want {
				t.Fatalf("Run = %+v; want %+v", got, tc.want)
			}
		})
	}
}

func TestPipe(t *testing.T) {
	t.Run("pipes target stdout to filter stdin and passes stdin and both stderrs through", func(t *testing.T) {
		exe := helper(t, "pipe")

		got := through([]string{exe, "target", "0", "terr\n", "a b"}, []string{exe, "filter", "0", "ferr\n", "f1"}, t.TempDir())

		if got.err != nil || got.code != 0 || got.out != "filtered:f1:out:in:a b" || !strings.Contains(got.errOut, "terr\n") || !strings.Contains(got.errOut, "ferr\n") {
			t.Fatalf("Pipe = %+v", got)
		}
	})

	t.Run("gives the target and filter the names they were called by", func(t *testing.T) {
		aliases(t, helper(t, "pipe"), "via-target", "via-filter")

		got := through([]string{"via-target", "name"}, []string{"via-filter", "name"}, ".")

		if want := (ended{out: "invia-target;via-filter;"}); got != want {
			t.Fatalf("Pipe = %+v; want %+v", got, want)
		}
	})

	t.Run("finds a filter in a relative PATH folder from via's own folder", func(t *testing.T) {
		exe := helper(t, "pipe")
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

		if got := through([]string{exe, "target", "0", ""}, []string{"via-test-filter", "filter", "0", ""}, "conf"); got.err != nil || got.code != 0 || got.out == "" {
			t.Fatalf("Pipe = %+v; want the filter in bin to run", got)
		}
	})

	t.Run("looks a filter up from outputDir without PATH, and follows a symlink before the .. after it", func(t *testing.T) {
		exe := helper(t, "pipe")
		root, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Chdir(root)
		t.Setenv("PATH", "")
		for _, dir := range []string{"conf/sub", "other/sub"} {
			if err := os.MkdirAll(filepath.Join("real", dir), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for link, to := range map[string]string{"real/conf/jump": "../other/sub", "real/other/jumped": exe, "conf": "real/conf", "deep": "real/conf/sub", "real/filter": exe, "real/conf/filter": exe} {
			if err := os.Symlink(to, link); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile("real/conf/prog.txt", []byte("real"), 0o644); err != nil {
			t.Fatal(err)
		}

		for _, tc := range []struct{ target, outputDir, filter string }{
			{exe, "conf", "../filter"},
			{exe, "conf", "./filter"},
			{exe, "deep/..", "./filter"},
			{exe, filepath.Join(root, "conf"), "./jump/../jumped"},
			{"deep/../filter", "conf", "./filter"},
		} {
			got := through([]string{tc.target, "target", "0", "", "x"}, []string{tc.filter, "filter-file", "prog.txt"}, tc.outputDir)
			if want := (ended{out: "file:real:out:in:x"}); got != want {
				t.Errorf("%+v: Pipe = %+v; want the files under real", tc, got)
			}
		}

		t.Chdir("real/conf")
		got := through([]string{exe, "target-cwd"}, []string{"./filter", "filter-file", "prog.txt"}, ".")
		if want := (ended{out: "file:real:" + filepath.Join(root, "real", "conf")}); got != want {
			t.Errorf("Pipe = %+v; want %+v", got, want)
		}
		t.Chdir(root)
		got = through([]string{exe, "target-cwd"}, []string{"./filter", "filter-file", "prog.txt"}, "conf")
		if want := (ended{out: "file:real:" + root}); got != want {
			t.Errorf("Pipe = %+v; want the target in the caller's folder", got)
		}
	})

	for _, tc := range []struct {
		name           string
		target, filter []string
		want           ended
	}{
		{"returns the target exit status over the filter exit status", []string{"target", "7", ""}, []string{"filter", "3", ""}, ended{code: 7, out: "filtered::out:in:"}},
		{"returns 128 plus signal when the target is signaled", []string{"target-signal"}, []string{"filter", "0", ""}, ended{code: 128 + int(syscall.SIGTERM), out: "filtered::partial"}},
		{"returns the filter exit status when the target exits 0 and the filter fails", []string{"target", "0", ""}, []string{"filter", "9", "parse error\n"}, ended{code: 9, out: "filtered::out:in:", errOut: "parse error\n"}},
		{"returns 128 plus signal when the target exits 0 and the filter is signaled", []string{"target", "0", ""}, []string{"filter-signal"}, ended{code: 128 + int(syscall.SIGTERM)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exe := helper(t, "pipe")

			if got := through(append([]string{exe}, tc.target...), append([]string{exe}, tc.filter...), t.TempDir()); got != tc.want {
				t.Fatalf("Pipe = %+v; want %+v", got, tc.want)
			}
		})
	}

	t.Run("delivers a broken pipe to a writing target when the filter exits early", func(t *testing.T) {
		exe := helper(t, "pipe")

		got := through([]string{exe, "target-stream"}, []string{exe, "filter-quit", "9", "bad input\n"}, t.TempDir())

		if got.err != nil || (got.code != 128+int(syscall.SIGPIPE) && got.code != 42) || got.errOut != "bad input\n" {
			t.Fatalf("Pipe = %+v; want broken pipe exit (141 or 42) with stderr", got)
		}
	})

	for _, missing := range []string{"target", "filter"} {
		t.Run("a missing "+missing+" executable returns StartError and runs nothing", func(t *testing.T) {
			exe := helper(t, "pipe")
			marker := filepath.Join(t.TempDir(), "ran")
			target, filter := []string{"via-test-missing"}, []string{exe, "touch", marker}
			if missing == "filter" {
				target, filter = filter, target
			}

			err := through(target, filter, t.TempDir()).err

			var startErr *StartError
			if !errors.As(err, &startErr) || startErr.Executable != "via-test-missing" {
				t.Fatalf("Pipe error = %v; want StartError for via-test-missing", err)
			}
			if _, statErr := os.Stat(marker); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatal("the other command ran")
			}
		})
	}

	t.Run("a target that cannot start returns StartError past a filter that never reads", func(t *testing.T) {
		exe := helper(t, "pipe")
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
}

func TestExec(t *testing.T) {
	t.Run("replaces the process and keeps the target's exit status", func(t *testing.T) {
		exe := helper(t, "exec")

		out, err := command(t, exe, exe, "pid").Output()

		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 7 || string(out) != "true" {
			t.Fatalf("Exec printed %q, %v; want true with exit 7", out, err)
		}
	})

	t.Run("lets a signal end the process itself", func(t *testing.T) {
		exe := helper(t, "exec")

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
		exe := helper(t, "exec")
		signal.Ignore(syscall.SIGINT, syscall.SIGHUP)
		defer signal.Reset(syscall.SIGINT, syscall.SIGHUP)

		out, err := command(t, exe, exe, "ignored").Output()

		if err != nil || string(out) != "true" {
			t.Fatalf("Exec printed %q, %v; want true", out, err)
		}
	})
}

func TestPipeSignal(t *testing.T) {
	reset := func() {
		// A caught signal is reset to its default in a child, so the helper ignores none of them even when go test runs under nohup.
		signal.Notify(make(chan os.Signal, 1), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	}
	filter := []string{"filter", "0", ""}
	for _, tc := range []struct {
		name           string
		target, filter []string
		ignored        bool
		code           int
		want           string
	}{
		{"passes SIGTERM to the target", []string{"target-caught", "15"}, filter, false, 7, "filtered::" + syscall.SIGTERM.String()},
		{"passes SIGHUP to the target", []string{"target-caught", "1"}, filter, false, 7, "filtered::" + syscall.SIGHUP.String()},
		{"outlives SIGINT", []string{"target-trap", "2"}, filter, false, 7, "filtered::outlived"},
		{"outlives a SIGHUP it was started ignoring", []string{"target-trap", "1"}, filter, true, 7, "filtered::outlived"},
		{"passes SIGTERM to the filter once the target has exited", []string{"touch", os.DevNull}, []string{"filter-late", "15"}, false, 9, "passed on"},
		{"passes SIGHUP to the filter once the target has exited", []string{"touch", os.DevNull}, []string{"filter-late", "1"}, false, 9, "passed on"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exe := helper(t, "pipe-signal")
			reset()
			if tc.ignored {
				signal.Ignore(syscall.SIGHUP)
			}
			defer signal.Reset(syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

			out, err := command(t, exe, slices.Concat([]string{exe}, tc.target, tc.filter)...).Output()

			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != tc.code || string(out) != tc.want {
				t.Fatalf("Pipe printed %q, %v; want %q with exit %d", out, err, tc.want, tc.code)
			}
		})
	}

	t.Run("passes the signal to a filter started before it arrived", func(t *testing.T) {
		exe := helper(t, "pipe")
		filter := command(t, exe, "filter-stuck")
		input, err := filter.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := filter.Start(); err != nil {
			t.Fatal(err)
		}

		code := abandon(syscall.SIGTERM, filter, input, nil)

		if status := filter.ProcessState.Sys().(syscall.WaitStatus); code != 128+int(syscall.SIGTERM) || !status.Signaled() || status.Signal() != syscall.SIGTERM {
			t.Fatalf("abandon = %d with the filter %v; want %d and a signalled filter", code, filter.ProcessState, 128+int(syscall.SIGTERM))
		}
	})

	t.Run("passes a SIGINT caught while the target started", func(t *testing.T) {
		exe := helper(t, "pipe")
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

	t.Run("keeps SIGINT from a filter that outlives its target", func(t *testing.T) {
		exe := helper(t, "pipe")
		reset()
		defer signal.Reset(syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		signals := make(chan os.Signal, 2)
		signals <- syscall.SIGINT
		signals <- syscall.SIGTERM
		filter := command(t, exe, "filter-stuck")
		if err := filter.Start(); err != nil {
			t.Fatal(err)
		}

		if code, err := exitCode(waitPassing(signals, filter)); err != nil || code != 128+int(syscall.SIGTERM) {
			t.Fatalf("the filter ended with %d, %v; want %d", code, err, 128+int(syscall.SIGTERM))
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

	t.Run("tries to start neither process once a signal has arrived", func(t *testing.T) {
		exe := helper(t, "pipe")
		dir := t.TempDir()
		ran, unrunnable := filepath.Join(dir, "ran"), filepath.Join(dir, "filter")
		if err := os.WriteFile(unrunnable, []byte("not a program"), 0o755); err != nil {
			t.Fatal(err)
		}
		signals := make(chan os.Signal, 1)
		signals <- syscall.SIGTERM

		code, err := pipe([]string{exe, "touch", ran}, []string{unrunnable}, dir, nil, io.Discard, io.Discard, nil, signals)

		if _, statErr := os.Stat(ran); err != nil || code != 128+int(syscall.SIGTERM) || !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("pipe = %d, %v, and the target's file: %v; want %d, nil and no file", code, err, statErr, 128+int(syscall.SIGTERM))
		}
	})
}

func TestStartErrors(t *testing.T) {
	unrunnable := filepath.Join(t.TempDir(), "bad")
	if err := os.WriteFile(unrunnable, []byte{0, 1, 2, 3}, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := helper(t, "pipe")
	for name, start := range map[string]func(argv []string) (int, error){
		"Run":           func(argv []string) (int, error) { return Run(argv, nil, io.Discard, io.Discard) },
		"Exec":          func(argv []string) (int, error) { return Exec(argv, nil, io.Discard, io.Discard) },
		"Pipe's filter": func(argv []string) (int, error) { return Pipe([]string{exe}, argv, ".", nil, io.Discard, io.Discard) },
	} {
		for command, cause := range map[string]error{unrunnable: syscall.ENOEXEC, "via-no-such-command": exec.ErrNotFound} {
			t.Run(name+" names "+filepath.Base(command), func(t *testing.T) {
				_, err := start([]string{command})

				var startErr *StartError
				if !errors.As(err, &startErr) || startErr.Executable != command || !errors.Is(err, cause) {
					t.Fatalf("err = %v, want a StartError for %s wrapping %v", err, command, cause)
				}
			})
		}
	}
}
