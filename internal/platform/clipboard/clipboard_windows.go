//go:build windows

package clipboard

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const cfUnicodeText = 13

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	openClipboard    = user32.NewProc("OpenClipboard")
	closeClipboard   = user32.NewProc("CloseClipboard")
	getClipboardData = user32.NewProc("GetClipboardData")
	globalLock       = kernel32.NewProc("GlobalLock")
	globalUnlock     = kernel32.NewProc("GlobalUnlock")
)

// Text returns the clipboard's text, or "" when it holds none or another program has it open.
func Text() string {
	if r, _, _ := openClipboard.Call(0); r == 0 {
		return ""
	}
	defer func() { _, _, _ = closeClipboard.Call() }()

	handle, _, _ := getClipboardData.Call(cfUnicodeText)
	if handle == 0 {
		return ""
	}
	ptr, _, _ := globalLock.Call(handle)
	if ptr == 0 {
		return ""
	}
	defer func() { _, _, _ = globalUnlock.Call(handle) }()
	// Converted through its address so vet accepts a pointer that lives outside Go's heap.
	return windows.UTF16PtrToString((*uint16)(*(*unsafe.Pointer)(unsafe.Pointer(&ptr))))
}
