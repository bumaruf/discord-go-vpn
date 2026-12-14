package rooms

import (
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// roomsRange holds every room; an address in it is never a LAN endpoint.
var roomsRange = netip.MustParsePrefix("10.20.0.0/16")

// skippedInterfaces are virtual links whose addresses no other PC reaches.
var skippedInterfaces = []string{InterfaceName, legacyInterfaceName, "docker", "br-", "veth", "virbr", "wg", "tailscale", "zt", "vEthernet"}

// LANEndpoints lists this PC's private IPv4 addresses with port, for members
// behind the same router to reach it without leaving the network.
func LANEndpoints(port int) []string {
	ifaces, err := net.Interfaces()
	if err != nil || port <= 0 {
		return nil
	}
	var out []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || skipped(iface.Name) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ep, ok := lanEndpoint(a, port); ok {
				out = append(out, ep)
			}
		}
	}
	return out
}

func lanEndpoint(a net.Addr, port int) (string, bool) {
	ipnet, ok := a.(*net.IPNet)
	if !ok {
		return "", false
	}
	addr, ok := netip.AddrFromSlice(ipnet.IP)
	if !ok {
		return "", false
	}
	addr = addr.Unmap()
	if !addr.Is4() || !addr.IsPrivate() || roomsRange.Contains(addr) {
		return "", false
	}
	return net.JoinHostPort(addr.String(), strconv.Itoa(port)), true
}

func skipped(name string) bool {
	for _, prefix := range skippedInterfaces {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}
