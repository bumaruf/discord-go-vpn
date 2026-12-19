package servicemode

import (
	"github.com/bumaruf/discord-go-vpn/internal/servicemove"
)

// Moving is the Windows service's start, before it serves. From the install's binary it
// serves; from any other it runs as the old service, which a v1 install registered and
// v1.1.3's update replaced in place: it moves to the current one, registers the install as
// service install does and removes the v1's leftovers.
type Moving struct {
	// Exe is this executable; Installed is the install's.
	Exe, Installed string
	// Move is servicemove.Mover.Move, true once the current service took over.
	Move func() (bool, error)
	// RemoveOldFolder is servicemove.Mover.RemoveLeftovers.
	RemoveOldFolder func()
	// Register gives every user the installed exe: shortcut, links, the list of apps.
	Register func(exe string) error
	// RemoveLeftovers removes paths once this process, which holds them, is gone.
	RemoveLeftovers func(paths []string)
}

// Run reports whether this service was deleted and stops now.
func (m Moving) Run() (bool, error) {
	if same, _ := servicemove.SamePath(m.Exe, m.Installed); same {
		m.RemoveOldFolder()
		return false, nil
	}
	moved, err := m.Move()
	if !moved {
		return false, err
	}
	err = m.Register(m.Installed)
	if left := leftovers(m.Exe); len(left) > 0 {
		m.RemoveLeftovers(left)
	}
	return true, err
}
