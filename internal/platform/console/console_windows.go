//go:build windows

package console

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	attachConsole         = kernel32.NewProc("AttachConsole")
	getConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
)

// OwnsConsole reports whether this process is its console's only user, which
// means a double click created the console and Windows closes it on exit.
func OwnsConsole() bool {
	if getConsoleProcessList.Find() != nil {
		return false
	}

	var pids [4]uint32
	n, _, _ := getConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	return n == 1
}

func IsElevated() bool {
	var sid *windows.SID
	err := windows.AllocateAndInitializeSid(
		&windows.SECURITY_NT_AUTHORITY, 2,
		windows.SECURITY_BUILTIN_DOMAIN_RID,
		windows.DOMAIN_ALIAS_RID_ADMINS,
		0, 0, 0, 0, 0, 0, &sid)
	if err != nil {
		return false
	}
	defer func() { _ = windows.FreeSid(sid) }()

	member, err := windows.Token(0).IsMember(sid)
	return err == nil && member
}

// Elevate relaunches this program through the UAC prompt and reports whether
// the elevated copy started; the caller must then exit.
func Elevate() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	// SW_NORMAL: the elevated copy's window carries on the work.
	return RunElevated(exe, elevationArgs(os.Args[1:]), windows.SW_NORMAL) == nil
}

// elevationArgs quotes each argument, so a path with spaces reaches the elevated copy whole.
// ComposeCommandLine would quote the first one by the program name's rules, which ShellExecute's
// parameters don't follow.
func elevationArgs(args []string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = windows.EscapeArg(a)
	}
	return strings.Join(quoted, " ")
}

// RunElevated starts exe with args as administrator, after the UAC prompt, without waiting.
func RunElevated(exe, args string, show int32) error {
	_, err := runElevated(exe, args, show, false)
	return err
}

// RunElevatedAndWait runs exe with args as administrator, after the UAC prompt, and returns
// its exit code; a declined prompt is windows.ERROR_CANCELLED.
func RunElevatedAndWait(exe, args string, show int32) (uint32, error) {
	return runElevated(exe, args, show, true)
}

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	size        uint32
	mask        uint32
	window      windows.Handle
	verb        *uint16
	file        *uint16
	parameters  *uint16
	directory   *uint16
	show        int32
	instApp     windows.Handle
	idList      uintptr
	class       *uint16
	keyClass    windows.Handle
	hotKey      uint32
	iconMonitor windows.Handle
	process     windows.Handle
}

const seeMaskNoCloseProcess = 0x40

var shellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

func runElevated(exe, args string, show int32, wait bool) (uint32, error) {
	info := shellExecuteInfo{show: show}
	info.size = uint32(unsafe.Sizeof(info))
	info.verb, _ = syscall.UTF16PtrFromString("runas")
	info.file, _ = syscall.UTF16PtrFromString(exe)
	// Elevated, Windows would start in system32 and miss the profile beside the
	// executable.
	info.directory, _ = syscall.UTF16PtrFromString(filepath.Dir(exe))
	if args != "" {
		info.parameters, _ = syscall.UTF16PtrFromString(args)
	}
	if wait {
		info.mask = seeMaskNoCloseProcess
	}
	if ok, _, err := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 0, err
	}
	if !wait || info.process == 0 {
		return 0, nil
	}
	defer func() { _ = windows.CloseHandle(info.process) }()
	if _, err := windows.WaitForSingleObject(info.process, windows.INFINITE); err != nil {
		return 0, err
	}
	var code uint32
	return code, windows.GetExitCodeProcess(info.process, &code)
}

// Report shows a result a person must read: printed when the process has a console or
// its output is redirected, otherwise, as in the window program (-H windowsgui), in a
// message box.
func Report(text string, failed bool) {
	if printable(os.Stdout) {
		printResult(text, failed)
		return
	}
	icon := uint32(windows.MB_ICONINFORMATION)
	if failed {
		icon = windows.MB_ICONERROR
	}
	body, _ := windows.UTF16PtrFromString(text)
	title, _ := windows.UTF16PtrFromString("Shade")
	_, _ = windows.MessageBox(0, body, title, icon|windows.MB_OK|windows.MB_SETFOREGROUND)
}

// AttachParentConsole gives a window program started from a console that console's output and
// Ctrl+C; a program with a console of its own, or with its output redirected, keeps it.
func AttachParentConsole() {
	if printable(os.Stdout) {
		return
	}
	const attachParentProcess = ^uintptr(0)
	if r, _, _ := attachConsole.Call(attachParentProcess); r == 0 {
		return
	}
	// The standard handles were set, empty, when the process started.
	if out, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = out, out
		log.SetOutput(out)
	}
}

func printable(f *os.File) bool {
	if f == nil {
		return false
	}
	t, err := windows.GetFileType(windows.Handle(f.Fd()))
	return err == nil && t != windows.FILE_TYPE_UNKNOWN
}

// HoldWindow waits for Enter when the console is ours, so the final message
// stays readable.
func HoldWindow() {
	if !OwnsConsole() {
		return
	}
	fmt.Print("\npressione Enter para fechar…")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}
