//go:build windows

package control

import (
	"errors"
	"net"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	"github.com/bumaruf/discord-go-vpn/internal/servicemove"
)

// Dial reaches the service. It fails when the service isn't installed or
// running.
func Dial() (*Conn, error) { return dialFirst(PipeNames(), dialService) }

func DialPipe(name string) (*Conn, error) {
	timeout := 2 * time.Second
	c, err := winio.DialPipe(name, &timeout)
	if err != nil {
		return nil, err
	}
	return NewConn(c), nil
}

var errNotTheService = errors.New("quem respondeu no lugar do serviço do Shade não é ele")

// dialService refuses a pipe another program serves: anyone on the PC can create one under a free
// name, and would be handed the account's session.
func dialService(name string) (*Conn, error) {
	conn, err := DialPipe(name)
	if err != nil {
		return nil, err
	}
	if !servedByService(conn.Raw()) {
		_ = conn.Close()
		return nil, errNotTheService
	}
	return conn, nil
}

func servedByService(c net.Conn) bool {
	pipe, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return false
	}
	var server uint32
	if err := windows.GetNamedPipeServerProcessId(windows.Handle(pipe.Fd()), &server); err != nil {
		return false
	}
	// Not mgr.Connect, which asks for an administrator's rights.
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseServiceHandle(manager) }()
	for _, name := range servicemove.Names {
		if pid, err := servicePID(manager, name); err == nil && pid != 0 && pid == server {
			return true
		}
	}
	return false
}

func servicePID(manager windows.Handle, name string) (uint32, error) {
	utf16, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	service, err := windows.OpenService(manager, utf16, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return 0, err
	}
	defer func() { _ = windows.CloseServiceHandle(service) }()
	var status windows.SERVICE_STATUS_PROCESS
	var needed uint32
	err = windows.QueryServiceStatusEx(service, windows.SC_STATUS_PROCESS_INFO,
		(*byte)(unsafe.Pointer(&status)), uint32(unsafe.Sizeof(status)), &needed)
	return status.ProcessId, err
}
