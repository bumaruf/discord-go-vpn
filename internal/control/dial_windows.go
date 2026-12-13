//go:build windows

package control

import (
	"time"

	"github.com/Microsoft/go-winio"
)

// PipeName is where the Windows service listens.
const PipeName = `\\.\pipe\govpn`

// Dial reaches the service. It fails when the service isn't installed or
// running, which callers take as "run on your own".
func Dial() (*Conn, error) {
	timeout := 2 * time.Second
	c, err := winio.DialPipe(PipeName, &timeout)
	if err != nil {
		return nil, err
	}
	return NewConn(c), nil
}
