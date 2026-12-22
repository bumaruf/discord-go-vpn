package rooms

import (
	"net"
	"net/netip"
	"testing"
)

func TestLANEndpointKeepsOnlyPrivateIPv4OutsideTheRooms(t *testing.T) {
	cases := map[string]bool{
		"192.168.0.10/24": true,
		"10.0.0.5/8":      true,
		"172.16.3.2/16":   true,
		"10.20.7.1/24":    false,
		"203.0.113.9/24":  false,
		"fd00::1/64":      false,
	}
	for cidr, want := range cases {
		ip, ipnet, _ := net.ParseCIDR(cidr)
		ipnet.IP = ip
		ep, ok := lanEndpoint(ipnet, 41000)
		if ok != want {
			t.Errorf("%s: ok = %v, want %v", cidr, ok, want)
		}
		if ok && ep != ip.String()+":41000" {
			t.Errorf("%s: endpoint = %q", cidr, ep)
		}
	}
	if !skipped("docker0") || !skipped("shade0") || !skipped("Tailscale") || !skipped("ZeroTier One [8056c2e21c]") || skipped("eth0") || skipped("Wi-Fi") {
		t.Error("skipped misjudges interface names")
	}
}

func TestAnAddressIsOnTheNetworkThatHoldsIt(t *testing.T) {
	_, home, _ := net.ParseCIDR("192.168.0.10/24")
	for addr, want := range map[string]bool{"192.168.0.11": true, "192.168.1.11": false, "fd00::1": false} {
		if got := holds(home, netip.MustParseAddr(addr)); got != want {
			t.Errorf("holds(%s) = %v, want %v", addr, got, want)
		}
	}
	for name, c := range map[string]struct {
		flags net.Flags
		want  bool
	}{
		"Ethernet":          {net.FlagUp | net.FlagBroadcast | net.FlagMulticast, true},
		"a tun on Linux":    {net.FlagUp | net.FlagPointToPoint | net.FlagMulticast, false},
		"Wintun on Windows": {net.FlagUp, false},
	} {
		if got := isCard(c.flags); got != c.want {
			t.Errorf("isCard(%s) = %v, want %v", name, got, c.want)
		}
	}
	if OnLAN(netip.MustParseAddr("127.0.0.1")) {
		t.Error("this PC itself counts as its network")
	}
}
