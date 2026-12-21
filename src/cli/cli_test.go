package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/whaaaley/via/src/run"
)

const configBody = `version = 1

[target.tool]
argv = ["tool", "--base"]
flags.out = ["--output", "{}"]
flags.quiet = ["--silent"]
`

type call struct {
	argv      []string
	output    []string
	outputDir string
	stdin     string
}

type result struct {
	code   int
	stdout string
	stderr string
	calls  []call
}

func invoke(t *testing.T, dir string, env map[string]string, runErr error, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	var calls []call
	code := Run(args, Env{
		Getwd:  in(dir),
		Getenv: func(key string) string { return env[key] },
		Stdin:  strings.NewReader("input"),
		Stdout: &stdout,
		Stderr: &stderr,
		Run: func(argv []string, stdin io.Reader, out, errOut io.Writer) (int, error) {
			input, _ := io.ReadAll(stdin)
			calls = append(calls, call{argv: argv, stdin: string(input)})
			if runErr != nil {
				return 0, runErr
			}
			io.WriteString(out, "target out")
			io.WriteString(errOut, "target err")
			return 5, nil
		},
		Pipe: func(argv, output []string, outputDir string, stdin io.Reader, out, errOut io.Writer) (int, error) {
			input, _ := io.ReadAll(stdin)
			calls = append(calls, call{argv: argv, output: output, outputDir: outputDir, stdin: string(input)})
			if runErr != nil {
				return 0, runErr
			}
			io.WriteString(out, "filtered out")
			io.WriteString(errOut, "target err")
			return 5, nil
		},
	})
	return result{code: code, stdout: stdout.String(), stderr: stderr.String(), calls: calls}
}

func in(dir string) func() (string, error) {
	return func() (string, error) { return dir, nil }
}

func project(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "via.toml"), []byte(configBody), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func refused(t *testing.T, got result, reason string) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(got.stderr, "\n"), "\n")
	if got.code != 2 || got.stdout != "" || len(got.calls) != 0 || len(lines) != 2 || !(strings.HasPrefix(lines[0], "via: ") || strings.HasPrefix(lines[0], "usage: via")) || !strings.Contains(lines[0], reason) || !strings.HasPrefix(lines[1], "next: ") {
		t.Fatalf("got exit %d, stdout %q, stderr %q, %d calls; want exit 2 with a reason naming %q and a next: line", got.code, got.stdout, got.stderr, len(got.calls), reason)
	}
}

