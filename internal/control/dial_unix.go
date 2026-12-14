//go:build !windows

package control

import (
	"net"
	"time"
)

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
