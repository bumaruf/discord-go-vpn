package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
)

const maxItems = 100_000

// Receive proves the secret over conn, takes the sender's files into dir and returns the
// paths of what it saved there: one per file or folder the sender dragged. A file under way
// when the transfer fails is deleted, along with the folders it created that stay empty.
func Receive(ctx context.Context, conn net.Conn, secret, dir string, opt Options) ([]string, error) {
	defer conn.Close()
	c := newStallConn(ctx, conn, opt.stall())
	if err := writeFrame(c, hello{Secret: secret}); err != nil {
		return nil, c.fail(err)
	}
	var m manifest
	if err := readFrame(c, &m, maxFrame); err != nil {
		return nil, c.fail(err)
	}
	if err := checkManifest(m.Items); err != nil {
		return nil, err
	}
	r := &receiver{dir: dir, tops: map[string]string{}}
	saved, err := r.receive(c, m.Items, opt)
	if err != nil {
		r.cleanUp()
		return nil, c.fail(err)
	}
	if err := writeFrame(c, finished{OK: true}); err != nil {
		return nil, c.fail(err)
	}
	return saved, nil
}

type receiver struct {
	dir string
	// tops maps each top-level name in the manifest to the free name it gets in dir.
	tops    map[string]string
	part    string
	created []string
}

func (r *receiver) receive(conn io.Reader, items []Item, opt Options) ([]string, error) {
	var saved []string
	for _, item := range items {
		top, _, _ := strings.Cut(item.Path, "/")
		if _, ok := r.tops[top]; !ok {
			name, err := freeName(r.dir, top)
			if err != nil {
				return nil, err
			}
			r.tops[top] = name
			saved = append(saved, filepath.Join(r.dir, name))
		}
	}
	var done, total int64
	for _, item := range items {
		total += item.Size
	}
	for _, item := range items {
		if err := r.receiveFile(conn, item, func(n int64) {
			done += n
			opt.report(Progress{Path: item.Path, Done: done, Total: total})
		}); err != nil {
			return nil, err
		}
	}
	return saved, nil
}

func (r *receiver) receiveFile(conn io.Reader, item Item, progress func(int64)) error {
	top, rest, _ := strings.Cut(item.Path, "/")
	final := filepath.Join(r.dir, r.tops[top], filepath.FromSlash(rest))
	if err := r.mkdirAll(filepath.Dir(final)); err != nil {
		return err
	}
	r.part = final + ".part"
	f, err := os.OpenFile(r.part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		r.part = ""
		return fmt.Errorf("criando %s: %w", final, err)
	}
	sum := sha256.New()
	n, err := copyChunks(io.MultiWriter(f, sum), conn, item.Size, progress)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n < item.Size {
		return io.ErrUnexpectedEOF
	}
	want := make([]byte, sha256.Size)
	if _, err := io.ReadFull(conn, want); err != nil {
		return err
	}
	if !bytes.Equal(want, sum.Sum(nil)) {
		return ErrCorrupt
	}
	if err := os.Rename(r.part, final); err != nil {
		return err
	}
	r.part = ""
	return nil
}

// mkdirAll creates dir and remembers the folders it made, so a failure can remove them.
func (r *receiver) mkdirAll(dir string) error {
	var missing []string
	for d := dir; d != r.dir; d = filepath.Dir(d) {
		if _, err := os.Lstat(d); err == nil {
			break
		}
		missing = append(missing, d)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for i := len(missing) - 1; i >= 0; i-- {
		r.created = append(r.created, missing[i])
	}
	return nil
}

func (r *receiver) cleanUp() {
	if r.part != "" {
		_ = os.Remove(r.part)
	}
	for i := len(r.created) - 1; i >= 0; i-- {
		_ = os.Remove(r.created[i]) // fails, as it should, on a folder that kept files
	}
}

// freeName returns name, or "name (n).ext" with the lowest n free in dir.
func freeName(dir, name string) (string, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if stem == "" {
		stem, ext = name, ""
	}
	candidate := name
	for n := 1; ; n++ {
		if _, err := os.Lstat(filepath.Join(dir, candidate)); errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
		candidate = fmt.Sprintf("%s (%d)%s", stem, n, ext)
	}
}

// checkManifest refuses anything that could land outside the folder, that Windows can't
// name, or that two items would fight over, before a single byte is written.
func checkManifest(items []Item) error {
	if len(items) == 0 || len(items) > maxItems {
		return errors.New("a lista de arquivos da transferência é inválida")
	}
	files := map[string]bool{}
	for _, item := range items {
		if err := checkPath(item.Path); err != nil {
			return err
		}
		if item.Size < 0 || files[item.Path] {
			return fmt.Errorf("a lista de arquivos da transferência é inválida em %q", item.Path)
		}
		files[item.Path] = true
	}
	for path := range files {
		for dir := filepath.ToSlash(filepath.Dir(filepath.FromSlash(path))); dir != "."; dir = filepath.ToSlash(filepath.Dir(filepath.FromSlash(dir))) {
			if files[dir] {
				return fmt.Errorf("%q é arquivo e pasta ao mesmo tempo na transferência", dir)
			}
		}
	}
	return nil
}

var reservedNames = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true}

func init() {
	for i := range 10 {
		reservedNames[fmt.Sprintf("COM%d", i)] = true
		reservedNames[fmt.Sprintf("LPT%d", i)] = true
	}
}

// checkPath accepts a relative, slash-separated path whose every part Windows and Linux
// can both create.
func checkPath(path string) error {
	invalid := fmt.Errorf("o nome %q não pode ser usado num arquivo recebido", path)
	if path == "" || len(path) > 4096 {
		return invalid
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." || len(part) > 255 {
			return invalid
		}
		if strings.ContainsAny(part, `<>:"\|?*`) || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return invalid
		}
		for _, r := range part {
			if r < 0x20 {
				return invalid
			}
		}
		stem, _, _ := strings.Cut(part, ".")
		if reservedNames[strings.ToUpper(strings.TrimSpace(stem))] {
			return invalid
		}
	}
	return nil
}
