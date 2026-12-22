package sharelink

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

var (
	errNothing    = errors.New("não há arquivos para enviar")
	errNotSharing = errors.New("só dá para enviar arquivos e pastas")
)

// changedError says a file is not the one the link offers anymore.
type changedError struct{ name string }

func (e changedError) Error() string { return e.name + " mudou depois que o link foi criado" }

// Content is what a link offers, as it was when the link was made: a file as it is, or a folder or
// several files as one .zip, made while it is sent.
type Content struct {
	Name string
	// Size is exact for a .zip too.
	Size int64
	// Files is how many files a .zip holds, or zero for a file sent as it is.
	Files int

	sources []source
}

// source is a file of the content.
type source struct {
	// name is its slash-separated path inside a .zip.
	name    string
	path    string
	size    int64
	mode    fs.FileMode
	modTime time.Time
}

// Collect takes dragged or picked files and folders. In a .zip each keeps its own name at the top,
// changed only where another system would refuse it or two would meet. A folder brings every
// regular file under it: links inside a folder and empty folders are left out.
func Collect(paths []string) (Content, error) {
	var sources []source
	top := takenNames{}
	asItIs := false
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return Content{}, unreadable(p, err)
		}
		name := top.take(filepath.Base(p))
		switch {
		case info.IsDir():
			err = walk(p, name, &sources)
		case info.Mode().IsRegular():
			asItIs = len(paths) == 1
			err = add(p, name, &sources)
		default:
			err = errNotSharing
		}
		if err != nil {
			return Content{}, err
		}
	}
	if len(sources) == 0 {
		return Content{}, errNothing
	}
	if asItIs {
		return Content{Name: filepath.Base(paths[0]), Size: sources[0].size, sources: sources}, nil
	}
	name := "arquivos.zip"
	if len(paths) == 1 {
		name = safeName(filepath.Base(paths[0])) + ".zip"
	}
	size, err := zipSize(sources)
	return Content{Name: name, Size: size, Files: len(sources), sources: sources}, err
}

func walk(dir, name string, out *[]source) error {
	children, err := os.ReadDir(dir)
	if err != nil {
		return unreadable(dir, err)
	}
	names := takenNames{}
	for _, child := range children {
		from := filepath.Join(dir, child.Name())
		switch {
		case child.IsDir():
			err = walk(from, name+"/"+names.take(child.Name()), out)
		case child.Type().IsRegular():
			err = add(from, name+"/"+names.take(child.Name()), out)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// add opens the file too, so one that can't be read is known before the link exists.
func add(from, name string, out *[]source) error {
	file, err := os.Open(from)
	if err != nil {
		return unreadable(from, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return unreadable(from, err)
	}
	*out = append(*out, source{name: name, path: from, size: info.Size(), mode: info.Mode(), modTime: info.ModTime()})
	return nil
}

func unreadable(p string, err error) error {
	return fmt.Errorf("não consegui ler %s: %w", filepath.Base(p), err)
}

// open reads the content: Size bytes and then io.EOF, or a changedError once a file is not the one
// offered.
func (c Content) open() (io.ReadCloser, error) {
	for _, s := range c.sources {
		if info, err := os.Stat(s.path); err != nil || !s.is(info) {
			return nil, changedError{s.name}
		}
	}
	r, w := io.Pipe()
	s := stream{PipeReader: r, done: make(chan struct{})}
	go func() {
		defer close(s.done)
		var err error
		if c.Files == 0 {
			err = c.sources[0].copyTo(w)
		} else {
			err = writeZip(w, c.sources, zipFile)
		}
		_ = w.CloseWithError(err)
	}()
	return s, nil
}

// stream is closed once no file of the content is open.
type stream struct {
	*io.PipeReader
	done chan struct{}
}

func (s stream) Close() error {
	err := s.PipeReader.Close()
	<-s.done
	return err
}

func (s source) is(info fs.FileInfo) bool {
	return info.Mode().IsRegular() && info.Size() == s.size && info.ModTime().Equal(s.modTime)
}

func (s source) copyTo(w io.Writer) error {
	file, err := os.Open(s.path)
	if err != nil {
		return changedError{s.name}
	}
	defer file.Close()
	if _, err := io.CopyN(w, file, s.size); err != nil {
		return changedError{s.name}
	}
	// Written to while it was being read, what went is neither the old file nor the new one.
	if info, err := file.Stat(); err != nil || !s.is(info) {
		return changedError{s.name}
	}
	return nil
}

// takenNames are the names used in one folder, in lower case: Windows takes "A" and "a" for one.
type takenNames map[string]bool

// take returns name as every system accepts it, and unlike the ones taken before.
func (t takenNames) take(name string) string {
	name = safeName(name)
	free, ext := name, path.Ext(name)
	for n := 2; t[strings.ToLower(free)]; n++ {
		free = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), n, ext)
	}
	t[strings.ToLower(free)] = true
	return free
}

var windowsDevices = []string{"CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$"}

// safeName changes what Windows refuses in a name.
func safeName(name string) string {
	name = strings.Map(func(r rune) rune {
		// RuneError stands for the bytes that aren't text, which Linux allows.
		if r < ' ' || r == 0x7f || r == '�' || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	trimmed := strings.TrimRight(name, " .")
	name = trimmed + strings.Repeat("_", len(name)-len(trimmed))

	stem, _, _ := strings.Cut(strings.ToUpper(name), ".")
	stem = strings.TrimSpace(stem)
	port := len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '0' && stem[3] <= '9'
	if port || slices.Contains(windowsDevices, stem) {
		return "_" + name
	}
	return name
}
