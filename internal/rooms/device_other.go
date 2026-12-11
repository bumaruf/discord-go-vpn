//go:build !((linux && !android) || windows)

package rooms

import (
	"errors"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

type Device struct{}

func Open() (*Device, error) {
	return nil, errors.New("as salas não funcionam neste sistema")
}

func (d *Device) Apply(Config) error               { return nil }
func (d *Device) Handshakes() map[string]time.Time { return nil }
func (d *Device) Traffic() (wg.Traffic, error)     { return wg.Traffic{}, nil }
func (d *Device) Closed() <-chan struct{}          { return nil }
func (d *Device) ListenPort() int                  { return 0 }
func (d *Device) SetDirectory(Directory)           {}
func (d *Device) Close()                           {}
