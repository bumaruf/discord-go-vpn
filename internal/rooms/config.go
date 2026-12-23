// Package rooms is the client's room interface: a TUN device driven by
// wireguard-go in this process, so the same code runs on Linux and Windows and
// later sees the room's broadcasts. The server is always a peer holding every
// room's /24, the relay; direct peers to other members come on top of it.
package rooms

import (
	"fmt"
	"net/netip"
	"slices"
	"sort"
	"strings"

	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

// InterfaceName names the device on both systems.
const InterfaceName = "shade0"

// keepaliveSeconds keeps the NAT mapping toward each peer open.
const keepaliveSeconds = 25

type Peer struct {
	PublicKey  string // base64
	Endpoint   string // host:port, resolved when applied
	AllowedIPs []netip.Prefix
	// Members are the room addresses behind a direct peer, and Direct whether their traffic goes
	// to it instead of the relay.
	Members []netip.Addr
	Direct  bool
	// Plain has the direct peer carry the room addresses themselves, for a v1 client.
	Plain bool
	// Restarts changes to have the peer start over, with a handshake to Endpoint right away.
	// For a new endpoint alone wireguard-go sends none within 5 s of its last handshake or of
	// answering the member's, even if the answer was lost on a way that only works from there.
	Restarts int
}

type Config struct {
	PrivateKey string // base64
	// Addresses are the device's address in each room, with the room's prefix
	// length, so each room's route picks its own source address.
	Addresses []netip.Prefix
	Peers     []Peer
}

// Addresses pairs the server's /32 addresses with the rooms' /24 routes, which
// come in the same order, into addresses with the room's prefix length.
func Addresses(addresses, routes []string) ([]netip.Prefix, error) {
	if len(addresses) != len(routes) {
		return nil, fmt.Errorf("o servidor mandou %d endereços para %d salas", len(addresses), len(routes))
	}
	out := make([]netip.Prefix, 0, len(addresses))
	for i := range addresses {
		addr, err := netip.ParsePrefix(addresses[i])
		if err != nil {
			return nil, fmt.Errorf("endereço inválido do servidor: %w", err)
		}
		route, err := netip.ParsePrefix(routes[i])
		if err != nil {
			return nil, fmt.Errorf("faixa de sala inválida do servidor: %w", err)
		}
		// Anything wider would take traffic that isn't the rooms' to the server.
		if !roomsRange.Contains(route.Addr()) || route.Bits() < roomBits {
			return nil, fmt.Errorf("a faixa %s, que o servidor mandou, não é de uma sala", route)
		}
		if !route.Contains(addr.Addr()) {
			return nil, fmt.Errorf("o endereço %s não está na faixa %s", addr.Addr(), route)
		}
		out = append(out, netip.PrefixFrom(addr.Addr(), route.Bits()))
	}
	return out, nil
}

// Routes returns the rooms' networks behind addresses, which the relay carries.
func Routes(addresses []netip.Prefix) []netip.Prefix {
	out := make([]netip.Prefix, len(addresses))
	for i, a := range addresses {
		out[i] = a.Masked()
	}
	return out
}

// TakesBroadcasts says whether 255.255.255.255 goes to the rooms instead of the PC's own LAN:
// only with an address in some room.
func (c Config) TakesBroadcasts() bool { return len(c.Addresses) > 0 }

// uapiDelta writes the UAPI that takes a device configured with prev to next
// without touching peers that stay, so their sessions survive a room change.
func uapiDelta(prev, next Config, resolve func(string) (string, error)) (string, error) {
	var b strings.Builder
	if next.PrivateKey != prev.PrivateKey {
		key, err := wg.HexKey(next.PrivateKey)
		if err != nil {
			return "", fmt.Errorf("chave privada: %w", err)
		}
		fmt.Fprintf(&b, "private_key=%s\n", key)
	}

	old := map[string]Peer{}
	for _, p := range prev.Peers {
		old[p.PublicKey] = p
	}
	kept := map[string]bool{}
	for _, p := range next.Peers {
		kept[p.PublicKey] = true
		was, existed := old[p.PublicKey]
		if existed && samePeer(was, p) {
			continue
		}
		key, err := wg.HexKey(p.PublicKey)
		if err != nil {
			return "", fmt.Errorf("chave do peer: %w", err)
		}
		if existed && was.Restarts != p.Restarts {
			fmt.Fprintf(&b, "public_key=%s\nremove=true\n", key)
			existed = false
		}
		fmt.Fprintf(&b, "public_key=%s\n", key)
		if p.Endpoint != "" && (!existed || was.Endpoint != p.Endpoint) {
			endpoint, err := resolve(p.Endpoint)
			if err != nil {
				return "", err
			}
			fmt.Fprintf(&b, "endpoint=%s\n", endpoint)
		}
		b.WriteString("replace_allowed_ips=true\n")
		for _, ip := range p.AllowedIPs {
			fmt.Fprintf(&b, "allowed_ip=%s\n", ip)
		}
		if !existed {
			fmt.Fprintf(&b, "persistent_keepalive_interval=%d\n", keepaliveSeconds)
		}
	}

	var gone []string
	for key := range old {
		if !kept[key] {
			gone = append(gone, key)
		}
	}
	sort.Strings(gone)
	for _, k := range gone {
		key, err := wg.HexKey(k)
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, "public_key=%s\nremove=true\n", key)
	}
	return b.String(), nil
}

func samePeer(a, b Peer) bool {
	return a.Endpoint == b.Endpoint && a.Restarts == b.Restarts && slices.Equal(a.AllowedIPs, b.AllowedIPs)
}

// addressDelta says which addresses to add and remove to go from prev to next.
func addressDelta(prev, next []netip.Prefix) (add, remove []netip.Prefix) {
	for _, a := range next {
		if !slices.Contains(prev, a) {
			add = append(add, a)
		}
	}
	for _, a := range prev {
		if !slices.Contains(next, a) {
			remove = append(remove, a)
		}
	}
	return add, remove
}
