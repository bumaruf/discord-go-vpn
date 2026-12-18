package servicemove

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/bumaruf/discord-go-vpn/internal/platform/console"
)

// Stopped says the service is registered but not running, read with the rights any user has.
func Stopped() bool {
	s, ok := openRegistered()
	if !ok {
		return false
	}
	defer func() { _ = windows.CloseServiceHandle(s) }()
	var st windows.SERVICE_STATUS
	return windows.QueryServiceStatus(s, &st) == nil && st.CurrentState == windows.SERVICE_STOPPED
}

// Executable is the registered service's binary.
func Executable() (string, error) {
	s, ok := openRegistered()
	if !ok {
		return "", windows.ERROR_SERVICE_DOES_NOT_EXIST
	}
	defer func() { _ = windows.CloseServiceHandle(s) }()
	var needed uint32
	if err := windows.QueryServiceConfig(s, nil, 0, &needed); needed == 0 {
		return "", err
	}
	buf := make([]byte, needed)
	cfg := (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&buf[0]))
	if err := windows.QueryServiceConfig(s, cfg, needed, &needed); err != nil {
		return "", err
	}
	return ExeOf(windows.UTF16PtrToString(cfg.BinaryPathName)), nil
}

// StartElevated runs the registered service's own binary as administrator to start it, as
// a person can't; it returns once that process is launched.
func StartElevated() error {
	exe, err := Executable()
	if err != nil {
		return err
	}
	return console.RunElevated(exe, "service start", windows.SW_HIDE)
}

// Registered tells which services are registered, with the rights any user has: the SCM a
// Mover drives needs an administrator's.
type Registered struct{}

func (Registered) Exists(name string) bool {
	s, ok := open(name)
	if ok {
		_ = windows.CloseServiceHandle(s)
	}
	return ok
}

// openRegistered opens the current service, or the old one: during a move both may be
// registered, and the current one is the install.
func openRegistered() (windows.Handle, bool) {
	for _, name := range Names {
		if s, ok := open(name); ok {
			return s, true
		}
	}
	return 0, false
}

// open opens a service with the rights any user has.
func open(name string) (windows.Handle, bool) {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return 0, false
	}
	defer func() { _ = windows.CloseServiceHandle(m) }()
	n, _ := windows.UTF16PtrFromString(name)
	s, err := windows.OpenService(m, n, windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG)
	return s, err == nil
}
