package rooms

import (
	"net"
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
	if !skipped("docker0") || !skipped("shade0") || !skipped("govpn0") || skipped("eth0") {
		t.Error("skipped misjudges interface names")
	}
}
