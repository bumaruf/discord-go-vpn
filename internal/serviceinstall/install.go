// Package serviceinstall puts Shade's Windows service in place: the program in its folder,
// and the service registered from there and running. It drives the Service Control Manager
// through SCM, so tests run it anywhere.
package serviceinstall

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Name is the service's.
const Name = "shade"

// v1Name is v1's service, which would hold the pipe Service answers on (docs/legacy.md).
const v1Name = "govpn"

// SCM is the part of the Service Control Manager an install drives. Starting a running service,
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

type Installer struct {
	SCM SCM
	// Service is what is installed, whose binary is a copy of Source.
	Service Service
	Source  string
	// Answers reports whether Service answers on its pipe, and the release it runs.
	Answers func() (version string, ok bool)
	Wait    time.Duration
	// Version is the running release.
	Version string
}

// Install puts the service in place, replacing a running one. waited says another process
// installed until now (Acquire): a service it left serving this release stays as it is.
func (in *Installer) Install(waited bool) error {
	if in.SCM.Exists(v1Name) {
		if err := errors.Join(in.SCM.Stop(v1Name), in.SCM.Delete(v1Name)); err != nil {
			return err
		}
	}
	fresh := !in.SCM.Exists(in.Service.Name)
	if waited && !fresh {
		if version, answers := in.Answers(); answers && version == in.Version {
			return nil
		}
	}
	err := CopyBinary(in.Source, in.Service.Exe)
	if err == nil {
		err = in.bringUp(fresh)
	}
	if err != nil && fresh {
		in.undo()
	}
	return err
}

// bringUp registers the service or restarts it, for its new binary, and waits until it answers.
func (in *Installer) bringUp(fresh bool) error {
	if fresh {
		if err := in.SCM.Create(in.Service); err != nil {
			return err
		}
	} else if err := in.SCM.Stop(in.Service.Name); err != nil {
		return err
	}
	if err := in.SCM.Start(in.Service.Name); err != nil {
		return err
	}
	deadline := time.Now().Add(in.Wait)
	for {
		if _, ok := in.Answers(); ok {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("o serviço %s não respondeu", in.Service.Name)
		}
		time.Sleep(in.Wait / 20)
	}
}

func (in *Installer) undo() {
	if in.SCM.Exists(in.Service.Name) {
		_ = in.SCM.Stop(in.Service.Name)
		_ = in.SCM.Delete(in.Service.Name)
	}
	_ = os.RemoveAll(filepath.Dir(in.Service.Exe))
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

// exeOf is the executable of a service's command line, quoted or not.
func exeOf(command string) string {
	if rest, ok := strings.CutPrefix(command, `"`); ok {
		exe, _, _ := strings.Cut(rest, `"`)
		return exe
	}
	exe, _, _ := strings.Cut(command, " ")
	return exe
}
