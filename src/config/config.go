package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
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

func validName(s string) bool {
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
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	defer f.Close()
	var config Config
	dec := toml.NewDecoder(f)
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
	if config.Version != 1 {
		return Config{}, fmt.Errorf("%s has version %d, and via reads version 1", path, config.Version)
	}
	for target, spec := range config.Targets {
		if !validName(target) {
			return Config{}, fmt.Errorf("%s: target name %s must be lowercase letters, digits and -, starting with a letter", path, target)
		}
		if len(spec.Argv) == 0 {
			return Config{}, fmt.Errorf("%s: target %s needs a non-empty argv", path, target)
		}
		if spec.Output != nil && len(spec.Output) == 0 {
			return Config{}, fmt.Errorf("%s: target %s needs a non-empty output", path, target)
		}
		for flag, mapping := range spec.Flags {
			if !validName(flag) {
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
