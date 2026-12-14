//go:build windows

package control

import (
	"time"

	"github.com/Microsoft/go-winio"
)

// Dial reaches the service. It fails when the service isn't installed or
// running, which callers take as "run on your own".
func Dial() (*Conn, error) { return dialFirst(PipeNames(), dialPipe) }

func dialPipe(name string) (*Conn, error) {
	timeout := 2 * time.Second
	c, err := winio.DialPipe(name, &timeout)
	if err != nil {
		return nil, err
	}
	return NewConn(c), nil
}
