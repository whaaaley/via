package keep

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/whaaaley/via/lib/filelock"
)

// resolve follows the symlinks on the way to dir.
func resolve(dir string) (string, error) { return filepath.EvalSymlinks(dir) }

func read(path string) (data []byte, err error) {
	err = filelock.WhenFree(func() (err error) {
		data, err = os.ReadFile(path)
		return err
	})
	return data, err
}

// lock makes the folder and holds the lock on path.
func lock(folder, path string, create bool) (func(), error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	flag := os.O_RDONLY
	if create {
		flag = os.O_CREATE | os.O_RDWR
	}
	return filelock.Lock(path, flag)
}

// replace writes text beside file and then puts it in its place, so nobody reads half of it.
func replace(file, text string) error {
	part, err := os.CreateTemp(filepath.Dir(file), "keep-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(part.Name())
	_, err = part.WriteString(text)
	if err := errors.Join(err, part.Close()); err != nil {
		return err
	}
	return filelock.Rename(part.Name(), file)
}
