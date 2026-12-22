//go:build (linux && !android) || windows

package rooms

import (
	"testing"
	"time"
)

func TestParseHandshakes(t *testing.T) {
	uapi := "private_key=" + hexKey(1) + "\nlisten_port=4000\npublic_key=" + hexKey(2) + "\nendpoint=192.168.0.11:40000\nlast_handshake_time_sec=1700000000\nlast_handshake_time_nsec=0\ntx_bytes=7\nrx_bytes=240\npublic_key=" + hexKey(3) + "\nlast_handshake_time_sec=0\n"
	got := parseHandshakes(uapi)
	if len(got) != 1 || !got[key(2)].At.Equal(time.Unix(1700000000, 0)) || got[key(2)].Received != 240 || got[key(2)].Endpoint != "192.168.0.11:40000" {
		t.Fatalf("handshakes = %v", got)
	}
}
