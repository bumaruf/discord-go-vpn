// Package appdir is the folder, inside the person's config folder, where the
// program keeps their connection token and account session.
package appdir

import (
	"os"
	"path/filepath"
)

const name = "shade"

// Path returns file's path in the folder.
func Path(file string) (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, name, file), nil
}

// WriteFile replaces file whole, readable only by its owner: a write cut short leaves the old one.
func WriteFile(file string, data []byte) error {
	path, err := Path(file)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
