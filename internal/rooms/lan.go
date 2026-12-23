package rooms

import (
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// roomsRange holds every room; an address in it is never a LAN endpoint.
var roomsRange = netip.MustParsePrefix("10.20.0.0/16")

// roomBits is the prefix length of one room.
const roomBits = 24

// skippedInterfaces are virtual links whose addresses no other PC reaches.
var skippedInterfaces = []string{
	InterfaceName, "docker", "br-", "veth", "virbr", "wg", "tailscale", "zt", "zerotier", "hamachi", "radmin", "openvpn", "vethernet",
}

// LANEndpoints lists this PC's private IPv4 addresses with port, for members
// behind the same router to reach it without leaving the network.
func LANEndpoints(port int) []string {
	if port <= 0 {
		return nil
	}
	var out []string
	eachAddress(func(_ net.Interface, a net.Addr) {
		if ep, ok := lanEndpoint(a, port); ok {
			out = append(out, ep)
		}
	})
	return out
}

// OnLAN says whether addr is on a network this PC has a card on.
func OnLAN(addr netip.Addr) bool {
	found := false
	eachAddress(func(iface net.Interface, a net.Addr) {
		found = found || isCard(iface.Flags) && holds(a, addr)
	})
	return found
}

// isCard tells Ethernet and Wi-Fi from a VPN's link, whatever its name. A TAP adapter passes as
// Ethernet.
func isCard(flags net.Flags) bool {
	return flags&net.FlagBroadcast != 0 && flags&net.FlagPointToPoint == 0
}

func holds(network net.Addr, addr netip.Addr) bool {
	ipnet, ok := network.(*net.IPNet)
	return ok && ipnet.Contains(addr.AsSlice())
}

// eachAddress goes through the addresses of the interfaces that are up and lead to a network.
func eachAddress(fn func(net.Interface, net.Addr)) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || skipped(iface.Name) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			fn(iface, a)
		}
	}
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
	name = strings.ToLower(name)
	for _, prefix := range skippedInterfaces {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}
