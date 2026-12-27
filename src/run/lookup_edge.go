package run

import (
	"errors"
	"io/fs"
	"os/exec"

	"github.com/whaaaley/via/src/paths"
)

// NotFound reports whether err says an executable was not found, rather than found and not started.
// Only a failed search counts: a script whose interpreter is missing is there itself, though starting it reports a missing file too.
func NotFound(err error) bool {
	var search *exec.Error
	return errors.As(err, &search) && (errors.Is(search, exec.ErrNotFound) || errors.Is(search, fs.ErrNotExist))
}

// lookPath finds exe for a command that starts in dir, or in via's own folder when dir is empty.
func lookPath(exe, dir string) (string, error) {
	search := exe
	var err error
	if besideDir(exe, dir) {
		if search, err = paths.Abs(paths.Join(dir, exe)); err != nil {
			return "", &StartError{Executable: exe, Err: err}
		}
	}
	path, err := exec.LookPath(search)
	if err == nil && dir != "" {
		// A relative PATH folder is searched from via's own folder, not from dir.
		path, err = paths.Abs(path)
	}
	if err != nil {
		return "", &StartError{Executable: exe, Err: err}
	}
	return path, nil
}
