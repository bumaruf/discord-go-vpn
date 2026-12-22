package servicemode

import (
	"errors"

	"github.com/bumaruf/discord-go-vpn/internal/servicemove"
)

// Moving is the Windows service's start, before it serves. From the install's binary it
// serves; from any other it runs as the old service, which a v1 install registered and
// v1.1.3's update replaced in place: it moves to the current one, registers the install as
// service install does and removes the v1's files. The v1 app beside it becomes a copy of the
// install instead: the person's session starts it and their links open it, which only that
// session can change, so at their next login it reopens the install, which does (Opening).
type Moving struct {
	// Exe is this executable; Installed is the install's.
	Exe, Installed string
	// Lock waits for whoever is installing, moving or removing the service. The install's own
	// service never takes it: the holder waits for that service to answer.
	Lock func() (release func(), err error)
	// Move is servicemove.Mover.Move, true once the current service took over.
	Move func() (bool, error)
	// RemoveOldFolder is servicemove.Mover.RemoveLeftovers.
	RemoveOldFolder func()
	// Register gives every user the installed exe: shortcut, links, the list of apps.
	Register func(exe string) error
	// RemoveV1 removes paths once this process, which holds them, is gone.
	RemoveV1 func(paths []string)
}

// Run reports whether this service was deleted and stops now.
func (m Moving) Run() (bool, error) {
	if same, _ := servicemove.SamePath(m.Exe, m.Installed); same {
		m.RemoveOldFolder()
		return false, nil
	}
	release, err := m.Lock()
	if err != nil {
		return false, err
	}
	defer release()
	moved, err := m.Move()
	if !moved {
		return false, err
	}
	err = errors.Join(err, m.Register(m.Installed))
	var remove []string
	for _, path := range v1Files(m.Exe) {
		switch {
		case legacyApp(path):
			err = errors.Join(err, servicemove.CopyBinary(m.Installed, path))
		case !appFile(path):
			remove = append(remove, path)
		}
	}
	if len(remove) > 0 {
		m.RemoveV1(remove)
	}
	return true, err
}
