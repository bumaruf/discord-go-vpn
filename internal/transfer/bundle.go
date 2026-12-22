package transfer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Bundle is what a sender sends: the files under the paths a person dragged in or picked.
type Bundle struct {
	entries []entry
}

type entry struct {
	Item
	source string
}

func (b Bundle) Files() int { return len(b.entries) }

func (b Bundle) Bytes() int64 {
	var total int64
	for _, e := range b.entries {
		total += e.Size
	}
	return total
}

func (b Bundle) Content() Content { return contentOf(b.items()) }

// Content names what a transfer carries: its only file or folder at the top, or nothing when
// there are several.
type Content struct {
	Name   string
	Folder bool
}

func contentOf(items []Item) Content {
	var only Content
	for i, item := range items {
		top, _, folder := strings.Cut(item.Path, "/")
		if i > 0 && top != only.Name {
			return Content{}
		}
		only = Content{Name: top, Folder: folder}
	}
	return only
}

func (b Bundle) items() []Item {
	out := make([]Item, len(b.entries))
	for i, e := range b.entries {
		out[i] = e.Item
	}
	return out
}

// Collect turns dragged or picked files and folders into a bundle. Each keeps its own name at the top
// of the receiver's folder, and a folder brings every regular file under it: links inside a
// folder and empty folders are left out.
func Collect(paths []string) (Bundle, error) {
	var b Bundle
	names := map[string]bool{}
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return Bundle{}, fmt.Errorf("lendo %s: %w", p, err)
		}
		name := filepath.Base(p)
		// Case-insensitive, as Windows would save them.
		key := strings.ToLower(name)
		if names[key] {
			return Bundle{}, fmt.Errorf("dois itens se chamam %q; renomeie um deles para enviar os dois", name)
		}
		names[key] = true
		if !info.IsDir() {
			if err := b.add(name, p, info); err != nil {
				return Bundle{}, err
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
			return b.add(name+"/"+filepath.ToSlash(rel), file, info)
		})
		if err != nil {
			return Bundle{}, fmt.Errorf("lendo %s: %w", p, err)
		}
	}
	if len(b.entries) == 0 {
		return Bundle{}, errors.New("não há arquivos para enviar")
	}
	if err := checkManifest(b.items()); err != nil {
		return Bundle{}, err
	}
	return b, nil
}

// Again is b as its files are now, to send them once more. It fails naming the ones that are gone.
func (b Bundle) Again() (Bundle, error) {
	now := Bundle{entries: make([]entry, len(b.entries))}
	var gone []string
	for i, e := range b.entries {
		info, err := os.Stat(e.source)
		switch {
		case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || err == nil && !info.Mode().IsRegular():
			gone = append(gone, e.Path)
			continue
		case err != nil:
			return Bundle{}, fmt.Errorf("lendo %s: %w", e.source, err)
		}
		e.Size = info.Size()
		now.entries[i] = e
	}
	switch more := len(gone) - 1; {
	case more == 0:
		return Bundle{}, fmt.Errorf("não encontrei %s neste PC", gone[0])
	case more == 1:
		return Bundle{}, fmt.Errorf("não encontrei %s e mais 1 arquivo neste PC", gone[0])
	case more > 1:
		return Bundle{}, fmt.Errorf("não encontrei %s e mais %d arquivos neste PC", gone[0], more)
	}
	return now, nil
}

func (b *Bundle) add(path, source string, info fs.FileInfo) error {
	if !info.Mode().IsRegular() {
		return nil
	}
	if err := checkPath(path); err != nil {
		return fmt.Errorf("%s: o nome não vale no Windows ou no Linux; renomeie para enviar", source)
	}
	b.entries = append(b.entries, entry{Item: Item{Path: path, Size: info.Size()}, source: source})
	return nil
}
