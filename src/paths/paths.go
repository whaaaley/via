// Package paths builds paths that reach the file the system reaches.
// path/filepath cleans a .. by its text, so it drops a symlink along with the .. after it, where Unix follows the symlink first.
// Windows resolves .. by text too, so there path/filepath is right.
package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func Join(base, rest string) string {
	if runtime.GOOS == "windows" || base == "" {
		return filepath.Join(base, rest)
	}
	return strings.TrimSuffix(base, "/") + "/" + strings.TrimPrefix(rest, "./")
}

// Dir returns the folder holding path.
func Dir(path string) string {
	if dir, _ := filepath.Split(path); dir != "" {
		return dir
	}
	return "."
}

func Abs(path string) (string, error) {
	if runtime.GOOS == "windows" {
		return filepath.Abs(path)
	}
	if filepath.IsAbs(path) {
		return path, nil
	}
	here, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return Join(here, path), nil
}
