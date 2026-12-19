//go:build linux

package sysinstall

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
)

// oldDropIn is a drop-in of an old install's unit, and what it says for the
// current unit.
type oldDropIn struct {
	path    string
	carried []byte
}

// oldDropIns lists the drop-ins of the old installs still present, newest
// first. Carried over, they run the current binary where they named an old
// one: the old path ends up a link, which a self-update would replace with a
// file the current unit never runs.
func (in *Installer) oldDropIns() []oldDropIn {
	var bins []string
	for _, old := range Legacies() {
		bins = append(bins, old.Bin, Current().Bin)
	}
	carry := strings.NewReplacer(bins...)
	var found []oldDropIn
	for _, old := range Legacies() {
		if !in.present(old) {
			continue
		}
		paths, _ := filepath.Glob(filepath.Join(in.at(old.DropIns), "*.conf"))
		for _, p := range paths {
			if data, err := os.ReadFile(p); err == nil {
				found = append(found, oldDropIn{path: p, carried: []byte(carry.Replace(string(data)))})
			}
		}
	}
	return found
}

func (in *Installer) carriedPath(d oldDropIn) string {
	return filepath.Join(in.at(Current().DropIns), filepath.Base(d.path))
}

// bringDropIns gives the current unit the old units' drop-ins, without
// replacing one of its own.
func (in *Installer) bringDropIns() error {
	for _, d := range in.oldDropIns() {
		dst := in.carriedPath(d)
		if _, err := os.Lstat(dst); err == nil {
			continue
		}
		if err := writeFile(dst, d.carried, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// dropCopiedDropIns undoes bringDropIns.
func (in *Installer) dropCopiedDropIns() {
	for _, d := range in.oldDropIns() {
		dst := in.carriedPath(d)
		if data, err := os.ReadFile(dst); err == nil && bytes.Equal(data, d.carried) {
			_ = os.Remove(dst)
		}
	}
	_ = os.Remove(in.at(Current().DropIns))
}
