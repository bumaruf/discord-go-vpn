//go:build windows

package service

import (
	"net"
	"time"

	"github.com/Microsoft/go-winio"

	"github.com/bumaruf/discord-go-vpn/internal/control"
)

// pipeSDDL lets SYSTEM and administrators in fully, and the person logged in at
// the computer read and write; nobody connecting over the network does.
const pipeSDDL = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GRGW;;;IU)"

type pipeGate struct{}

// listen opens the named pipes, whose ACL is the whole check. The service
// from before the rename may still hold an old name for a while, so those
// open once it lets go.
func listen(*Options) (net.Listener, gate, error) {
	names := control.PipeNames()
	current, err := listenPipe(names[0])
	if err != nil {
		return nil, nil, err
	}
	lns := []net.Listener{current}
	for _, name := range names[1:] {
		lns = append(lns, retryListen(func() (net.Listener, error) { return listenPipe(name) }, 5*time.Second))
	}
	return joinListeners(lns), pipeGate{}, nil
}

func listenPipe(name string) (net.Listener, error) {
	return winio.ListenPipe(name, &winio.PipeConfig{SecurityDescriptor: pipeSDDL})
}

func (pipeGate) acceptable(net.Conn) bool { return true }

// useSession has nothing to take: Discord opens in the console session's own
// environment (internal/discord).
func (pipeGate) useSession(map[string]string) {}

func (pipeGate) cleanup() {}
