package sharelink

import (
	"net"
	"net/netip"
	"strings"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"

	"github.com/bumaruf/discord-go-vpn/internal/rooms"
)

// stunServer tells each side its public address. There is no TURN: a file never goes through a server.
const stunServer = "stun:stun.cloudflare.com:3478"

const (
	// gatherTimeout is how long an answer waits for this PC's addresses; it goes with those found.
	gatherTimeout = 3 * time.Second
	// disconnectedAfter and failedAfter without hearing the browser end a visit.
	disconnectedAfter = 5 * time.Second
	failedAfter       = 15 * time.Second
	keepaliveEvery    = 2 * time.Second
)

// Connection is the kind of path a visit took, with no address.
type Connection string

const (
	ConnectionLANIPv4      Connection = "lan_ipv4"
	ConnectionLANIPv6      Connection = "lan_ipv6"
	ConnectionInternetIPv4 Connection = "internet_ipv4"
	ConnectionInternetIPv6 Connection = "internet_ipv6"
)

// directOnly keeps the rooms and the Discord tunnel out of the paths, on both sides: a room
// address could take the file through the relay. The browser's own addresses are filtered after
// their .local names are resolved, and so are the ones first seen in a packet.
func directOnly(e *webrtc.SettingEngine) {
	keep := func(ip net.IP) bool {
		addr, ok := netip.AddrFromSlice(ip)
		return ok && !rooms.IsRoomAddress(addr)
	}
	e.SetInterfaceFilter(func(name string) bool {
		// Hyper-V moves a PC's own network to a vEthernet interface.
		return !rooms.IsVirtualInterface(name) || strings.HasPrefix(name, "vEthernet")
	})
	e.SetIPFilter(keep)
	e.SetRemoteIPFilter(keep)
	e.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4, webrtc.NetworkTypeUDP6})
}

func settings() webrtc.SettingEngine {
	var e webrtc.SettingEngine
	directOnly(&e)
	e.SetICEMulticastDNSMode(ice.MulticastDNSModeQueryOnly)
	e.SetSTUNGatherTimeout(gatherTimeout)
	e.SetICETimeouts(disconnectedAfter, failedAfter, keepaliveEvery)
	return e
}

// connectionOf names the path pc took, empty when there is none.
func connectionOf(pc *webrtc.PeerConnection) Connection {
	sctp := pc.SCTP()
	if sctp == nil || sctp.Transport() == nil {
		return ""
	}
	pair, err := sctp.Transport().ICETransport().GetSelectedCandidatePair()
	if err != nil || pair == nil {
		return ""
	}
	return classify(pair.Local.Address, pair.Remote.Address)
}

func classify(localAddr, remoteAddr string) Connection {
	local, _ := netip.ParseAddr(localAddr)
	local = local.Unmap()
	if strings.HasSuffix(remoteAddr, ".local") {
		// Only this network could have resolved it.
		if local.Is4() {
			return ConnectionLANIPv4
		}
		return ConnectionLANIPv6
	}
	remote, err := netip.ParseAddr(remoteAddr)
	if err != nil {
		return ""
	}
	remote = remote.Unmap()
	if remote.Is4() {
		if remote.IsPrivate() || remote.IsLoopback() || remote.IsLinkLocalUnicast() {
			return ConnectionLANIPv4
		}
		return ConnectionInternetIPv4
	}
	// Global IPv6 addresses reach a neighbour too: the same /64 is the same network.
	sameNetwork := local.Is6() && netip.PrefixFrom(local, 64).Masked().Contains(remote)
	if sameNetwork || remote.IsPrivate() || remote.IsLoopback() || remote.IsLinkLocalUnicast() {
		return ConnectionLANIPv6
	}
	return ConnectionInternetIPv6
}
