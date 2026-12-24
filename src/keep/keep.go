// Package keep holds one value for each target in each folder, in a file the user can read and edit.
package keep

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"

	"github.com/whaaaley/via/lib/filelock"
	"github.com/whaaaley/via/src/config"
)

const header = "# What via keeps for each target, by folder. Delete a line to forget its value.\n"

// ErrNotText says a folder's path cannot be written in the file.
var ErrNotText = errors.New("its path is not UTF-8, which keep.toml needs")

// Place says where one value is kept.
type Place struct {
	File   string
	Target string
	Folder string
}

// Find says where a target's value for dir is kept, whether or not one is there yet.
func Find(dir, target string, getenv func(string) string) (Place, error) {
	home := getenv("HOME")
	state := getenv("XDG_STATE_HOME")
	if state == "" {
		if home == "" {
			return Place{}, errors.New("neither XDG_STATE_HOME nor HOME is set")
		}
		state = filepath.Join(home, ".local", "state")
	}
	folder := short(real(dir), real(home))
	if !utf8.ValidString(folder) {
		return Place{}, ErrNotText
	}
	return Place{File: filepath.Join(state, "via", "keep.toml"), Target: target, Folder: folder}, nil
}

// real follows symlinks, so a folder has one value whichever way it was reached.
func real(dir string) string {
	if dir == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return resolved
	}
	return dir
}

func short(dir, home string) string {
	if home == "" {
		return dir
	}
	if rest, ok := strings.CutPrefix(dir, strings.TrimSuffix(home, string(filepath.Separator))); ok && (rest == "" || os.IsPathSeparator(rest[0])) {
		return "~" + rest
	}
	return dir
}

func load(path string) (map[string]map[string]string, error) {
	var data []byte
	err := filelock.WhenFree(func() (err error) {
		data, err = os.ReadFile(path)
		return err
	})
	kept := map[string]map[string]string{}
	if errors.Is(err, fs.ErrNotExist) {
		return kept, nil
	}
	if err != nil {
		return nil, err
	}
	if err := toml.Unmarshal(data, &kept); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return kept, nil
}

// Get returns the value kept, or "" when there is none.
func (p Place) Get() (string, error) {
	kept, err := load(p.File)
	return kept[p.Target][p.Folder], err
}

// Ready shows a value could be kept, so no command is run whose value would then be lost.
func (p Place) Ready() error {
	unlock, err := p.lock()
	if err != nil {
		return err
	}
	unlock()
	return nil
}

func (p Place) lock() (func(), error) {
	if err := os.MkdirAll(filepath.Dir(p.File), 0o700); err != nil {
		return nil, err
	}
	// The lock is on the folder, so it adds no file, except on Windows, which locks no folder.
	path, flag := filepath.Dir(p.File), os.O_RDONLY
	if runtime.GOOS == "windows" {
		path, flag = p.File+".lock", os.O_CREATE|os.O_RDWR
	}
	unlock, err := filelock.Lock(path, flag)
	if errors.Is(err, filelock.ErrNone) {
		return func() {}, nil
	}
	return unlock, err
}

// Set keeps the value, leaving every other line's value as it is.
func (p Place) Set(value string) error {
	if !utf8.ValidString(value) {
		return fmt.Errorf("the value is not UTF-8: %q", value)
	}
	unlock, err := p.lock()
	if err != nil {
		return err
	}
	defer unlock()
	kept, err := load(p.File)
	if err != nil {
		return err
	}
	if kept[p.Target][p.Folder] == value {
		return nil
	}
	if kept[p.Target] == nil {
		kept[p.Target] = map[string]string{}
	}
	kept[p.Target][p.Folder] = value
	part, err := os.CreateTemp(filepath.Dir(p.File), "keep-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(part.Name())
	_, err = part.Write([]byte(render(kept)))
	if err := errors.Join(err, part.Close()); err != nil {
		return err
	}
	return filelock.Rename(part.Name(), p.File)
}

func render(kept map[string]map[string]string) string {
	var b strings.Builder
	b.WriteString(header)
	for _, target := range slices.Sorted(maps.Keys(kept)) {
		name := target
		if !config.ValidName(target) {
			name = quote(target)
		}
		b.WriteString("\n[" + name + "]\n")
		for _, folder := range slices.Sorted(maps.Keys(kept[target])) {
			b.WriteString(quote(folder) + " = " + quote(kept[target][folder]) + "\n")
		}
	}
	return b.String()
}

// quote writes a TOML basic string, whose escapes are not all Go's.
func quote(text string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range strings.ToValidUTF8(text, "\uFFFD") {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < ' ' || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// Last returns the last line of text that is not blank, since a command may name its value on many lines.
func Last(text []byte) string {
	lines := bytes.Split(bytes.TrimSpace(text), []byte("\n"))
	return string(bytes.TrimSpace(lines[len(lines)-1]))
}
