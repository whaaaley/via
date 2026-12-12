package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestFind(t *testing.T) {
	t.Run("the current folder's via.toml wins over the XDG one", func(t *testing.T) {
		dir, xdg := t.TempDir(), t.TempDir()
		local := write(t, dir, "via.toml", "version = 1\n")
		write(t, xdg, "via/via.toml", "version = 1\n")

		got, err := Find(dir, env(map[string]string{"XDG_CONFIG_HOME": xdg}))

		if err != nil || got != local {
			t.Fatalf("Find = %q, %v; want %q", got, err, local)
		}
	})

	t.Run("XDG_CONFIG_HOME is read when the current folder has none", func(t *testing.T) {
		dir, xdg := t.TempDir(), t.TempDir()
		global := write(t, xdg, "via/via.toml", "version = 1\n")

		got, err := Find(dir, env(map[string]string{"XDG_CONFIG_HOME": xdg}))

		if err != nil || got != global {
			t.Fatalf("Find = %q, %v; want %q", got, err, global)
		}
	})

	t.Run("an unset XDG_CONFIG_HOME falls back to HOME/.config", func(t *testing.T) {
		dir, home := t.TempDir(), t.TempDir()
		global := write(t, home, ".config/via/via.toml", "version = 1\n")

		got, err := Find(dir, env(map[string]string{"HOME": home}))

		if err != nil || got != global {
			t.Fatalf("Find = %q, %v; want %q", got, err, global)
		}
	})

	t.Run("no XDG_CONFIG_HOME and no HOME reads only the current folder", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)
		write(t, dir, ".config/via/via.toml", "version = 1\n")

		_, err := Find(t.TempDir(), env(nil))

		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("Find error = %v; want ErrNotFound", err)
		}
	})

	t.Run("no config anywhere is ErrNotFound", func(t *testing.T) {
		dir, xdg := t.TempDir(), t.TempDir()

		_, err := Find(dir, env(map[string]string{"XDG_CONFIG_HOME": xdg}))

		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("Find error = %v; want ErrNotFound", err)
		}
	})
}

func TestLoad(t *testing.T) {
	t.Run("a valid config decodes targets, argv and flags", func(t *testing.T) {
		path := write(t, t.TempDir(), "via.toml", `version = 1

[target.fetch]
argv = ["fetch", "--follow"]
flags.out = ["--output", "{}"]
flags.quiet = ["--silent"]
`)

		got, err := Load(path)

		want := Config{Version: 1, Targets: map[string]Target{"fetch": {
			Argv:  []string{"fetch", "--follow"},
			Flags: map[string][]string{"out": {"--output", "{}"}, "quiet": {"--silent"}},
		}}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("Load = %#v, %v; want %#v", got, err, want)
		}
	})

	t.Run("a target with an output filter decodes output", func(t *testing.T) {
		path := write(t, t.TempDir(), "via.toml", `version = 1

[target.fetch]
argv = ["fetch"]
output = ["jq", "-r", "-f", "fetch.jq"]
`)

		got, err := Load(path)

		want := Config{Version: 1, Targets: map[string]Target{"fetch": {
			Argv:   []string{"fetch"},
			Output: []string{"jq", "-r", "-f", "fetch.jq"},
		}}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("Load = %#v, %v; want %#v", got, err, want)
		}
	})

	t.Run("a target with no flags table loads", func(t *testing.T) {
		path := write(t, t.TempDir(), "via.toml", "version = 1\n[target.ls]\nargv = [\"ls\"]\n")

		_, err := Load(path)

		if err != nil {
			t.Fatalf("Load error = %v", err)
		}
	})

	t.Run("a flag name containing help other than help loads", func(t *testing.T) {
		path := write(t, t.TempDir(), "via.toml", "version = 1\n[target.ls]\nargv = [\"ls\"]\nflags.help-all = [\"--help\"]\n")

		_, err := Load(path)

		if err != nil {
			t.Fatalf("Load error = %v", err)
		}
	})

	refusals := []struct {
		name, body, want string
	}{
		{"invalid TOML", "version = \n", "via.toml"},
		{"version other than 1", "version = 2\n", "has version 2, and via reads version 1"},
		{"missing version", "[target.ls]\nargv = [\"ls\"]\n", "has version 0, and via reads version 1"},
		{"unknown top-level key", "version = 1\nextra = true\n", "extra"},
		{"unknown target key", "version = 1\n[target.ls]\nargv = [\"ls\"]\nshell = true\n", "shell"},
		{"wrong value type", "version = 1\n[target.ls]\nargv = \"ls\"\n", "argv"},
		{"empty argv", "version = 1\n[target.ls]\nargv = []\n", "argv"},
		{"missing argv", "version = 1\n[target.ls]\nflags.all = [\"-a\"]\n", "argv"},
		{"empty output", "version = 1\n[target.ls]\nargv = [\"ls\"]\noutput = []\n", "output"},
		{"wrong output type", "version = 1\n[target.ls]\nargv = [\"ls\"]\noutput = \"jq\"\n", "output"},
		{"empty flag mapping", "version = 1\n[target.ls]\nargv = [\"ls\"]\nflags.all = []\n", "all"},
		{"target name with uppercase", "version = 1\n[target.Ls]\nargv = [\"ls\"]\n", "Ls"},
		{"target name starting with a digit", "version = 1\n[target.1ls]\nargv = [\"ls\"]\n", "1ls"},
		{"flag name with underscore", "version = 1\n[target.ls]\nargv = [\"ls\"]\nflags.show_all = [\"-a\"]\n", "show_all"},
		{"reserved flag name help", "version = 1\n[target.ls]\nargv = [\"ls\"]\nflags.help = [\"-h\"]\n", ": target ls may not map a flag named help"},
	}
	for _, refusal := range refusals {
		t.Run("refuses "+refusal.name, func(t *testing.T) {
			path := write(t, t.TempDir(), "via.toml", refusal.body)

			_, err := Load(path)

			if err == nil || !strings.Contains(err.Error(), refusal.want) {
				t.Fatalf("Load error = %v; want one naming %q", err, refusal.want)
			}
		})
	}

	t.Run("refuses an unreadable path", func(t *testing.T) {
		_, err := Load(filepath.Join(t.TempDir(), "missing.toml"))

		if err == nil {
			t.Fatal("Load error = nil; want a read error")
		}
	})
}
