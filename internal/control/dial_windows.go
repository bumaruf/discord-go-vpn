//go:build windows

package control

import (
	"time"

	"github.com/Microsoft/go-winio"
)

// PipeName is where the Windows service listens, besides legacyPipeNames.
const PipeName = `\\.\pipe\shade`

// legacyPipeNames are the pipe's names before the rename (docs/legacy.md):
// a service from before it listens only there, and the service listens there
// too for clients from before it.
var legacyPipeNames = []string{`\\.\pipe\govpn`}

// PipeNames lists where the service listens, the current name first.
func PipeNames() []string { return append([]string{PipeName}, legacyPipeNames...) }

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
