//go:build linux && !android

package window

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/unix"
)

// processName names the window's memfd and its process.
const processName = "shade"

// NameProcess names the window run from memory "shade" in ps and the system
// monitor, where the kernel named it after the memfd's descriptor number.
func NameProcess() {
	name := []byte(processName + "\x00")
	_ = unix.Prctl(unix.PR_SET_NAME, uintptr(unsafe.Pointer(&name[0])), 0, 0, 0)
}

// StopAll stops every window open on this machine, as the uninstall does:
// left open, it would talk to a service that is gone.
func StopAll() {
	stopWindows("/proc", func(pid int) { _ = unix.Kill(pid, unix.SIGTERM) })
}

// stopWindows stops the processes named shade whose arguments open the
// window. Run from memory, a window shows no file in /proc, and only root
// with CAP_SYS_PTRACE could read where its exe points; name and arguments
// anyone can read.
func stopWindows(proc string, stop func(pid int)) {
	dirs, _ := filepath.Glob(filepath.Join(proc, "[0-9]*"))
	for _, dir := range dirs {
		pid, err := strconv.Atoi(filepath.Base(dir))
		if err != nil || pid == os.Getpid() {
			continue
		}
		comm, _ := os.ReadFile(filepath.Join(dir, "comm"))
		cmdline, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
		args := strings.Split(string(bytes.TrimRight(cmdline, "\x00")), "\x00")
		if strings.TrimSpace(string(comm)) == processName && len(cmdline) > 0 && Wanted(args[1:]) {
			stop(pid)
		}
	}
}
