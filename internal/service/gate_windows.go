//go:build windows

package service

import (
	"net"

	"github.com/Microsoft/go-winio"

	"github.com/bumaruf/discord-go-vpn/internal/control"
)

// pipeSDDL lets SYSTEM and administrators in fully, and the person logged in at
// the computer read and write; nobody connecting over the network does.
const pipeSDDL = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GRGW;;;IU)"

type pipeGate struct{}

// listen opens the named pipe, whose ACL is the whole check.
func listen(*Options) (net.Listener, gate, error) {
	ln, err := winio.ListenPipe(control.PipeName, &winio.PipeConfig{SecurityDescriptor: pipeSDDL})
	if err != nil {
		return nil, nil, err
	}
	return ln, pipeGate{}, nil
}

func (pipeGate) acceptable(net.Conn) bool { return true }

// useSession has nothing to take: Discord opens in the console session's own
// environment (internal/discord).
func (pipeGate) useSession(map[string]string) {}

func (pipeGate) cleanup() {}
