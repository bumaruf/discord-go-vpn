//go:build !windows

package update

import (
	"fmt"
	"os"
	"syscall"
)

func removeOld(string) {}

// The running process keeps the old file's inode, so a rename replaces it in place.
// Under sudo the download belongs to root; it takes the old file's owner so the
// person can still rebuild or delete it.
func replace(exe, downloaded string) error {
	if info, err := os.Stat(exe); err == nil {
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			_ = os.Chown(downloaded, int(st.Uid), int(st.Gid))
		}
	}
	return os.Rename(downloaded, exe)
}

// Relaunch runs the installed release in this process's place, keeping its PID, and
// returns only on failure.
func (i *Installed) Relaunch() error {
	err := syscall.Exec(i.exe, os.Args, append(os.Environ(), relaunchedEnv+"=1"))
	return fmt.Errorf("a versão %s foi instalada, mas não consegui reabrir o programa (abra de novo): %w", i.Version, err)
}
