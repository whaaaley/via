// Package keep holds one value for each target in each folder, in a file the user can read and edit.
package keep

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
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
	resolvedDir, dirErr := resolve(dir)
	resolvedHome, homeErr := resolve(home)
	folder := short(real(dir, resolvedDir, dirErr), real(home, resolvedHome, homeErr))
	if !utf8.ValidString(folder) {
		return Place{}, ErrNotText
	}
	return Place{File: filepath.Join(state, "via", "keep.toml"), Target: target, Folder: folder}, nil
}

// real is dir with its symlinks followed, so a folder has one value whichever way it was reached.
// One that can't be followed keeps its name, and so does an empty one.
func real(dir, resolved string, err error) string {
	if dir == "" || err != nil {
		return dir
	}
	return resolved
}

func short(dir, home string) string {
	if home == "" {
		return dir
	}
	if rest, ok := strings.CutPrefix(dir, strings.TrimSuffix(home, string(filepath.Separator))); ok && (rest == "" || rest[0] == '/' || rest[0] == filepath.Separator) {
		return "~" + rest
	}
	return dir
}

func load(path string) (map[string]map[string]string, error) {
	data, err := read(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	kept, err := parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return kept, nil
}

func parse(data []byte) (map[string]map[string]string, error) {
	kept := map[string]map[string]string{}
	err := toml.Unmarshal(data, &kept)
	return kept, err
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
	path, create := lockPath(p.File, runtime.GOOS == "windows")
	return orNone(lock(filepath.Dir(p.File), path, create))
}

// orNone goes on without a lock on a system that has none. Any other failure to lock counts.
func orNone(unlock func(), err error) (func(), error) {
	if errors.Is(err, filelock.ErrNone) {
		return func() {}, nil
	}
	return unlock, err
}

// lockPath names what to lock for file, and says whether that has to be made first.
// It is the folder, so the lock adds no file, except on Windows, which locks no folder.
func lockPath(file string, windows bool) (path string, create bool) {
	if windows {
		return file + ".lock", true
	}
	return filepath.Dir(file), false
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
	if !p.change(kept, value) {
		return nil
	}
	return replace(p.File, render(kept))
}

// change puts the value among the kept ones, and says whether that made a difference.
func (p Place) change(kept map[string]map[string]string, value string) bool {
	if kept[p.Target][p.Folder] == value {
		return false
	}
	if kept[p.Target] == nil {
		kept[p.Target] = map[string]string{}
	}
	kept[p.Target][p.Folder] = value
	return true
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
