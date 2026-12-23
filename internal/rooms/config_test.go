package rooms

import (
	"encoding/base64"
	"net/netip"
	"strings"
	"testing"
)

func key(b byte) string {
	raw := make([]byte, 32)
	raw[0] = b
	return base64.StdEncoding.EncodeToString(raw)
}

func hexKey(b byte) string {
	return string("0123456789abcdef"[b>>4]) + string("0123456789abcdef"[b&15]) + strings.Repeat("0", 62)
}

func prefixes(s ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(s))
	for i, p := range s {
		out[i] = netip.MustParsePrefix(p)
	}
	return out
}

func noResolve(e string) (string, error) { return e, nil }

func TestAddressesTakeTheRoomsPrefix(t *testing.T) {
	got, err := Addresses([]string{"10.20.7.1/32", "10.20.9.4/32"}, []string{"10.20.7.0/24", "10.20.9.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	want := prefixes("10.20.7.1/24", "10.20.9.4/24")
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("Addresses = %v, want %v", got, want)
	}
	if r := Routes(got); r[0] != netip.MustParsePrefix("10.20.7.0/24") {
		t.Fatalf("Routes = %v", r)
	}
	if _, err := Addresses([]string{"10.20.8.1/32"}, []string{"10.20.7.0/24"}); err == nil {
		t.Fatal("accepted an address outside its room")
	}
	for address, route := range map[string]string{
		"8.8.8.2/32": "8.8.8.0/24", "128.0.0.1/32": "128.0.0.0/1", "10.20.7.1/32": "10.20.0.0/16", "fd00::1/128": "fd00::/64",
	} {
		if got, err := Addresses([]string{address}, []string{route}); err == nil {
			t.Errorf("accepted %v, which takes traffic that isn't a room's", got)
		}
	}
	if _, err := Addresses([]string{"10.20.8.1/32"}, nil); err == nil {
		t.Fatal("accepted mismatched lists")
	}
}

func TestFirstApplyWritesEverything(t *testing.T) {
	next := Config{PrivateKey: key(1), Peers: []Peer{{PublicKey: key(2), Endpoint: "203.0.113.1:51822", AllowedIPs: prefixes("10.20.7.0/24")}}}
	got, err := uapiDelta(Config{}, next, noResolve)
	if err != nil {
		t.Fatal(err)
	}
	want := "private_key=" + hexKey(1) + "\npublic_key=" + hexKey(2) + "\nendpoint=203.0.113.1:51822\nreplace_allowed_ips=true\nallowed_ip=10.20.7.0/24\npersistent_keepalive_interval=25\n"
	if got != want {
		t.Fatalf("uapi:\n%s\nwant:\n%s", got, want)
	}
}

func TestRoomChangeTouchesOnlyAllowedIPs(t *testing.T) {
	relay := Peer{PublicKey: key(2), Endpoint: "203.0.113.1:51822", AllowedIPs: prefixes("10.20.7.0/24")}
	prev := Config{PrivateKey: key(1), Peers: []Peer{relay}}
	relay.AllowedIPs = prefixes("10.20.7.0/24", "10.20.9.0/24")
	got, _ := uapiDelta(prev, Config{PrivateKey: key(1), Peers: []Peer{relay}}, noResolve)
	want := "public_key=" + hexKey(2) + "\nreplace_allowed_ips=true\nallowed_ip=10.20.7.0/24\nallowed_ip=10.20.9.0/24\n"
	if got != want {
		t.Fatalf("uapi:\n%s\nwant:\n%s", got, want)
	}
	if got, _ := uapiDelta(prev, prev, noResolve); got != "" {
		t.Fatalf("unchanged config wrote %q", got)
	}
}

func TestARestartedPeerStartsOver(t *testing.T) {
	relay := Peer{PublicKey: key(2), Endpoint: "203.0.113.1:51822"}
	peer := Peer{PublicKey: key(3), Endpoint: "192.168.0.11:4000", AllowedIPs: prefixes("10.21.7.3/32")}
	prev := Config{PrivateKey: key(1), Peers: []Peer{relay, peer}}
	peer.Restarts = 1
	got, _ := uapiDelta(prev, Config{PrivateKey: key(1), Peers: []Peer{relay, peer}}, noResolve)
	want := "public_key=" + hexKey(3) + "\nremove=true\npublic_key=" + hexKey(3) + "\nendpoint=192.168.0.11:4000\nreplace_allowed_ips=true\nallowed_ip=10.21.7.3/32\npersistent_keepalive_interval=25\n"
	if got != want {
		t.Fatalf("uapi:\n%s\nwant:\n%s", got, want)
	}
}

func TestGonePeersAreRemoved(t *testing.T) {
	prev := Config{PrivateKey: key(1), Peers: []Peer{{PublicKey: key(2)}, {PublicKey: key(3)}}}
	got, _ := uapiDelta(prev, Config{PrivateKey: key(1), Peers: []Peer{{PublicKey: key(2)}}}, noResolve)
	if got != "public_key="+hexKey(3)+"\nremove=true\n" {
		t.Fatalf("uapi = %q", got)
	}
}

func TestAddressDelta(t *testing.T) {
	add, remove := addressDelta(prefixes("10.20.7.1/24", "10.20.8.1/24"), prefixes("10.20.8.1/24", "10.20.9.1/24"))
	if len(add) != 1 || add[0].String() != "10.20.9.1/24" || len(remove) != 1 || remove[0].String() != "10.20.7.1/24" {
		t.Fatalf("add %v remove %v", add, remove)
	}
}
