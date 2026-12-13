package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

type Target struct {
	Argv   []string            `toml:"argv"`
	Output []string            `toml:"output"`
	Flags  map[string][]string `toml:"flags"`
}

type Config struct {
	Version int               `toml:"version"`
	Targets map[string]Target `toml:"target"`
}

var ErrNotFound = errors.New("no via.toml found")

// name matches a lowercase target or flag name: a letter, then letters, digits and dashes.
var name = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func Find(dir string, getenv func(string) string) (string, error) {
	local := filepath.Join(dir, "via.toml")
	if _, err := os.Stat(local); err == nil {
		return local, nil
	}
	base := getenv("XDG_CONFIG_HOME")
	if base == "" && getenv("HOME") != "" {
		base = filepath.Join(getenv("HOME"), ".config")
	}
	if base == "" {
		return "", ErrNotFound
	}
	global := filepath.Join(base, "via", "via.toml")
	if _, err := os.Stat(global); err == nil {
		return global, nil
	}
	return "", ErrNotFound
}

func Load(path string) (Config, error) {
	var config Config
	meta, err := toml.DecodeFile(path, &config)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	if undecoded := meta.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, key := range undecoded {
			keys[i] = key.String()
		}
		return Config{}, fmt.Errorf("%s: unknown key %s", path, strings.Join(keys, ", "))
	}
	if config.Version != 1 {
		return Config{}, fmt.Errorf("%s has version %d, and via reads version 1", path, config.Version)
	}
	for target, spec := range config.Targets {
		if !name.MatchString(target) {
			return Config{}, fmt.Errorf("%s: target name %s must be lowercase letters, digits and -, starting with a letter", path, target)
		}
		if len(spec.Argv) == 0 {
			return Config{}, fmt.Errorf("%s: target %s needs a non-empty argv", path, target)
		}
		if meta.IsDefined("target", target, "output") && len(spec.Output) == 0 {
			return Config{}, fmt.Errorf("%s: target %s needs a non-empty output", path, target)
		}
		for flag, mapping := range spec.Flags {
			if !name.MatchString(flag) {
				return Config{}, fmt.Errorf("%s: flag name %s in target %s must be lowercase letters, digits and -, starting with a letter", path, flag, target)
			}
			if flag == "help" {
				return Config{}, fmt.Errorf("%s: target %s may not map a flag named help", path, target)
			}
			if len(mapping) == 0 {
				return Config{}, fmt.Errorf("%s: flag %s in target %s maps to no arguments", path, flag, target)
			}
		}
	}
	return config, nil
}
