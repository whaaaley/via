package keep

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/whaaaley/via/lib/filelock"
)

func place(t *testing.T, target, folder string) Place {
	t.Helper()
	return Place{File: filepath.Join(t.TempDir(), "via", "keep.toml"), Target: target, Folder: folder}
}

func expect(t *testing.T, p Place, want string) {
	t.Helper()
	if got, err := p.Get(); err != nil || got != want {
		t.Fatalf("Get %s %s = %q, %v; want %q", p.Target, p.Folder, got, err, want)
	}
}

func TestSet(t *testing.T) {
	t.Run("keeps one value for each target and folder", func(t *testing.T) {
		p := place(t, "review", "~/a")
		expect(t, p, "")
		others := []Place{p, {p.File, "review", "~/b"}, {p.File, "build", "~/a"}}
		for i, other := range others {
			if err := other.Set(fmt.Sprint(i)); err != nil {
				t.Fatal(err)
			}
		}
		for i, other := range others {
			expect(t, other, fmt.Sprint(i))
		}
		text, _ := os.ReadFile(p.File)
		want := header + "\n[build]\n\"~/a\" = \"2\"\n\n[review]\n\"~/a\" = \"0\"\n\"~/b\" = \"1\"\n"
		if string(text) != want {
			t.Fatalf("file = %q; want %q", text, want)
		}
	})

	t.Run("reads back any folder and value", func(t *testing.T) {
		p := place(t, "a", "C:\\new \"x\" 'y' é\t\x7f")
		if err := p.Set("\"\\u\x01'é"); err != nil {
			t.Fatal(err)
		}
		expect(t, p, "\"\\u\x01'é")
	})

	t.Run("refuses a value or folder that is not UTF-8", func(t *testing.T) {
		p := place(t, "a", "b")
		if err := p.Set("\xff"); err == nil {
			t.Fatal("Set gave no error")
		}
		expect(t, p, "")
		if got, err := Find("/\xff", "a", func(string) string { return "/" }); !errors.Is(err, ErrNotText) {
			t.Fatalf("Find = %+v, %v; want ErrNotText", got, err)
		}
	})

	t.Run("leaves a file it cannot read as it is", func(t *testing.T) {
		p := place(t, "a", "b")
		if err := p.Ready(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p.File, []byte("not toml"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := p.Set("v"); err == nil || !strings.Contains(err.Error(), p.File) {
			t.Fatalf("Set = %v; want an error naming the file", err)
		}
		if text, _ := os.ReadFile(p.File); string(text) != "not toml" {
			t.Fatalf("file = %q", text)
		}
	})

	t.Run("loses no value when many are kept at once", func(t *testing.T) {
		p := place(t, "a", "")
		var group sync.WaitGroup
		for i := range 20 {
			group.Go(func() {
				if err := (Place{p.File, "a", fmt.Sprint(i)}).Set("v"); err != nil {
					t.Error(err)
				}
			})
		}
		group.Wait()
		for i := range 20 {
			expect(t, Place{p.File, "a", fmt.Sprint(i)}, "v")
		}
	})
}

func TestFind(t *testing.T) {
	home := t.TempDir()
	home, _ = filepath.EvalSymlinks(home)
	inside := filepath.Join(home, "work")
	if err := os.Mkdir(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	find := func(dir string, env map[string]string) (Place, error) {
		return Find(dir, "a", func(key string) string { return env[key] })
	}

	for dir, want := range map[string]string{home: "~", inside: "~" + string(filepath.Separator) + "work", home + "-other": home + "-other"} {
		got, err := find(dir, map[string]string{"HOME": home})
		if err != nil || got.Folder != want || got.File != filepath.Join(home, ".local", "state", "via", "keep.toml") {
			t.Fatalf("Find %s = %+v, %v; want folder %s", dir, got, err, want)
		}
	}
	if got, err := find(home, map[string]string{"XDG_STATE_HOME": inside}); err != nil || got.File != filepath.Join(inside, "via", "keep.toml") || got.Folder != home {
		t.Fatalf("Find with XDG_STATE_HOME = %+v, %v", got, err)
	}
	if _, err := find(home, nil); err == nil {
		t.Fatal("Find with no HOME gave no error")
	}
	link := filepath.Join(home, "link")
	if os.Symlink(inside, link) == nil {
		if got, _ := find(link, map[string]string{"HOME": home}); got.Folder != "~"+string(filepath.Separator)+"work" {
			t.Fatalf("Find through a symlink = %s", got.Folder)
		}
	}
}

func TestLast(t *testing.T) {
	for text, want := range map[string]string{"": "", "\n \n": "", "a\n": "a", "a\r\nb\r\n\n": "b"} {
		if got := Last([]byte(text)); got != want {
			t.Errorf("Last(%q) = %q; want %q", text, got, want)
		}
	}
}

func TestLockPath(t *testing.T) {
	folder := filepath.Join("state", "via")
	file := filepath.Join(folder, "keep.toml")
	if path, create := lockPath(file, false); path != folder || create {
		t.Errorf("got %q, %v, want the folder, which is there", path, create)
	}
	if path, create := lockPath(file, true); path != file+".lock" || !create {
		t.Errorf("on Windows: got %q, %v, want a file of its own", path, create)
	}
}

func TestChange(t *testing.T) {
	p := Place{Target: "a", Folder: "~/one"}
	kept := map[string]map[string]string{"b": {"~/one": "other"}}
	for _, step := range []struct {
		value string
		want  bool
	}{{"1", true}, {"1", false}, {"2", true}} {
		if got := p.change(kept, step.value); got != step.want || kept["a"]["~/one"] != step.value {
			t.Errorf("%s: got %v, kept %v", step.value, got, kept)
		}
	}
	if kept["b"]["~/one"] != "other" {
		t.Errorf("another target's value changed: %v", kept)
	}
}

func TestParseRefusesWhatIsNoTable(t *testing.T) {
	if kept, err := parse([]byte("[a]\n\"~/one\" = \"1\"\n")); err != nil || kept["a"]["~/one"] != "1" {
		t.Errorf("got %v, %v", kept, err)
	}
	if _, err := parse([]byte("[a\n")); err == nil {
		t.Error("no error for a broken table")
	}
}

func TestReal(t *testing.T) {
	broken := errors.New("a loop of links")
	tests := []struct {
		dir, resolved string
		err           error
		want          string
	}{
		{dir: "/link", resolved: "/folder", want: "/folder"},
		{dir: "/link", err: broken, want: "/link"},
		{dir: "", resolved: ".", want: ""},
	}
	for _, test := range tests {
		if got := real(test.dir, test.resolved, test.err); got != test.want {
			t.Errorf("%q: got %q, want %q", test.dir, got, test.want)
		}
	}
}

func TestOrNone(t *testing.T) {
	unlock, err := orNone(nil, filelock.ErrNone)
	if err != nil || unlock == nil {
		t.Errorf("a system without locks: got %v", err)
	}
	refused := errors.New("refused")
	if _, err := orNone(nil, refused); !errors.Is(err, refused) {
		t.Errorf("got %v, want the lock's own failure", err)
	}
}
