package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const configBody = `version = 1

[target.tool]
argv = ["tool", "--base"]
flags.out = ["--output", "{}"]
flags.quiet = ["--silent"]
`

type call struct {
	argv  []string
	stdin string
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
		Dir:    dir,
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
	})
	return result{code: code, stdout: stdout.String(), stderr: stderr.String(), calls: calls}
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
	_, usage, _ := strings.Cut(string(readme), "\n## Usage\n")
	_, block, _ := strings.Cut(usage, "```\n")
	block, _, _ = strings.Cut(block, "```\n")
	for _, arg := range []string{"help", "--help"} {
		t.Run("prints the README's Usage page for "+arg, func(t *testing.T) {
			got := invoke(t, t.TempDir(), nil, nil, arg)

			if got.code != 0 || got.stdout != block || got.stderr != "" {
				t.Fatalf("exit %d, stderr %q, stdout differs from the README's Usage block:\n%s", got.code, got.stderr, got.stdout)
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
}

func TestRefusals(t *testing.T) {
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

	t.Run("no config found", func(t *testing.T) {
		refused(t, invoke(t, t.TempDir(), map[string]string{"XDG_CONFIG_HOME": t.TempDir()}, nil, "tool"), "via: no via.toml")
	})

	t.Run("an invalid config", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "via.toml"), []byte("version = 2\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		refused(t, invoke(t, dir, nil, nil, "tool"), "version 2")
	})

	t.Run("an unknown target", func(t *testing.T) {
		refused(t, invoke(t, project(t), nil, nil, "other"), "via: no target other in")
	})

	t.Run("an unmapped flag", func(t *testing.T) {
		refused(t, invoke(t, project(t), nil, nil, "tool", "--verbose"), "via: target tool has no flag --verbose")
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
}
