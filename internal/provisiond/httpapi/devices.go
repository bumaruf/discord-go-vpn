package httpapi

import (
	"context"
	"log"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/store"
)

// registerDevice records the machine and returns its device id, or empty without a database.
// A device is the label the client sends (the computer name) plus its os user, within the
// lease's invite when it has one; not an IP, which changes with every lease and network.
func (s *server) registerDevice(ctx context.Context, d store.Device) string {
	if s.store == nil {
		return ""
	}

	d.LastSeenAt = s.now()
	id, err := s.store.RegisterDevice(ctx, d)
	if err != nil {
		// The lease is granted anyway; only the panel loses the device.
		log.Printf("registering device %q: %v", d.Label, err)
		return ""
	}
	return id
}

// deviceBlocked answers false when the database doesn't: leases work without it, so an outage
// must not refuse every client.
func (s *server) deviceBlocked(ctx context.Context, d store.Device) bool {
	return s.blockedFailingOpen(d.Label, func() (bool, error) { return s.store.DeviceBlocked(ctx, d) })
}

// roomDeviceBlocked is deviceBlocked for a room connection, which names its device but not its
// os user.
func (s *server) roomDeviceBlocked(ctx context.Context, accountID, label string) bool {
	return s.blockedFailingOpen(label, func() (bool, error) { return s.store.AccountDeviceBlocked(ctx, accountID, label) })
}

func (s *server) blockedFailingOpen(label string, check func() (bool, error)) bool {
	if s.store == nil {
		return false
	}
	blocked, err := check()
	if err != nil {
		log.Printf("checking whether device %q is blocked: %v", label, err)
		return false
	}
	return blocked
}
