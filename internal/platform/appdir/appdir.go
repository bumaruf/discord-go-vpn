// Package appdir is the folder, inside the person's config folder, where the
// program keeps their connection token and account session.
package appdir

import (
	"os"
	"path/filepath"
)

const name = "shade"

// legacyNames are the folder's names before each rename, newest first
// (docs/legacy.md).
var legacyNames = []string{"govpn", "discord-go-vpn"}

// Path returns file's path in the folder, moving the folder from its newest
// old name the first time.
func Path(file string) (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, name)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		for _, legacyName := range legacyNames {
			legacy := filepath.Join(base, legacyName)
			if _, err := os.Stat(legacy); err != nil {
				continue
			}
			if os.Rename(legacy, dir) != nil {
				// Unmovable, as when another user owns it: keep reading it where it is.
				dir = legacy
			}
			break
		}
	}
	return filepath.Join(dir, file), nil
}

// WriteFile replaces file whole, readable only by its owner: a write cut short leaves the old one.
func WriteFile(file string, data []byte) error {
	path, err := Path(file)
	if err != nil {
		return err
	}
	return Replace(path, data)
}

// Replace is WriteFile for a file anywhere, creating its folder.
func Replace(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
