package tray

import (
	"os"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

var (
	procFindWindowW            = user32.NewProc("FindWindowW")
	procShellNotifyIconGetRect = shell32.NewProc("Shell_NotifyIconGetRect")
)

type notifyIconIdentifier struct {
	CbSize   uint32
	HWnd     syscall.Handle
	UID      uint32
	GUIDItem [16]byte
}

// inNotificationArea asks the shell where t's icon is, which it answers only for an icon it holds.
func inNotificationArea(t *Tray) bool {
	id := notifyIconIdentifier{HWnd: t.hwnd, UID: t.data.UID}
	id.CbSize = uint32(unsafe.Sizeof(id))
	var rect [4]int32
	hr, _, _ := procShellNotifyIconGetRect.Call(uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&rect)))
	return hr == 0
}

func TestTheIconReachesTheNotificationAreaAndLeavesOnClose(t *testing.T) {
	taskbar, _ := syscall.UTF16PtrFromString("Shell_TrayWnd")
	if found, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(taskbar)), 0); found == 0 {
		// CI's runner has a desktop session, so there the test must run.
		if os.Getenv("CI") != "" {
			t.Fatal("no taskbar in CI's session")
		}
		t.Skip("no taskbar in this session (a service or SSH logon): the tray can't be shown")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	tr, err := New("Shade")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !inNotificationArea(tr) {
		tr.Close()
		t.Fatal("the shell does not hold the icon")
	}
	tr.SetTooltip("Shade — conectado")
	if got := syscall.UTF16ToString(tr.data.SzTip[:]); got != "Shade — conectado" {
		t.Errorf("tooltip = %q", got)
	}
	tr.Close()
	if inNotificationArea(tr) {
		t.Error("the icon lingers after Close")
	}
}
