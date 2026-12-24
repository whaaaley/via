package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"syscall"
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

	t.Run("follows a symlink before the .. after it", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows itself drops a folder along with the .. after it")
		}
		root := t.TempDir()
		write(t, root, "real/via/via.toml", "version = 1\n")
		write(t, root, "real/.config/via/via.toml", "version = 1\n")
		write(t, root, "real/sub/file", "")
		if err := os.Symlink("real/sub", filepath.Join(root, "link")); err != nil {
			t.Fatal(err)
		}

		for name, want := range map[string]string{"XDG_CONFIG_HOME": root + "/link/../via/via.toml", "HOME": root + "/link/../.config/via/via.toml"} {
			got, err := Find(t.TempDir(), env(map[string]string{name: root + "/link/.."}))
			if err != nil || got != want {
				t.Errorf("%s: Find = %q, %v; want %q", name, got, err, want)
			}
		}

		// PWD may name the current folder this way, and os.Getwd returns it as it is.
		want := write(t, root, "real/via.toml", "version = 1\n")
		got, err := Find(root+"/link/..", env(nil))
		if err != nil || got != root+"/link/../via.toml" {
			t.Errorf("Find = %q, %v; want %s by way of the link", got, err, want)
		}
	})

	t.Run("an empty folder is the current one", func(t *testing.T) {
		t.Chdir(t.TempDir())
		write(t, ".", "via.toml", "version = 1\n")

		got, err := Find("", env(nil))

		if err != nil || got != "via.toml" {
			t.Fatalf("Find = %q, %v; want via.toml", got, err)
		}
	})

	for _, c := range []struct{ name, variable, path string }{
		{"XDG_CONFIG_HOME is read when the current folder has none", "XDG_CONFIG_HOME", "via/via.toml"},
		{"an unset XDG_CONFIG_HOME falls back to HOME/.config", "HOME", ".config/via/via.toml"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, base := t.TempDir(), t.TempDir()
			global := write(t, base, c.path, "version = 1\n")

			got, err := Find(dir, env(map[string]string{c.variable: base}))

			if err != nil || got != global {
				t.Fatalf("Find = %q, %v; want %q", got, err, global)
			}
		})
	}

	t.Run("XDG_CONFIG_HOME wins over HOME/.config", func(t *testing.T) {
		xdg, home := t.TempDir(), t.TempDir()
		global := write(t, xdg, "via/via.toml", "version = 1\n")
		write(t, home, ".config/via/via.toml", "version = 1\n")

		got, err := Find(t.TempDir(), env(map[string]string{"XDG_CONFIG_HOME": xdg, "HOME": home}))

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

	t.Run("a broken link is found rather than skipped for the XDG config", func(t *testing.T) {
		dir, xdg := t.TempDir(), t.TempDir()
		local := filepath.Join(dir, "via.toml")
		if err := os.Symlink("nowhere", local); err != nil {
			const privilegeNotHeld = syscall.Errno(1314)
			if runtime.GOOS == "windows" && errors.Is(err, privilegeNotHeld) {
				t.Skip("this Windows user may not create links")
			}
			t.Fatal(err)
		}
		if _, err := os.Lstat(local); errors.Is(err, fs.ErrNotExist) {
			t.Skip("this system reports a link it did not make, as Wine does")
		}
		write(t, xdg, "via/via.toml", "version = 1\n")

		got, err := Find(dir, env(map[string]string{"XDG_CONFIG_HOME": xdg}))

		if err != nil || got != local {
			t.Fatalf("Find = %q, %v; want %q", got, err, local)
		}
	})

	t.Run("a config folder that is a file is refused by name", func(t *testing.T) {
		file := write(t, t.TempDir(), "file", "")

		got, err := Find(t.TempDir(), env(map[string]string{"XDG_CONFIG_HOME": file}))

		if runtime.GOOS == "windows" {
			t.Skip("Windows reports a file in the path as a missing one")
		}
		if err != nil || got != filepath.Join(file, "via", "via.toml") {
			t.Fatalf("Find = %q, %v; want the path below the file, for Load to refuse", got, err)
		}
		if _, err := Load(got); err == nil || !strings.HasPrefix(err.Error(), got+": ") {
			t.Fatalf("Load error = %v; want one naming %s", err, got)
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

	t.Run("a target and a flag may hold digits after their first letter", func(t *testing.T) {
		path := write(t, t.TempDir(), "via.toml", "version = 1\n[target.ls2]\nargv = [\"ls\"]\nflags.ipv6 = [\"-6\"]\n")

		got, err := Load(path)

		if want := map[string][]string{"ipv6": {"-6"}}; err != nil || !reflect.DeepEqual(got.Targets["ls2"].Flags, want) {
			t.Fatalf("Load = %#v, %v; want target ls2 with flag ipv6", got, err)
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

	t.Run("a flag name containing help other than help loads", func(t *testing.T) {
		path := write(t, t.TempDir(), "via.toml", "version = 1\n[target.ls]\nargv = [\"ls\"]\nflags.help-all = [\"--help\"]\n")

		_, err := Load(path)

		if err != nil {
			t.Fatalf("Load error = %v", err)
		}
	})

	t.Run("decodes comments, escapes, literal and multiline strings, multiline arrays, inline tables and subtables", func(t *testing.T) {
		body := "# top comment\n" +
			"version = 1 # inline comment\n\n" +
			"[target.tool]\n" +
			"argv = [\n" +
			"  \"tool\", # comment inside array\n" +
			"  'raw\\path',\n" +
			"  \"a\\\"b\\n\\t\\u0041\\U00000042\",\n" +
			"  \"\"\"\nline1 \\\n  line2\"\"\",\n" +
			"  '''\nlit\\n''',\n" +
			"]\n" +
			"output = [\"jq\", \"-r\"]\n" +
			"flags = { quiet = [\"-q\"] }\n\n" +
			"[target.sub]\n" +
			"argv = [\"sub\"]\n" +
			"[target.sub.flags]\n" +
			"\"out\" = [\"-o\", \"{}\"]\n"
		path := write(t, t.TempDir(), "via.toml", body)

		got, err := Load(path)

		want := Config{Version: 1, Targets: map[string]Target{
			"tool": {
				Argv:   []string{"tool", `raw\path`, "a\"b\n\tAB", "line1 line2", `lit\n`},
				Output: []string{"jq", "-r"},
				Flags:  map[string][]string{"quiet": {"-q"}},
			},
			"sub": {
				Argv:  []string{"sub"},
				Flags: map[string][]string{"out": {"-o", "{}"}},
			},
		}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("Load = %#v, %v; want %#v", got, err, want)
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
		{"wrong value type", "version = 1\n[target.ls]\nargv = \"ls\"\n", "Target.Argv"},
		{"a key in another case", "version = 1\n[target.ls]\nargv = [\"ls\"]\nARGV = [\"rm\"]\n", "unknown key target.ls.ARGV"},
		{"an escaped key in another case", "version = 1\n[target.ls]\nargv = [\"ls\"]\n\"\\u0041RGV\" = [\"rm\"]\n", "unknown key target.ls.ARGV"},
		{"a key a non-ASCII letter folds to", "\"vers\u0130on\" = 1\n[target.ls]\nargv = [\"ls\"]\n", "unknown key vers\u0130on"},
		{"a top-level key in another case", "Version = 1\n[target.ls]\nargv = [\"ls\"]\n", "unknown key Version"},
		{"empty executable", "version = 1\n[target.ls]\nargv = [\"\"]\n", "needs a non-empty argv"},
		{"empty filter executable", "version = 1\n[target.ls]\nargv = [\"ls\"]\noutput = [\"\"]\n", "needs a non-empty output"},
		{"empty argv", "version = 1\n[target.ls]\nargv = []\n", "needs a non-empty argv"},
		{"missing argv", "version = 1\n[target.ls]\nflags.all = [\"-a\"]\n", "needs a non-empty argv"},
		{"empty output", "version = 1\n[target.ls]\nargv = [\"ls\"]\noutput = []\n", "needs a non-empty output"},
		{"wrong output type", "version = 1\n[target.ls]\nargv = [\"ls\"]\noutput = \"jq\"\n", "Target.Output"},
		{"empty flag mapping", "version = 1\n[target.ls]\nargv = [\"ls\"]\nflags.all = []\n", "all"},
		{"target name with uppercase", "version = 1\n[target.Ls]\nargv = [\"ls\"]\n", "Ls"},
		{"target name starting with a digit", "version = 1\n[target.1ls]\nargv = [\"ls\"]\n", "1ls"},
		{"target name starting with a dash", "version = 1\n[target.\"-ls\"]\nargv = [\"ls\"]\n", "-ls"},
		{"empty target name", "version = 1\n[target.\"\"]\nargv = [\"ls\"]\n", "target name"},
		{"flag name with underscore", "version = 1\n[target.ls]\nargv = [\"ls\"]\nflags.show_all = [\"-a\"]\n", "show_all"},
		{"flag name with non-ASCII character", "version = 1\n[target.ls]\nargv = [\"ls\"]\nflags.\"caf\u00e9\" = [\"-a\"]\n", "caf\u00e9"},
		{"reserved flag name help", "version = 1\n[target.ls]\nargv = [\"ls\"]\nflags.help = [\"-h\"]\n", ": target ls may not map a flag named help"},
		{"unknown keep key", "version = 1\n[target.ls]\nargv = [\"ls\"]\nkeep.set = [\"a\"]\n", "target.ls.keep.set"},
		{"keep key in another case", "version = 1\n[target.ls]\nargv = [\"ls\"]\nkeep.Find = [\"cat\"]\nkeep.args = [\"{}\"]\n", "target.ls.keep.Find"},
		{"keep without find", "version = 1\n[target.ls]\nargv = [\"ls\"]\nkeep.args = [\"{}\"]\n", "keep.find"},
		{"keep without args", "version = 1\n[target.ls]\nargv = [\"ls\"]\nkeep.find = [\"cat\"]\n", "keep.args"},
		{"keep args without {}", "version = 1\n[target.ls]\nargv = [\"ls\"]\nkeep.find = [\"cat\"]\nkeep.args = [\"-a\"]\n", "keep.args"},
		{"reserved target name help", "version = 1\n[target.help]\nargv = [\"ls\"]\n", ": no target may be named help"},
		{"duplicate version", "version = 1\nversion = 1\n", "duplicate"},
		{"duplicate table", "version = 1\n[target.ls]\nargv = [\"ls\"]\n[target.ls]\nargv = [\"ls\"]\n", "duplicate"},
		{"duplicate flag", "version = 1\n[target.ls]\nargv = [\"ls\"]\nflags.a = [\"-a\"]\nflags.a = [\"-b\"]\n", "duplicate"},
		{"array of tables", "version = 1\n[[target.ls]]\nargv = [\"ls\"]\n", "via.toml"},
		{"non-string array element", "version = 1\n[target.ls]\nargv = [1]\n", "Target.Argv"},
		{"invalid escape sequence", "version = 1\n[target.ls]\nargv = [\"\\z\"]\n", "escape"},
		{"unterminated string", "version = 1\n[target.ls]\nargv = [\"ls]\n", "via.toml"},
		{"trailing garbage", "version = 1 extra\n", "via.toml"},
	}
	for _, refusal := range refusals {
		t.Run("refuses "+refusal.name, func(t *testing.T) {
			path := write(t, t.TempDir(), "via.toml", refusal.body)

			_, err := Load(path)

			if err == nil || strings.Contains(err.Error(), "\n") || !strings.Contains(err.Error(), refusal.want) {
				t.Fatalf("Load error = %v; want one line naming %q", err, refusal.want)
			}
		})
	}

	t.Run("several mistakes report the alphabetically first one every time", func(t *testing.T) {
		path := write(t, t.TempDir(), "via.toml", "version = 1\n[target.c]\nargv = []\n[target.b]\nargv = [\"b\"]\nflags.z = []\nflags.y = []\n[target.d]\nargv = []\n")
		for range 50 {
			if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "flag y in target b") {
				t.Fatalf("Load error = %v; want the one for flag y in target b", err)
			}
		}
	})

	t.Run("refuses an unreadable path", func(t *testing.T) {
		_, err := Load(filepath.Join(t.TempDir(), "missing.toml"))

		if err == nil {
			t.Fatal("Load error = nil; want a read error")
		}
	})
}
