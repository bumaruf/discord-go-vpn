// Package profile decides where the tunnel configuration comes from: a .conf
// file, which wins when present, or a lease from provisiond.
package profile

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

type Source struct {
	Config *wg.Config
	Origin string

	// RenewFailures delivers the lease's failed renewals; nil for a file profile.
	RenewFailures <-chan error

	closeFn func()
}

// Close releases the lease, if any. It is safe to call more than once.
func (s *Source) Close() {
	if s.closeFn != nil {
		s.closeFn()
		s.closeFn = nil
	}
}

// Provisioning is where to lease from: the server and the account's session. Label is the
// device's name in the panel; empty means the hostname.
type Provisioning struct {
	Server  string
	Session string
	Label   string
}

func (p Provisioning) Configured() bool { return p.Server != "" && p.Session != "" }

func Open(path string, prov Provisioning) (*Source, error) {
	if path != "" {
		cfg, err := wg.Load(path)
		if err != nil {
			return nil, err
		}
		return &Source{Config: cfg, Origin: "arquivo próprio (" + filepath.Base(path) + ")"}, nil
	}

	if prov.Configured() {
		client := &Client{Server: prov.Server, Session: prov.Session, Label: prov.Label}
		lease, err := client.Acquire()
		if err != nil {
			return nil, fmt.Errorf("não consegui obter um acesso: %w", err)
		}
		return &Source{
			Config:        lease.Config,
			Origin:        LeaseOrigin,
			RenewFailures: lease.RenewFailures(),
			closeFn:       lease.Release,
		}, nil
	}

	return nil, ErrNoProfile
}

// LeaseOrigin names a profile leased from provisiond on screen.
const LeaseOrigin = "acesso do servidor"

// ErrNoProfile separates "there is nowhere to get a configuration from" from a
// read failure.
var ErrNoProfile = errors.New("nenhum perfil disponível")
