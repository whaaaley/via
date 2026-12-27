package paths

import (
	"os"
	"path/filepath"
)

func currentFolder() (string, error) { return os.Getwd() }

// absolute asks Windows for the path from the current folder.
func absolute(path string) (string, error) { return filepath.Abs(path) }
