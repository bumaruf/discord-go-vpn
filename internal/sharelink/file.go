package sharelink

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

var (
	errNotAFile    = errors.New("por link vai um arquivo só: para pastas, use o código")
	errFileChanged = errors.New("o arquivo mudou depois que o link foi criado")
)

// File is what a link offers, as it was when the link was made.
type File struct {
	Name string
	Size int64

	path    string
	modTime time.Time
}

func OpenFile(path string) (File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return File{}, fmt.Errorf("não consegui ler %s: %w", filepath.Base(path), err)
	}
	if !info.Mode().IsRegular() {
		return File{}, errNotAFile
	}
	f, err := os.Open(path)
	if err != nil {
		return File{}, fmt.Errorf("não consegui ler %s: %w", filepath.Base(path), err)
	}
	_ = f.Close()
	return File{Name: filepath.Base(path), Size: info.Size(), path: path, modTime: info.ModTime()}, nil
}

// open fails when the file is no longer the one the link offers.
func (f File) open() (*os.File, error) {
	file, err := os.Open(f.path)
	if err != nil {
		return nil, errFileChanged
	}
	if err := f.unchanged(file); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

func (f File) unchanged(file *os.File) error {
	info, err := file.Stat()
	if err != nil || info.Size() != f.Size || !info.ModTime().Equal(f.modTime) {
		return errFileChanged
	}
	return nil
}
