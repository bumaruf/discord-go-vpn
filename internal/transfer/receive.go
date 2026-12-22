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
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxItems = 100_000
	// answerWait bounds how long a receiver waits for the sender to hang up after the answer.
	answerWait = 5 * time.Second
)

// Receive proves the secret over conn, takes the sender's files into dir and returns the
// paths of what it saved there: one per file or folder the sender dragged. A file under way
// when the transfer fails is deleted, along with the folders it created that stay empty.
func Receive(ctx context.Context, conn net.Conn, secret, dir string, opt Options) ([]string, error) {
	c := newStallConn(ctx, conn, opt.stall())
	defer c.Close()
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
	if opt.Content != nil {
		opt.Content(contentOf(m.Items))
	}
	r := &receiver{dir: dir, tops: map[string]string{}, taken: map[string]bool{}}
	saved, err := r.receive(c, m.Items, opt)
	if err != nil {
		r.cleanUp()
		err = c.fail(err)
		if !errors.Is(err, ErrPeerGone) && !errors.Is(err, ErrStalled) {
			problem := problemFailed
			if errors.Is(err, ErrCorrupt) {
				problem = problemCorrupt
			}
			_ = answer(c, finished{Problem: problem})
		}
		return nil, err
	}
	if err := answer(c, finished{OK: true}); err != nil {
		return nil, c.fail(err)
	}
	return saved, nil
}

// answer tells the sender how it went and waits, up to answerWait, for the sender to hang up,
// which it does once it read the answer: the caller takes the direct path down next, and the
// answer still on its way would be lost with it, leaving the sender to stall.
func answer(c *stallConn, f finished) error {
	if err := writeFrame(c, f); err != nil {
		return err
	}
	_ = c.SetReadDeadline(time.Now().Add(answerWait))
	_, _ = io.Copy(io.Discard, c.Conn)
	return nil
}

type receiver struct {
	dir string
	// tops maps each top-level name in the manifest, lowercased, to the free name it gets in
	// dir; taken holds those names, lowercased, so two never land on the same one.
	tops    map[string]string
	taken   map[string]bool
	part    string
	created []string
}

func (r *receiver) receive(conn io.Reader, items []Item, opt Options) ([]string, error) {
	var saved []string
	for _, item := range items {
		top, _, folder := strings.Cut(item.Path, "/")
		key := strings.ToLower(top)
		if _, ok := r.tops[key]; ok {
			continue
		}
		name, err := r.freeName(top, folder)
		if err != nil {
			return nil, err
		}
		r.tops[key], r.taken[strings.ToLower(name)] = name, true
		saved = append(saved, filepath.Join(r.dir, name))
	}
	progress := newTracker(items, opt)
	for i, item := range items {
		if err := r.receiveFile(conn, item, progress.file(i)); err != nil {
			return nil, err
		}
	}
	return saved, nil
}

func (r *receiver) receiveFile(conn io.Reader, item Item, progress func(int64)) error {
	top, rest, _ := strings.Cut(item.Path, "/")
	final := filepath.Join(r.dir, r.tops[strings.ToLower(top)], filepath.FromSlash(rest))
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

// freeName returns name, or "name (n).ext" with the lowest n that is free in dir, that
// this transfer hasn't given out, and whose .part is free too. A folder's name keeps any
// dot it has: "v1.2 (1)".
func (r *receiver) freeName(name string, folder bool) (string, error) {
	stem, ext := name, ""
	if !folder {
		ext = filepath.Ext(name)
		stem = strings.TrimSuffix(name, ext)
		if stem == "" {
			stem, ext = name, ""
		}
	}
	candidate := name
	for n := 1; ; n++ {
		free, err := r.free(candidate)
		if err != nil || free {
			return candidate, err
		}
		candidate = fmt.Sprintf("%s (%d)%s", stem, n, ext)
	}
}

func (r *receiver) free(name string) (bool, error) {
	if r.taken[strings.ToLower(name)] {
		return false, nil
	}
	for _, n := range []string{name, name + ".part"} {
		if _, err := os.Lstat(filepath.Join(r.dir, n)); err == nil {
			return false, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
	}
	return true, nil
}

// checkManifest refuses anything that could land outside the folder, that Windows can't
// name, or that two items would fight over, comparing names as Windows does, before a
// single byte is written.
func checkManifest(items []Item) error {
	if len(items) == 0 || len(items) > maxItems {
		return errors.New("a lista de arquivos da transferência é inválida")
	}
	files := map[string]bool{}
	for _, item := range items {
		if err := checkPath(item.Path); err != nil {
			return err
		}
		key := strings.ToLower(item.Path)
		if item.Size < 0 || files[key] {
			return fmt.Errorf("a lista de arquivos da transferência é inválida em %q", item.Path)
		}
		files[key] = true
	}
	for p := range files {
		for dir := path.Dir(p); dir != "."; dir = path.Dir(dir) {
			if files[dir] {
				return fmt.Errorf("%q é arquivo e pasta ao mesmo tempo na transferência", dir)
			}
		}
	}
	return nil
}

var reservedNames = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true}

func init() {
	for _, digit := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"} {
		reservedNames["COM"+digit] = true
		reservedNames["LPT"+digit] = true
	}
}

// checkPath accepts a relative, slash-separated path whose every part Windows and Linux
// can both create.
func checkPath(p string) error {
	invalid := fmt.Errorf("o nome %q não pode ser usado num arquivo recebido", p)
	if p == "" || len(p) > 4096 {
		return invalid
	}
	for _, part := range strings.Split(p, "/") {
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
