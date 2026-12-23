//go:build (linux && !android) || windows

package rooms

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun"

	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

// Device is the room interface. It needs root on Linux and an administrator
// on Windows, which the service provides.
type Device struct {
	mu      sync.Mutex
	tun     tun.Device
	hooks   *hookedTUN
	dev     *device.Device
	name    string
	port    int
	applied Config
}

// Open creates the interface, up and empty; Apply configures it.
func Open() (*Device, error) {
	if err := prepareTUN(); err != nil {
		return nil, err
	}
	tunDev, err := tun.CreateTUN(InterfaceName, wg.DefaultMTU)
	if err != nil {
		return nil, fmt.Errorf("criando a interface das salas: %w", err)
	}
	name, err := tunDev.Name()
	if err != nil {
		tunDev.Close()
		return nil, err
	}
	if err := linkUp(name, wg.DefaultMTU); err != nil {
		tunDev.Close()
		return nil, err
	}
	hooked := newHookedTUN(tunDev)
	dev := device.NewDevice(hooked, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	// A port left at 0 is drawn again each time the link goes down and up, and
	// members aim at the one the server last saw.
	port, err := freeUDPPort()
	if err == nil {
		err = dev.IpcSet(fmt.Sprintf("listen_port=%d\n", port))
	}
	if err != nil {
		dev.Close()
		return nil, fmt.Errorf("abrindo a porta da interface das salas: %w", err)
	}
	hooked.direct.port = uint16(port)
	if err := dev.Up(); err != nil {
		dev.Close()
		return nil, fmt.Errorf("subindo a interface das salas: %w", err)
	}
	if err := openRoutes(name); err != nil {
		dev.Close()
		return nil, err
	}
	// Without a resolver for the domain, rooms still work by address; without
	// the firewall rule, the person can still allow a game when Windows asks.
	_ = setDNS(name)
	_ = allowMembers(name)
	return &Device{tun: tunDev, hooks: hooked, dev: dev, name: name, port: port}, nil
}

// Apply moves the device to cfg, leaving what didn't change alone.
func (d *Device) Apply(cfg Config) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dev == nil {
		return errors.New("a interface das salas está fechada")
	}

	uapi, err := uapiDelta(d.applied, cfg, resolveEndpoint)
	if err != nil {
		return err
	}
	if uapi != "" {
		if err := d.dev.IpcSet(uapi); err != nil {
			return fmt.Errorf("configurando a interface das salas: %w", err)
		}
	}
	add, remove := addressDelta(d.applied.Addresses, cfg.Addresses)
	if len(add)+len(remove) > 0 {
		if err := syncAddresses(d.name, add, remove); err != nil {
			return err
		}
		if err := syncRoutes(d.name, cfg.TakesBroadcasts()); err != nil {
			return err
		}
	}
	d.hooks.direct.set(cfg)
	d.applied = cfg
	return nil
}

// Probe asks the member at p.To, inside its direct peer, to answer from there to from, this
// device's address in a room of theirs.
func (d *Device) Probe(from netip.Addr, p Probe) {
	d.hooks.queueProbe(buildProbe(probeAsk, directSource(from), directDestination(p.To), p.ID))
}

// Heard counts what passed with each member, by address.
func (d *Device) Heard() map[netip.Addr]Heard { return d.hooks.direct.heard() }

// Packets counts what passed between this PC and the members, without the probes, WireGuard's own
// and the broadcasts this PC sends, which Windows does with nobody at it.
func (d *Device) Packets() uint64 { return d.hooks.packets.Load() }

// SetDirectory updates who is in each room, for broadcasts and .shade names.
func (d *Device) SetDirectory(dir Directory) { d.hooks.lan.set(dir) }

// Handshakes returns each peer that ever shook hands, by base64 public key.
func (d *Device) Handshakes() map[string]Handshake {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dev == nil {
		return nil
	}
	uapi, err := d.dev.IpcGet()
	if err != nil {
		return nil
	}
	return parseHandshakes(uapi)
}

// ListenPort is the UDP port of the device's one socket, which the relay and
// the direct peers share: the server sees its NAT mapping, which is what other
// members then aim at.
func (d *Device) ListenPort() int { return d.port }

// Traffic sums every peer's bytes.
func (d *Device) Traffic() (wg.Traffic, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dev == nil {
		return wg.Traffic{}, errors.New("a interface das salas está fechada")
	}
	uapi, err := d.dev.IpcGet()
	if err != nil {
		return wg.Traffic{}, err
	}
	return wg.ParseTraffic(uapi), nil
}

// Closed is done once the device has stopped, as when the interface is deleted under it.
func (d *Device) Closed() <-chan struct{} { return d.dev.Wait() }

// Close removes the interface, and with it its addresses and routes.
func (d *Device) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dev != nil {
		clearDNS(d.name)
		d.dev.Close()
		d.dev = nil
	}
}

func freeUDPPort() (int, error) {
	c, err := net.ListenUDP("udp", &net.UDPAddr{})
	if err != nil {
		return 0, err
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).Port, nil
}

func resolveEndpoint(endpoint string) (string, error) {
	addr, err := net.ResolveUDPAddr("udp", endpoint)
	if err != nil {
		return "", fmt.Errorf("resolvendo %q: %w", endpoint, err)
	}
	return addr.String(), nil
}

// parseHandshakes reads IpcGet's peers, where public_key opens each one.
func parseHandshakes(uapi string) map[string]Handshake {
	out := map[string]Handshake{}
	var current string
	var h Handshake
	for line := range strings.SplitSeq(uapi, "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch k {
		case "public_key":
			current, h = base64FromHex(v), Handshake{}
		case "endpoint":
			h.Endpoint = v
		case "last_handshake_time_sec":
			if sec, err := strconv.ParseInt(v, 10, 64); err == nil && sec > 0 && current != "" {
				h.At = time.Unix(sec, 0)
				out[current] = h
			}
		case "rx_bytes":
			if n, err := strconv.ParseUint(v, 10, 64); err == nil && !h.At.IsZero() {
				h.Received = n
				out[current] = h
			}
		}
	}
	return out
}

func base64FromHex(h string) string {
	raw, err := hex.DecodeString(h)
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(raw)
}
