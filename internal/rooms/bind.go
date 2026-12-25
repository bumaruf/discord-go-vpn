package rooms

import (
	"errors"
	"net"
	"runtime"
	"time"

	"golang.zx2c4.com/wireguard/conn"
)

// receivePause keeps a socket that only fails from taking a whole core. A burst of errors comes
// ahead of the relay's packets, which wait for all their pauses.
const receivePause = time.Millisecond

// lastingBind keeps receiving after an error. On Windows a member's address that answers "port
// unreachable" fails a read of the socket shared with the relay, and wireguard-go stops reading
// for good at such an error while it goes on sending.
type lastingBind struct{ conn.Bind }

// newBind wraps only on Windows: elsewhere wireguard-go looks for its own type, to follow the
// system's routes.
func newBind() conn.Bind {
	if runtime.GOOS != "windows" {
		return conn.NewDefaultBind()
	}
	return lastingBind{conn.NewDefaultBind()}
}

func (b lastingBind) Open(port uint16) ([]conn.ReceiveFunc, uint16, error) {
	receivers, port, err := b.Bind.Open(port)
	for i, receive := range receivers {
		receivers[i] = keepReceiving(receive)
	}
	return receivers, port, err
}

func keepReceiving(receive conn.ReceiveFunc) conn.ReceiveFunc {
	return func(bufs [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		for {
			n, err := receive(bufs, sizes, eps)
			if err == nil || errors.Is(err, net.ErrClosed) {
				return n, err
			}
			time.Sleep(receivePause)
		}
	}
}
