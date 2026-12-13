//go:build !windows

package control

import (
	"net"
	"time"
)

// SocketPath is where the service listens; systemd creates its directory.
// A service still under the unit from before the rename (docs/legacy.md)
// listens in that unit's directory, LegacySocketPath.
const (
	SocketPath       = "/run/govpn/control.sock"
	LegacySocketPath = "/run/discord-go-vpn/control.sock"
)

// Dial reaches the service. It fails when the service isn't installed or
// running, which callers take as "run on your own".
func Dial() (*Conn, error) {
	conn, err := DialPath(SocketPath)
	if err != nil {
		if legacy, legacyErr := DialPath(LegacySocketPath); legacyErr == nil {
			return legacy, nil
		}
	}
	return conn, err
}

func DialPath(path string) (*Conn, error) {
	c, err := net.DialTimeout("unix", path, 2*time.Second)
	if err != nil {
		return nil, err
	}
	return NewConn(c), nil
}
