//go:build windows

package update

import "os"

// Windows refuses to overwrite a running executable but lets it be renamed, so
// the old one moves aside and the next start deletes it.
func leftover(exe string) string { return exe + ".old" }

func removeOld(exe string) { _ = os.Remove(leftover(exe)) }

func replace(exe, downloaded string) error {
	removeOld(exe)
	if err := os.Rename(exe, leftover(exe)); err != nil {
		return err
	}
	if err := os.Rename(downloaded, exe); err != nil {
		_ = os.Rename(leftover(exe), exe)
		return err
	}
	return nil
}
