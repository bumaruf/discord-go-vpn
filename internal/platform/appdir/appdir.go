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

// Find returns file's path in the folder under base, another user's config folder, by its
// current name or else its newest old one, without moving it; "" when neither exists.
func Find(base, file string) string {
	for _, n := range append([]string{name}, legacyNames...) {
		if _, err := os.Stat(filepath.Join(base, n)); err == nil {
			return filepath.Join(base, n, file)
		}
	}
	return ""
}