func TestHelp(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, usage, heading := strings.Cut(strings.ReplaceAll(string(readme), "\r\n", "\n"), "\n## Usage\n")
	_, block, opened := strings.Cut(usage, "\n```\n")
	block, _, closed := strings.Cut(block, "\n```\n")
	if !heading || !opened || !closed {
		t.Fatal("README.md has no Usage section holding a fenced block")
	}
	block += "\n"
	for _, arg := range []string{"help", "--help"} {
		t.Run("prints the README's Usage page for "+arg, func(t *testing.T) {
			got := invoke(t, t.TempDir(), nil, nil, arg)

			if got.code != 0 || got.stdout != block || got.stderr != "" {
				t.Fatalf("exit %d, stderr %q, stdout differs from the README's Usage block:\n%s", got.code, got.stderr, got.stdout)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	for _, arg := range []string{"--version", "-v"} {
		t.Run("prints the build's version for "+arg, func(t *testing.T) {
			got := invoke(t, t.TempDir(), nil, nil, arg)

			if got.code != 0 || got.stdout != "via (devel)\n" || got.stderr != "" {
				t.Fatalf("exit %d, stdout %q, stderr %q", got.code, got.stdout, got.stderr)
			}
		})
	}
}

func TestRunsTheTarget(t *testing.T) {
	t.Run("runs the mapped argv with stdio and exit status passed through", func(t *testing.T) {
		got := invoke(t, project(t), nil, nil, "tool", "--quiet", "--out", "a", "--", "x")

		want := []call{{argv: []string{"tool", "--base", "--silent", "--output", "a", "x"}, stdin: "input"}}
		if got.code != 5 || got.stdout != "target out" || got.stderr != "target err" || !reflect.DeepEqual(got.calls, want) {
			t.Fatalf("got %#v", got)
		}
	})

	t.Run("--config reads the named file over ./via.toml", func(t *testing.T) {
		other := t.TempDir()
		path := filepath.Join(other, "other.toml")
		if err := os.WriteFile(path, []byte("version = 1\n[target.tool]\nargv = [\"other\"]\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		got := invoke(t, project(t), nil, nil, "--config", path, "tool")

		want := []call{{argv: []string{"other"}, stdin: "input"}}
		if got.code != 5 || !reflect.DeepEqual(got.calls, want) {
			t.Fatalf("got %#v", got)
		}
	})

	t.Run("the XDG config is read when the folder has none", func(t *testing.T) {
		xdg := t.TempDir()
		if err := os.MkdirAll(filepath.Join(xdg, "via"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(xdg, "via", "via.toml"), []byte(configBody), 0o644); err != nil {
			t.Fatal(err)
		}

		got := invoke(t, t.TempDir(), map[string]string{"XDG_CONFIG_HOME": xdg}, nil, "tool")

		if len(got.calls) != 1 {
			t.Fatalf("got %#v; want one call", got)
		}
	})

	t.Run("--dry-run prints one argument per line and runs nothing", func(t *testing.T) {
		got := invoke(t, project(t), nil, nil, "--dry-run", "tool", "--out", "a b", "--", "x")

		if got.code != 0 || got.stdout != "tool\n--base\n--output\na b\nx\n" || got.stderr != "" || len(got.calls) != 0 {
			t.Fatalf("got %#v", got)
		}
	})

	t.Run("runs a target with output through Pipe using the config folder", func(t *testing.T) {
		dir := t.TempDir()
		body := "version = 1\n[target.tool]\nargv = [\"tool\", \"--json\"]\noutput = [\"jq\", \"-r\", \"-f\", \"tool.jq\"]\n"
		if err := os.WriteFile(filepath.Join(dir, "via.toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}

		got := invoke(t, dir, nil, nil, "tool")

		want := []call{{
			argv:      []string{"tool", "--json"},
			output:    []string{"jq", "-r", "-f", "tool.jq"},
			outputDir: dir + string(filepath.Separator),
			stdin:     "input",
		}}
		if got.code != 5 || got.stdout != "filtered out" || got.stderr != "target err" || !reflect.DeepEqual(got.calls, want) {
			t.Fatalf("got %#v; want calls %#v", got, want)
		}
	})

	t.Run("--dry-run on a target with output prints | and the filter argv", func(t *testing.T) {
		dir := t.TempDir()
		body := "version = 1\n[target.tool]\nargv = [\"tool\", \"--json\"]\noutput = [\"jq\", \"-r\", \"a\\nb\", \"|\"]\n"
		if err := os.WriteFile(filepath.Join(dir, "via.toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}

		got := invoke(t, dir, nil, nil, "--dry-run", "tool")

		want := "tool\n--json\n|\njq\n-r\n\"a\\nb\"\n\"|\"\n"
		if got.code != 0 || got.stdout != want || got.stderr != "" || len(got.calls) != 0 {
			t.Fatalf("got %#v; want stdout %q", got, want)
		}
	})
}

func TestTargetHelp(t *testing.T) {
	t.Run("prints target, config, argv and sorted flags with Go quoting", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "my project")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "via.toml")
		body := `version = 1

[target.tool]
argv = ["tool", "a \"b\""]
flags.quiet = ["--silent"]
flags.out = ["--output", "a \"{}\""]
flags.header = ["--header", "{}"]
`
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}

		got := invoke(t, dir, nil, nil, "tool", "--help")

		want := "target tool\n" +
			"config " + strconv.Quote(path) + "\n" +
			"argv \"tool\" \"a \\\"b\\\"\"\n" +
			"flag header value \"--header\" \"{}\"\n" +
			"flag out value \"--output\" \"a \\\"{}\\\"\"\n" +
			"flag quiet boolean \"--silent\"\n"
		if got.code != 0 || got.stdout != want || got.stderr != "" || len(got.calls) != 0 {
			t.Fatalf("got exit %d, stderr %q, %d calls, stdout:\n%s\nwant:\n%s", got.code, got.stderr, len(got.calls), got.stdout, want)
		}
	})

	t.Run("prints target, config and argv when the target maps no flags", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "via.toml")
		if err := os.WriteFile(path, []byte("version = 1\n[target.bare]\nargv = [\"bare\"]\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		got := invoke(t, dir, nil, nil, "bare", "--help")

		want := "target bare\nconfig " + strconv.Quote(path) + "\nargv \"bare\"\n"
		if got.code != 0 || got.stdout != want || got.stderr != "" || len(got.calls) != 0 {
			t.Fatalf("got %#v; want stdout %q", got, want)
		}
	})

	t.Run("--dry-run prints the same target mapping without running the target", func(t *testing.T) {
		dir := project(t)
		path := filepath.Join(dir, "via.toml")

		got := invoke(t, dir, nil, nil, "--dry-run", "tool", "--help")

		want := "target tool\n" +
			"config " + strconv.Quote(path) + "\n" +
			"argv \"tool\" \"--base\"\n" +
			"flag out value \"--output\" \"{}\"\n" +
			"flag quiet boolean \"--silent\"\n"
		if got.code != 0 || got.stdout != want || got.stderr != "" || len(got.calls) != 0 {
			t.Fatalf("got %#v; want stdout %q", got, want)
		}
	})

	t.Run("--config reads and prints the passed config path", func(t *testing.T) {
		other := t.TempDir()
		path := filepath.Join(other, "other.toml")
		if err := os.WriteFile(path, []byte("version = 1\n[target.tool]\nargv = [\"other\"]\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		got := invoke(t, project(t), nil, nil, "--config", path, "tool", "--help")

		want := "target tool\nconfig " + strconv.Quote(path) + "\nargv \"other\"\n"
		if got.code != 0 || got.stdout != want || got.stderr != "" || len(got.calls) != 0 {
			t.Fatalf("got %#v; want stdout %q", got, want)
		}
	})

	t.Run("--help after -- is passed through to the target", func(t *testing.T) {
		got := invoke(t, project(t), nil, nil, "tool", "--", "--help")

		want := []call{{argv: []string{"tool", "--base", "--help"}, stdin: "input"}}
		if got.code != 5 || !reflect.DeepEqual(got.calls, want) {
			t.Fatalf("got %#v; want calls %#v", got, want)
		}
	})

	t.Run("--help beside another flag is refused as an unmapped flag", func(t *testing.T) {
		for _, args := range [][]string{{"tool", "--quiet", "--help"}, {"tool", "--help", "--quiet"}} {
			refused(t, invoke(t, project(t), nil, nil, args...), "via: target tool has no flag --help")
		}
	})

	t.Run("--dry-run quotes an argument its line would not hold as itself", func(t *testing.T) {
		got := invoke(t, project(t), nil, nil, "--dry-run", "tool", "--", "a\nb", "c\rd", `"e"`, "|", `f "g" | h`, "")

		want := "tool\n--base\n\"a\\nb\"\n\"c\\rd\"\n\"\\\"e\\\"\"\n\"|\"\nf \"g\" | h\n\n"
		if got.code != 0 || got.stdout != want {
			t.Fatalf("got exit %d, stdout %q; want %q", got.code, got.stdout, want)
		}
	})

	t.Run("prints the output line after argv when the target sets output", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "via.toml")
		body := `version = 1

[target.tool]
argv = ["tool", "--json"]
output = ["jq", "-r", "-f", "my filter.jq"]
flags.quiet = ["--silent"]
`
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}

		got := invoke(t, dir, nil, nil, "tool", "--help")

		want := "target tool\n" +
			"config " + strconv.Quote(path) + "\n" +
			"argv \"tool\" \"--json\"\n" +
			"output \"jq\" \"-r\" \"-f\" \"my filter.jq\"\n" +
			"flag quiet boolean \"--silent\"\n"
		if got.code != 0 || got.stdout != want || got.stderr != "" || len(got.calls) != 0 {
			t.Fatalf("got %#v; want stdout %q", got, want)
		}
	})

	t.Run("an unknown target with --help is refused", func(t *testing.T) {
		refused(t, invoke(t, project(t), nil, nil, "other", "--help"), "via: no target other in")
	})
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestFailedWrites(t *testing.T) {
	dir := project(t)
	for _, args := range [][]string{{"help"}, {"--help"}, {"--dry-run", "tool"}, {"tool", "--help"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var stderr bytes.Buffer

			code := Run(args, Env{Getwd: in(dir), Getenv: func(string) string { return "" }, Stdout: failingWriter{}, Stderr: &stderr})

			if code != 2 || !strings.HasPrefix(stderr.String(), "via: cannot write output: disk full\nnext: ") {
				t.Fatalf("got exit %d, stderr %q; want exit 2 naming the failed write", code, stderr.String())
			}
		})
	}
}

// A process rather than a writer, since the Go runtime dies of SIGPIPE only for a write to the real stdout or stderr.
func TestClosedPipe(t *testing.T) {
	// The parent's process id marks the child, so a marker left in the environment cannot end the test run itself.
	if pid, args, _ := strings.Cut(os.Getenv("VIA_CLOSED_PIPE"), " "); pid == strconv.Itoa(os.Getppid()) {
		os.Exit(Run([]string{args}, Env{Stdout: os.Stdout, Stderr: os.Stderr}))
	}
	for _, tc := range []struct {
		name, arg, stderr string
		closeStderr       bool
	}{
		{"output", "help", "via: cannot write output: ", false},
		{"refusal", "--bogus", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			read, write, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			read.Close()
			defer write.Close()
			var stderr bytes.Buffer
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestClosedPipe$")
			cmd.Env = append(os.Environ(), "VIA_CLOSED_PIPE="+strconv.Itoa(os.Getpid())+" "+tc.arg)
			cmd.Stdout, cmd.Stderr = write, &stderr
			if tc.closeStderr {
				cmd.Stdout, cmd.Stderr = nil, write
			}

			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			_ = cmd.Wait()

			if code := cmd.ProcessState.ExitCode(); code != 2 || !strings.HasPrefix(stderr.String(), tc.stderr) {
				t.Fatalf("got %v, stderr %q; want exit 2 and stderr starting %q", cmd.ProcessState, stderr.String(), tc.stderr)
			}
		})
	}
}

func TestRefusals(t *testing.T) {
	t.Run("an empty --config path is refused before any search", func(t *testing.T) {
		var stderr bytes.Buffer
		// With no via.toml in the folder, any search has to ask for the XDG config folder.
		getenv := func(key string) string {
			t.Errorf("via searched for a config, reading %s", key)
			return ""
		}

		code := Run([]string{"--config", "", "tool"}, Env{Getwd: in(t.TempDir()), Getenv: getenv, Stderr: &stderr})

		if code != 2 || !strings.HasPrefix(stderr.String(), "via: --config needs a path\nnext: ") {
			t.Fatalf("got exit %d, stderr %q; want exit 2 refusing the empty path", code, stderr.String())
		}
	})

	t.Run("no arguments prints the usage line", func(t *testing.T) {
		refused(t, invoke(t, project(t), nil, nil), "usage: via")
	})

	t.Run("an unknown option before the name prints the usage line", func(t *testing.T) {
		refused(t, invoke(t, project(t), nil, nil, "--verbose", "tool"), "usage: via")
	})

	t.Run("--dry-run with no name prints the usage line", func(t *testing.T) {
		refused(t, invoke(t, project(t), nil, nil, "--dry-run"), "usage: via")
	})

	t.Run("--config with no path", func(t *testing.T) {
		refused(t, invoke(t, project(t), nil, nil, "--config"), "via: --config needs a path")
	})

	t.Run("an unknown current folder stops only the search for a config", func(t *testing.T) {
		path := filepath.Join(project(t), "via.toml")
		for _, c := range []struct {
			args []string
			code int
			err  string
		}{
			{[]string{"help"}, 0, ""},
			{[]string{"--config", path, "--dry-run", "tool"}, 0, ""},
			{[]string{"--dry-run", "tool"}, 2, "via: cannot find the current folder: gone\nnext: "},
		} {
			var stdout, stderr bytes.Buffer

			code := Run(c.args, Env{Getwd: func() (string, error) { return "", errors.New("gone") }, Getenv: func(string) string { return "" }, Stdout: &stdout, Stderr: &stderr})

			if code != c.code || !strings.HasPrefix(stderr.String(), c.err) || (stdout.Len() > 0) != (code == 0) {
				t.Errorf("%q: got exit %d, stdout %q, stderr %q; want exit %d, stderr starting %q", c.args, code, stdout.String(), stderr.String(), c.code, c.err)
			}
		}
	})

	t.Run("a name no target can have", func(t *testing.T) {
		for _, name := range []string{"", "a.b", "a b", "Tool", "1st"} {
			got := invoke(t, project(t), nil, nil, name)
			refused(t, got, "via: no target "+name+" in ")
			if want := "\nnext: use another target, since a target name must be lowercase letters, digits and -, starting with a letter\n"; !strings.HasSuffix(got.stderr, want) {
				t.Errorf("%q: got stderr %q, want it to end %q", name, got.stderr, want)
			}
		}
	})

	t.Run("help beside an option points at via help, since no target can have the name", func(t *testing.T) {
		got := invoke(t, project(t), nil, nil, "--dry-run", "help")
		refused(t, got, "via: no target help in ")
		if want := "\nnext: run via help alone for the usage page, or use another target, since no target may be named help\n"; !strings.HasSuffix(got.stderr, want) {
			t.Errorf("got stderr %q, want it to end %q", got.stderr, want)
		}
	})

	t.Run("a line break in a name or flag stays inside its line", func(t *testing.T) {
		refused(t, invoke(t, project(t), nil, nil, "a\nb"), `via: no target a\nb in `)
		refused(t, invoke(t, project(t), nil, nil, "tool", "--c\r\nd"), `has no flag --c\r\nd`)
	})

	t.Run("no config found", func(t *testing.T) {
		refused(t, invoke(t, t.TempDir(), map[string]string{"XDG_CONFIG_HOME": t.TempDir()}, nil, "tool"), "via: no via.toml")
	})

	for _, c := range []struct{ name, config, want string }{
		{"an invalid config", "version = 2\n", "version 2"},
		{"a target with an empty output", "version = 1\n[target.tool]\nargv = [\"tool\"]\noutput = []\n", "output"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "via.toml"), []byte(c.config), 0o644); err != nil {
				t.Fatal(err)
			}

			refused(t, invoke(t, dir, nil, nil, "tool"), c.want)
		})
	}

	t.Run("a target mapping a flag named help", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "via.toml")
		if err := os.WriteFile(path, []byte("version = 1\n[target.tool]\nargv = [\"tool\"]\nflags.help = [\"-h\"]\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		refused(t, invoke(t, dir, nil, nil, "tool"), "via: "+path+": target tool may not map a flag named help")
	})

	t.Run("a target named help, in every form that reads the config", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "via.toml")
		if err := os.WriteFile(path, []byte("version = 1\n[target.help]\nargv = [\"tool\"]\n[target.tool]\nargv = [\"tool\"]\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		want := "via: " + path + ": no target may be named help, since via help prints the usage page\nnext: fix the config file, then run via again\n"
		for _, args := range [][]string{{"tool"}, {"--dry-run", "help"}, {"--config", path, "help"}, {"help", "--help"}} {
			got := invoke(t, dir, nil, nil, args...)
			refused(t, got, "no target may be named help")
			if got.stderr != want {
				t.Errorf("%q: got stderr %q, want %q", args, got.stderr, want)
			}
		}
		for _, arg := range []string{"help", "--help"} {
			if got := invoke(t, dir, nil, nil, arg); got.code != 0 || got.stdout != page || got.stderr != "" {
				t.Errorf("%s: got exit %d, stdout %q, stderr %q; want the usage page", arg, got.code, got.stdout, got.stderr)
			}
		}
	})

	t.Run("an unknown target", func(t *testing.T) {
		refused(t, invoke(t, project(t), nil, nil, "other"), "via: no target other in")
	})

	t.Run("an unmapped flag", func(t *testing.T) {
		got := invoke(t, project(t), nil, nil, "tool", "--verbose")
		refused(t, got, "via: target tool has no flag --verbose")
		if !strings.Contains(got.stderr, "next: run via tool --help to see the target's flags, and put positional arguments after --\n") {
			t.Fatalf("stderr = %q; want target help hint", got.stderr)
		}
	})

	t.Run("a value flag with no value", func(t *testing.T) {
		refused(t, invoke(t, project(t), nil, nil, "tool", "--out"), "via: flag --out needs a value")
	})

	t.Run("a value given to a boolean flag", func(t *testing.T) {
		refused(t, invoke(t, project(t), nil, nil, "tool", "--quiet=yes"), "via: flag --quiet takes no value")
	})

	t.Run("an executable that cannot start", func(t *testing.T) {
		got := invoke(t, project(t), nil, errors.New("not found"), "tool")

		lines := strings.Split(strings.TrimSuffix(got.stderr, "\n"), "\n")
		if got.code != 2 || len(lines) != 2 || lines[0] != "via: cannot run tool: not found" || !strings.HasPrefix(lines[1], "next: ") {
			t.Fatalf("got %#v", got)
		}
	})

	t.Run("a command that is there but cannot start", func(t *testing.T) {
		// A script whose interpreter is missing fails to start with the same error as a missing file.
		for _, cause := range []error{syscall.ENOENT, syscall.EACCES, &exec.Error{Name: "tool", Err: syscall.EISDIR}} {
			dir := project(t)
			got := invoke(t, dir, nil, &run.StartError{Executable: "tool", Err: cause}, "tool")
			want := "via: cannot run tool: " + cause.Error() + "\nnext: fix the command in " + filepath.Join(dir, "via.toml") + " or the arguments given to it\n"
			if got.code != 2 || got.stdout != "" || got.stderr != want {
				t.Errorf("got exit %d, stdout %q, stderr %q; want exit 2 and stderr %q", got.code, got.stdout, got.stderr, want)
			}
		}
	})

	t.Run("a filter executable that cannot start names the filter", func(t *testing.T) {
		dir := t.TempDir()
		body := "version = 1\n[target.tool]\nargv = [\"tool\"]\noutput = [\"missing-jq\"]\n"
		if err := os.WriteFile(filepath.Join(dir, "via.toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}

		got := invoke(t, dir, nil, &run.StartError{Executable: "missing-jq", Err: &exec.Error{Name: "missing-jq", Err: exec.ErrNotFound}}, "tool")

		lines := strings.Split(strings.TrimSuffix(got.stderr, "\n"), "\n")
		if got.code != 2 || len(lines) != 2 || !strings.HasPrefix(lines[0], "via: cannot run missing-jq: ") || !strings.HasPrefix(lines[1], "next: install missing-jq or fix the command in ") {
			t.Fatalf("got %#v", got)
		}
	})
}
