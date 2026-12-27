package keep

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/whaaaley/via/lib/filelock"
)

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

func read(path string) (data []byte, err error) {
	err = filelock.WhenFree(func() (err error) {
		data, err = os.ReadFile(path)
		return err
	})
	return data, err
}

// lock makes the folder and holds the lock on path, or holds nothing on a system without locks.
func lock(folder, path string, create bool) (func(), error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	flag := os.O_RDONLY
	if create {
		flag = os.O_CREATE | os.O_RDWR
	}
	unlock, err := filelock.Lock(path, flag)
	if errors.Is(err, filelock.ErrNone) {
		return func() {}, nil
	}
	return unlock, err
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
