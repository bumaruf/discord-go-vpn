//go:build (linux && !android) || windows

package rooms

import (
	"testing"
	"time"
)

func TestParseHandshakes(t *testing.T) {
	uapi := "private_key=" + hexKey(1) + "\nlisten_port=4000\npublic_key=" + hexKey(2) + "\nlast_handshake_time_sec=1700000000\nlast_handshake_time_nsec=0\npublic_key=" + hexKey(3) + "\nlast_handshake_time_sec=0\n"
	got := parseHandshakes(uapi)
	if len(got) != 1 || !got[key(2)].Equal(time.Unix(1700000000, 0)) {
		t.Fatalf("handshakes = %v", got)
	}
}
