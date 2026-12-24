package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/whaaaley/via/src/paths"
)

type Target struct {
	Argv   []string            `toml:"argv"`
	Output []string            `toml:"output"`
	Flags  map[string][]string `toml:"flags"`
	Keep   *Keep               `toml:"keep"`
}

// Keep says how a value is found in the target's output, and how the next run is given it.
type Keep struct {
	Find []string `toml:"find"`
	Args []string `toml:"args"`
}

type Config struct {
	Version int               `toml:"version"`
	Targets map[string]Target `toml:"target"`
}

var ErrNotFound = errors.New("no via.toml found")

// NameRule is the rule ValidName holds a name to, as refusals state it.
const NameRule = "lowercase letters, digits and -, starting with a letter"

// ValidName reports whether a target or flag may have the name.
func ValidName(s string) bool {
	if len(s) == 0 || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// exists counts a file that cannot be inspected, or a link to nothing, as there, so Load refuses it by name instead of via skipping to another config.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil || !errors.Is(err, fs.ErrNotExist)
}

func Find(dir string, getenv func(string) string) (string, error) {
	local := paths.Join(dir, "via.toml")
	if exists(local) {
		return local, nil
	}
	base := getenv("XDG_CONFIG_HOME")
	if base == "" && getenv("HOME") != "" {
		base = paths.Join(getenv("HOME"), ".config")
	}
	if base == "" {
		return "", ErrNotFound
	}
	global := paths.Join(base, filepath.Join("via", "via.toml"))
	if exists(global) {
		return global, nil
	}
	return "", ErrNotFound
}

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	var config Config
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&config); err != nil {
		var strict *toml.StrictMissingError
		if errors.As(err, &strict) {
			keys := make([]string, len(strict.Errors))
			for i, e := range strict.Errors {
				keys[i] = strings.Join(e.Key(), ".")
			}
			return Config{}, fmt.Errorf("%s: unknown key %s", path, strings.Join(keys, ", "))
		}
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := checkCase(data); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	if config.Version != 1 {
		return Config{}, fmt.Errorf("%s has version %d, and via reads version 1", path, config.Version)
	}
	if err := first(config.Targets, checkTarget); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return config, nil
}

// checkCase refuses a key such as ARGV, which the decoder takes for argv even in strict mode.
// Only a capital, an escape or a non-ASCII letter such as İ can spell one, so a file holding none is not decoded again.
func checkCase(data []byte) error {
	if !slices.ContainsFunc(data, func(c byte) bool { return 'A' <= c && c <= 'Z' || c == '\\' || c >= 0x80 }) {
		return nil
	}
	var doc map[string]any
	if err := toml.Unmarshal(data, &doc); err != nil {
		return err
	}
	var unknown []string
	for key := range doc {
		if key != "version" && key != "target" {
			unknown = append(unknown, key)
		}
	}
	targets, _ := doc["target"].(map[string]any)
	for name, value := range targets {
		target, _ := value.(map[string]any)
		for key := range target {
			if key != "argv" && key != "output" && key != "flags" && key != "keep" {
				unknown = append(unknown, "target."+name+"."+key)
			}
		}
		keep, _ := target["keep"].(map[string]any)
		for key := range keep {
			if key != "find" && key != "args" {
				unknown = append(unknown, "target."+name+".keep."+key)
			}
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	slices.Sort(unknown)
	return errors.New("unknown key " + strings.Join(unknown, ", "))
}

// first returns the error of the alphabetically first entry that has one, so a config with several mistakes reports the same one on every run.
func first[V any](entries map[string]V, check func(string, V) error) error {
	var firstName string
	var firstErr error
	for name, entry := range entries {
		if firstErr != nil && name > firstName {
			continue
		}
		if err := check(name, entry); err != nil {
			firstName, firstErr = name, err
		}
	}
	return firstErr
}

func checkTarget(target string, spec Target) error {
	if !ValidName(target) {
		return fmt.Errorf("target name %s must be "+NameRule, target)
	}
	if target == "help" {
		return errors.New("no target may be named help, since via help prints the usage page")
	}
	if len(spec.Argv) == 0 || spec.Argv[0] == "" {
		return fmt.Errorf("target %s needs a non-empty argv that starts with an executable", target)
	}
	if spec.Output != nil && (len(spec.Output) == 0 || spec.Output[0] == "") {
		return fmt.Errorf("target %s needs a non-empty output that starts with an executable", target)
	}
	if spec.Keep != nil {
		if len(spec.Keep.Find) == 0 || spec.Keep.Find[0] == "" {
			return fmt.Errorf("target %s needs a non-empty keep.find that starts with an executable", target)
		}
		if !slices.ContainsFunc(spec.Keep.Args, func(arg string) bool { return strings.Contains(arg, "{}") }) {
			return fmt.Errorf("target %s needs a keep.args with {} where the kept value goes", target)
		}
	}
	return first(spec.Flags, func(flag string, mapping []string) error {
		if !ValidName(flag) {
			return fmt.Errorf("flag name %s in target %s must be "+NameRule, flag, target)
		}
		if flag == "help" {
			return fmt.Errorf("target %s may not map a flag named help", target)
		}
		if len(mapping) == 0 {
			return fmt.Errorf("flag %s in target %s maps to no arguments", flag, target)
		}
		return nil
	})
}
