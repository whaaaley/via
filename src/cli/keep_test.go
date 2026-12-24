package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/whaaaley/via/src/run"
)

const keepBody = `version = 1

[target.tool]
argv = ["tool", "--base"]
flags.quiet = ["--silent"]
keep.find = ["find"]
keep.args = ["--resume", "{}"]
`

type kept struct {
	dir, state string
	printed    string
	code       int
	err        error
}

// via runs a target whose find printed k.printed, and returns the argv it was run with.
func (k kept) via(args ...string) (result, []string) {
	var stdout, stderr bytes.Buffer
	var ran []string
	code := Run(args, Env{
		Getwd:  in(k.dir),
		Getenv: func(key string) string { return map[string]string{"XDG_STATE_HOME": k.state}[key] },
		Stdout: &stdout,
		Stderr: &stderr,
		Watch: func(argv, _, _ []string, _ string, _ io.Reader, _, _ io.Writer) ([]byte, int, error) {
			ran = argv
			return []byte(k.printed), k.code, k.err
		},
	})
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}, ran
}

func TestKeep(t *testing.T) {
	setup := func(t *testing.T) kept {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "via.toml"), []byte(keepBody), 0o644); err != nil {
			t.Fatal(err)
		}
		return kept{dir: dir, state: t.TempDir()}
	}
	expect := func(t *testing.T, k kept, want ...string) {
		t.Helper()
		if got, argv := k.via("tool", "--quiet", "--", "x"); got.code != k.code || !reflect.DeepEqual(argv, want) {
			t.Fatalf("exit %d, argv %q, stderr %q; want %q", got.code, argv, got.stderr, want)
		}
	}
	first := []string{"tool", "--base", "--silent", "x"}
	then := func(value string) []string { return []string{"tool", "--base", "--resume", value, "--silent", "x"} }

	t.Run("gives the last value kept to the next run", func(t *testing.T) {
		k := setup(t)
		k.printed = "one\n"
		expect(t, k, first...)
		k.printed = "two\n"
		expect(t, k, then("one")...)
		k.printed = ""
		expect(t, k, then("two")...)
		k.code = 3
		expect(t, k, then("two")...)
		k.code = 0
		if got, argv := k.via("--dry-run", "tool"); got.stdout != "tool\n--base\n--resume\ntwo\n" || argv != nil {
			t.Fatalf("dry run printed %q and ran %q", got.stdout, argv)
		}
	})

	t.Run("help says where the value is kept", func(t *testing.T) {
		k := setup(t)
		got, _ := k.via("tool", "--help")
		if got.code != 0 || !strings.Contains(got.stdout, "\nkeep find \"find\"\nkeep args \"--resume\" \"{}\"\nkeep file ") {
			t.Fatalf("exit %d, stdout %q", got.code, got.stdout)
		}
	})

	t.Run("does not run a target whose value could not be kept", func(t *testing.T) {
		k := setup(t)
		k.state = filepath.Join(k.dir, "via.toml")
		if got, argv := k.via("tool"); got.code != 2 || argv != nil || !strings.HasPrefix(got.stderr, "via: cannot ") {
			t.Fatalf("exit %d, argv %q, stderr %q", got.code, argv, got.stderr)
		}
	})

	t.Run("says to use another folder when the path is not UTF-8", func(t *testing.T) {
		k := setup(t)
		config := filepath.Join(k.dir, "via.toml")
		k.dir = "/\xff"
		if got, argv := k.via("--config", config, "tool"); got.code != 2 || argv != nil || !strings.Contains(got.stderr, "\nnext: run via in a folder whose path is UTF-8\n") {
			t.Fatalf("exit %d, argv %q, stderr %q", got.code, argv, got.stderr)
		}
	})

	t.Run("refuses kept values it cannot read", func(t *testing.T) {
		k := setup(t)
		os.Mkdir(filepath.Join(k.state, "via"), 0o700)
		os.WriteFile(filepath.Join(k.state, "via", "keep.toml"), []byte("x"), 0o600)
		if got, argv := k.via("tool"); got.code != 2 || argv != nil || !strings.HasPrefix(got.stderr, "via: cannot read the kept values: ") {
			t.Fatalf("exit %d, argv %q, stderr %q", got.code, argv, got.stderr)
		}
	})

	t.Run("a failed write of the output is refused, but the value is kept", func(t *testing.T) {
		k := setup(t)
		k.printed, k.err = "one\n", &run.OutputError{Err: errors.Join(syscall.ENOSPC)}
		if got, _ := k.via("tool"); got.code != 2 || !strings.HasPrefix(got.stderr, "via: cannot write output: ") {
			t.Fatalf("exit %d, stderr %q", got.code, got.stderr)
		}
		k.printed, k.err = "", nil
		expect(t, k, then("one")...)
	})
}
