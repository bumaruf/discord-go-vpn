package rooms

import (
	"errors"
	"net"
	"time"

	"golang.zx2c4.com/wireguard/conn"
)

// maxReceivePause is the longest wait between reads of a socket that keeps failing.
const maxReceivePause = time.Second

// lastingBind keeps receiving after an error. On Windows a member's address that answers "port
// unreachable" fails a read of the socket shared with the relay, and wireguard-go stops reading
// for good at such an error while it goes on sending.
type lastingBind struct{ conn.Bind }

func newBind() conn.Bind { return lastingBind{conn.NewDefaultBind()} }

func (b lastingBind) Open(port uint16) ([]conn.ReceiveFunc, uint16, error) {
	receivers, port, err := b.Bind.Open(port)
	for i, receive := range receivers {
		receivers[i] = keepReceiving(receive)
	}
	return receivers, port, err
}

func keepReceiving(receive conn.ReceiveFunc) conn.ReceiveFunc {
	return func(bufs [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		for pause := time.Millisecond; ; pause = min(2*pause, maxReceivePause) {
			n, err := receive(bufs, sizes, eps)
			if err == nil || errors.Is(err, net.ErrClosed) {
				return n, err
			}
			time.Sleep(pause)
		}
	}
}
