//go:build !((linux && !android) || windows)

package rooms

import (
	"errors"
	"net/netip"

	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

type Device struct{}

func Open() (*Device, error) {
	return nil, errors.New("as salas não funcionam neste sistema")
}

func (d *Device) Apply(Config) error               { return nil }
func (d *Device) Handshakes() map[string]Handshake { return nil }
func (d *Device) Traffic() (wg.Traffic, error)     { return wg.Traffic{}, nil }
func (d *Device) Closed() <-chan struct{}          { return nil }
func (d *Device) ListenPort() int                  { return 0 }
func (d *Device) Packets() uint64                  { return 0 }
func (d *Device) SetDirectory(Directory)           {}
func (d *Device) Probe(netip.Addr, Probe)          {}
func (d *Device) Heard() map[netip.Addr]Heard      { return nil }
func (d *Device) Close()                           {}
