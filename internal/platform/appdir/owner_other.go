//go:build !windows

package appdir

import (
	"os"
	"path/filepath"
	"syscall"
)

// Replaced in tests, which don't run as root.
var (
	isRoot = os.Geteuid() == 0
	chown  = os.Lchown
)

// inheritOwner gives path, just created by root, to its folder's owner.
func inheritOwner(path string) error {
	if !isRoot {
		return nil
	}
	info, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return err
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	return chown(path, int(owner.Uid), int(owner.Gid))
}
