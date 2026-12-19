//go:build !windows

package servicemode

// OpenFromInstall: on Linux, the install is sysinstall's.
func OpenFromInstall([]string) (bool, int) { return true, 0 }
