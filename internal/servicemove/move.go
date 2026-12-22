// Package servicemove swaps the Windows service registered under an old name
// for the current one (docs/legacy.md) without ever leaving the machine
// without one: the old service goes only once the new one answers. It drives
// the Service Control Manager through SCM, so tests run it anywhere.
package servicemove

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The service's name, and the one before the Shade rename (docs/legacy.md).
const (
	Name       = "shade"
	LegacyName = "govpn"
)

// Names are both, the current one first.
var Names = []string{Name, LegacyName}

// SCM is the part of the Service Control Manager a move drives. Starting a running service,
// and stopping or deleting one that is gone, succeed: another process may have just done it.
type SCM interface {
	Exists(name string) bool
	Create(s Service) error
	Start(name string) error
	// Stop returns once the service stopped.
	Stop(name string) error
	Delete(name string) error
}

type Service struct {
	Name        string
	Exe         string
	DisplayName string
	Description string
}

// Plan is a swap of the service From for To, whose binary is a copy of Source.
type Plan struct {
	From string
	// FromDir is the folder From ran from, removed once From is gone.
	FromDir string
	To      Service
	Source  string
	// Marker holds the version whose move failed, so it isn't tried again at every start.
	Marker string
}

type Mover struct {
	SCM SCM
	// Answers reports whether To answers on its pipe, and the release it runs.
	Answers func() (version string, ok bool)
	Wait    time.Duration
	// Version is the running release; "dev" never moves.
	Version string
}

// Move is run by the old service before it serves: it installs and starts To
// beside it and, once To answers, deletes From, which the caller then leaves
// by stopping. moved says whether it did; failing, it undoes To and marks the
// version, and the old service serves as before. A To already registered is
// a move cut short, so To is the install: Move only finishes it.
func (m *Mover) Move(p Plan) (moved bool, err error) {
	if m.Version == "" || m.Version == "dev" || !m.SCM.Exists(p.From) {
		return false, nil
	}
	if !m.SCM.Exists(p.To.Name) {
		if m.failedBefore(p) {
			return false, nil
		}
		err := CopyBinary(p.Source, p.To.Exe)
		if err != nil {
			m.undo(p)
		} else {
			err = m.bringUp(p, false)
		}
		if err != nil {
			_ = os.WriteFile(p.Marker, []byte(m.Version+"\n"), 0o644)
			return false, err
		}
	} else if err := m.start(p, false); err != nil {
		return false, err
	}
	return true, m.SCM.Delete(p.From)
}

// Install is the person's install: it puts To in place, replacing a running
// To or From. From, running this release, holds To's pipe too, so it stops
// first and starts again if To fails. waited says another process installed or
// moved until now (Acquire): a To it left serving this release stays as it is.
func (m *Mover) Install(p Plan, waited bool) error {
	fresh := !m.SCM.Exists(p.To.Name)
	version, answers := m.Answers()
	done := waited && !fresh && answers && version == m.Version
	if !done {
		if err := CopyBinary(p.Source, p.To.Exe); err != nil {
			if fresh {
				m.undo(p)
			}
			return err
		}
	}
	old := m.SCM.Exists(p.From)
	if old {
		if err := m.SCM.Stop(p.From); err != nil {
			return err
		}
	}
	if err := m.bringUp(p, !done); err != nil {
		if old {
			err = errors.Join(err, m.SCM.Start(p.From))
		}
		return err
	}
	if old {
		return m.SCM.Delete(p.From)
	}
	return nil
}

// RemoveLeftovers removes FromDir once From is gone: while From is
// registered, its binary there may still have to serve.
func (m *Mover) RemoveLeftovers(p Plan) {
	if p.FromDir != "" && !m.SCM.Exists(p.From) {
		_ = os.RemoveAll(p.FromDir)
	}
}

// bringUp starts To, registering it if needed; restart restarts a running
// To, for its new binary. On failure it undoes a To it registered, while one
// registered before stays, being the install.
func (m *Mover) bringUp(p Plan, restart bool) error {
	fresh := !m.SCM.Exists(p.To.Name)
	var err error
	if fresh {
		err = m.SCM.Create(p.To)
	}
	if err == nil {
		err = m.start(p, restart && !fresh)
	}
	if err != nil && fresh {
		m.undo(p)
	}
	return err
}

// start starts To unless it answers already, and waits until it answers.
func (m *Mover) start(p Plan, restart bool) error {
	if restart {
		if err := m.SCM.Stop(p.To.Name); err != nil {
			return err
		}
	}
	if _, ok := m.Answers(); !ok {
		if err := m.SCM.Start(p.To.Name); err != nil {
			return err
		}
	}
	deadline := time.Now().Add(m.Wait)
	for {
		if _, ok := m.Answers(); ok {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("o serviço %s não respondeu", p.To.Name)
		}
		time.Sleep(m.Wait / 20)
	}
}

func (m *Mover) undo(p Plan) {
	if m.SCM.Exists(p.To.Name) {
		_ = m.SCM.Stop(p.To.Name)
		_ = m.SCM.Delete(p.To.Name)
	}
	_ = os.RemoveAll(filepath.Dir(p.To.Exe))
}

func (m *Mover) failedBefore(p Plan) bool {
	data, _ := os.ReadFile(p.Marker)
	return strings.TrimSpace(string(data)) == m.Version
}

// CopyBinary copies src to dst, which may be running: Windows can't replace a
// running binary but can move it aside, as update does.
func CopyBinary(src, dst string) error {
	if same, err := SamePath(src, dst); err != nil || same {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), "copy-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	old := dst + ".old"
	_ = os.Remove(old)
	if err := os.Rename(dst, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		_ = os.Rename(old, dst)
		return err
	}
	_ = os.Remove(old)
	return nil
}

// SamePath reports whether a and b are the same file; a missing b isn't.
func SamePath(a, b string) (bool, error) {
	ia, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	ib, err := os.Stat(b)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return os.SameFile(ia, ib), nil
}

// ExeOf is the executable of a service's command line, quoted or not.
func ExeOf(command string) string {
	if rest, ok := strings.CutPrefix(command, `"`); ok {
		exe, _, _ := strings.Cut(rest, `"`)
		return exe
	}
	exe, _, _ := strings.Cut(command, " ")
	return exe
}
