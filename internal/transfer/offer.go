package transfer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Offer is what a sender sends: the files under the paths a person dragged in.
type Offer struct {
	items   []Item
	sources []string // the file behind each item
}

func (o Offer) Files() int { return len(o.items) }

func (o Offer) Bytes() int64 {
	var total int64
	for _, item := range o.items {
		total += item.Size
	}
	return total
}

// Collect turns dragged files and folders into an offer. Each keeps its own name at the top
// of the receiver's folder, and a folder brings every file under it; links and empty folders
// are left out.
func Collect(paths []string) (Offer, error) {
	var o Offer
	names := map[string]bool{}
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return Offer{}, fmt.Errorf("lendo %s: %w", p, err)
		}
		name := filepath.Base(p)
		if names[name] {
			return Offer{}, fmt.Errorf("dois itens se chamam %q; renomeie um deles para enviar os dois", name)
		}
		names[name] = true
		if !info.IsDir() {
			if err := o.add(name, p, info); err != nil {
				return Offer{}, err
			}
			continue
		}
		err = filepath.WalkDir(p, func(file string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(p, file)
			if err != nil {
				return err
			}
			return o.add(name+"/"+filepath.ToSlash(rel), file, info)
		})
		if err != nil {
			return Offer{}, fmt.Errorf("lendo %s: %w", p, err)
		}
	}
	if len(o.items) == 0 {
		return Offer{}, errors.New("não há arquivos para enviar")
	}
	return o, nil
}

func (o *Offer) add(path, source string, info fs.FileInfo) error {
	if !info.Mode().IsRegular() {
		return nil
	}
	if err := checkPath(path); err != nil {
		return fmt.Errorf("%s: o nome não vale no Windows ou no Linux; renomeie para enviar", source)
	}
	o.items = append(o.items, Item{Path: path, Size: info.Size()})
	o.sources = append(o.sources, source)
	return nil
}
