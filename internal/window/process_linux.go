//go:build linux && !android

package window

import (
	"unsafe"

	"golang.org/x/sys/unix"
)

// NameProcess names the window run from memory "shade" in ps and the system
// monitor, where the kernel named it after the memfd's descriptor number.
func NameProcess() {
	name := []byte("shade\x00")
	_ = unix.Prctl(unix.PR_SET_NAME, uintptr(unsafe.Pointer(&name[0])), 0, 0, 0)
}
