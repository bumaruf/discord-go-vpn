//go:build windows

package update

import (
	"fmt"
	"os"
	"path/filepath"
)

// maxAside bounds the replaced executables still running: a window waiting for its share link
// keeps its own while the service updates again.
const maxAside = 10

func removeOld(exe string) {
	matches, _ := filepath.Glob(exe + ".old*")
	for _, path := range matches {
		_ = os.Remove(path)
	}
}

// Windows refuses to overwrite a running executable but lets it be renamed, so the old one moves
// aside until nothing runs from it.
func replace(exe, downloaded string) error {
	removeOld(exe)
	aside, err := moveAside(exe)
	if err != nil {
		return err
	}
	if err := os.Rename(downloaded, exe); err != nil {
		_ = os.Rename(aside, exe)
		return err
	}
	return nil
}

func moveAside(exe string) (aside string, err error) {
	for i := range maxAside {
		aside = exe + ".old"
		if i > 0 {
			aside = fmt.Sprintf("%s%d", aside, i)
		}
		if err = os.Rename(exe, aside); err == nil {
			return aside, nil
		}
	}
	return "", err
}
