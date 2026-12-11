// Package appdir is the folder, inside the person's config folder, where the
// program keeps their connection token and account session.
package appdir

import (
	"os"
	"path/filepath"
)

const (
	name = "govpn"
	// legacyName is the folder before the rename (docs/legacy.md).
	legacyName = "discord-go-vpn"
)

// Path returns file's path in the folder, moving the folder from its old name
// the first time.
func Path(file string) (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, name)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		legacy := filepath.Join(base, legacyName)
		if _, err := os.Stat(legacy); err == nil && os.Rename(legacy, dir) != nil {
			// Unmovable, as when another user owns it: keep reading it where it is.
			dir = legacy
		}
	}
	return filepath.Join(dir, file), nil
}
