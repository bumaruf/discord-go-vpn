//go:build !windows

package control

import (
	"net"
	"time"
)

// SocketPath is where the service listens; systemd creates its directory.
// A service under a unit from before a rename (docs/legacy.md) listens in that
// unit's directory, one of legacySocketPaths.
const SocketPath = "/run/shade/control.sock"

var legacySocketPaths = []string{"/run/govpn/control.sock", "/run/discord-go-vpn/control.sock"}

// SocketPaths lists where a service may listen, the current name first.
func SocketPaths() []string { return append([]string{SocketPath}, legacySocketPaths...) }

// Dial reaches the service. It fails when the service isn't installed or
// running, which callers take as "run on your own".
func Dial() (*Conn, error) { return dialFirst(SocketPaths(), DialPath) }

func DialPath(path string) (*Conn, error) {
	c, err := net.DialTimeout("unix", path, 2*time.Second)
	if err != nil {
		return nil, err
	}
	return NewConn(c), nil
}
