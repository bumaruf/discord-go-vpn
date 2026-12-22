package appdir

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Marked reports whether Mark left file in the folder.
func Marked(file string) bool {
	path, err := Path(file)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// Mark leaves an empty file in the folder. What it creates gets the owner of
// the folder it is created in: a run with sudo may keep the person's HOME, and
// a folder of root's there would lock their own programs out.
func Mark(file string) error {
	path, err := Path(file)
	if err != nil {
		return err
	}
	if err := makeDir(filepath.Dir(path)); err != nil {
		return err
	}
	// O_EXCL also refuses a link, which root would follow.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return errors.Join(f.Close(), inheritOwner(path))
}

func makeDir(dir string) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	if err := makeDir(filepath.Dir(dir)); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	return inheritOwner(dir)
}
