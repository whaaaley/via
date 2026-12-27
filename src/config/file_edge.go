package config

import "os"

// inspect says what went wrong when the system was asked about path itself, not about what a link leads to.
func inspect(path string) error {
	_, err := os.Lstat(path)
	return err
}

func read(path string) ([]byte, error) { return os.ReadFile(path) }
