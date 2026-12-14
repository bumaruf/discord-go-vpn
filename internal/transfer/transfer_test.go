package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

const secret = "c2VncmVkby1kYS10cmFuc2ZlcmVuY2lh"

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tree lists every file under dir with its content, by slash path.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln
}

type result struct {
	saved []string
	err   error
}

// run sends offer from one side and receives it into dst on the other, which alone reports progress.
func run(t *testing.T, offer Offer, dst string, opt Options) (got result, sendErr error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ln := listen(t)
	sent := make(chan error, 1)
	go func() { sent <- Serve(ctx, ln, secret, offer, Options{StallTimeout: opt.StallTimeout}) }()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	got.saved, got.err = Receive(ctx, conn, secret, dst, opt)
	return got, <-sent
}

func TestFoldersAndFilesArriveWithTheirStructure(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "fotos", "praia.jpg"), "areia")
	write(t, filepath.Join(src, "fotos", "2026", "natal.jpg"), "arvore")
	write(t, filepath.Join(src, "nota.txt"), "oi")

	offer, err := Collect([]string{filepath.Join(src, "fotos"), filepath.Join(src, "nota.txt")})
	if err != nil {
		t.Fatal(err)
	}
	if offer.Files() != 3 || offer.Bytes() != int64(len("areia")+len("arvore")+len("oi")) {
		t.Errorf("offer = %d files, %d bytes", offer.Files(), offer.Bytes())
	}

	var last Progress
	got, sendErr := run(t, offer, dst, Options{Progress: func(p Progress) { last = p }})
	if sendErr != nil || got.err != nil {
		t.Fatalf("send = %v, receive = %v", sendErr, got.err)
	}
	want := map[string]string{"fotos/praia.jpg": "areia", "fotos/2026/natal.jpg": "arvore", "nota.txt": "oi"}
	if g := tree(t, dst); !equal(g, want) {
		t.Errorf("received %v, want %v", g, want)
	}
	sort.Strings(got.saved)
	if len(got.saved) != 2 || got.saved[0] != filepath.Join(dst, "fotos") || got.saved[1] != filepath.Join(dst, "nota.txt") {
		t.Errorf("saved = %v", got.saved)
	}
	if last.Done != offer.Bytes() || last.Total != offer.Bytes() {
		t.Errorf("last progress = %+v, want all %d bytes", last, offer.Bytes())
	}
}

func TestEmptyFileArrives(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "vazio"), "")
	offer, err := Collect([]string{filepath.Join(src, "vazio")})
	if err != nil {
		t.Fatal(err)
	}
	if got, sendErr := run(t, offer, dst, Options{}); sendErr != nil || got.err != nil {
		t.Fatalf("send = %v, receive = %v", sendErr, got.err)
	}
	if g := tree(t, dst); !equal(g, map[string]string{"vazio": ""}) {
		t.Errorf("received %v", g)
	}
}

func TestNamesAlreadyThereGetANumber(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "nota.txt"), "nova")
	write(t, filepath.Join(src, "fotos", "a.jpg"), "nova")
	write(t, filepath.Join(dst, "nota.txt"), "velha")
	write(t, filepath.Join(dst, "nota (1).txt"), "velha")
	write(t, filepath.Join(dst, "fotos", "b.jpg"), "velha")

	offer, err := Collect([]string{filepath.Join(src, "nota.txt"), filepath.Join(src, "fotos")})
	if err != nil {
		t.Fatal(err)
	}
	if got, sendErr := run(t, offer, dst, Options{}); sendErr != nil || got.err != nil {
		t.Fatalf("send = %v, receive = %v", sendErr, got.err)
	}
	want := map[string]string{
		"nota.txt": "velha", "nota (1).txt": "velha", "nota (2).txt": "nova",
		"fotos/b.jpg": "velha", "fotos (1)/a.jpg": "nova",
	}
	if g := tree(t, dst); !equal(g, want) {
		t.Errorf("received %v, want %v", g, want)
	}
}

func TestCollectRefusesTwoItemsWithTheSameName(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "a", "nota.txt"), "1")
	write(t, filepath.Join(src, "b", "nota.txt"), "2")
	if _, err := Collect([]string{filepath.Join(src, "a", "nota.txt"), filepath.Join(src, "b", "nota.txt")}); err == nil {
		t.Error("Collect accepted two items named nota.txt")
	}
	if _, err := Collect(nil); err == nil {
		t.Error("Collect accepted nothing")
	}
}

func TestWrongSecretGetsNothingAndTheRightOneStillWorks(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "nota.txt"), "oi")
	offer, _ := Collect([]string{filepath.Join(src, "nota.txt")})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ln := listen(t)
	sent := make(chan error, 1)
	go func() { sent <- Serve(ctx, ln, secret, offer, Options{}) }()

	intruder, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Receive(ctx, intruder, "errado", t.TempDir(), Options{}); err == nil {
		t.Error("a wrong secret received the files")
	}
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Receive(ctx, conn, secret, dst, Options{}); err != nil {
		t.Fatalf("receive with the right secret = %v", err)
	}
	if err := <-sent; err != nil {
		t.Errorf("send = %v", err)
	}
}

// fakeSender speaks the wire protocol by hand: a big-endian uint32 length before each
// JSON message, the secret first from the receiver, then the manifest, then each file's
// bytes followed by its SHA-256.
type fakeSender struct {
	t    *testing.T
	conn net.Conn
}

func startFake(t *testing.T) (*fakeSender, net.Conn) {
	t.Helper()
	ln := listen(t)
	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			accepted <- c
		}
	}()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSender{t: t, conn: <-accepted}
	t.Cleanup(func() { f.conn.Close() })
	return f, conn
}

func (f *fakeSender) frame(v any) {
	body, _ := json.Marshal(v)
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], uint32(len(body)))
	f.write(append(n[:], body...))
}

// write ignores errors: the receiver may have hung up, which is what some tests check.
func (f *fakeSender) write(b []byte) { _, _ = f.conn.Write(b) }

func (f *fakeSender) readHello() {
	var n [4]byte
	if _, err := io.ReadFull(f.conn, n[:]); err != nil {
		f.t.Fatal(err)
	}
	if _, err := io.ReadFull(f.conn, make([]byte, binary.BigEndian.Uint32(n[:]))); err != nil {
		f.t.Error(err)
	}
}

func receiveFrom(t *testing.T, conn net.Conn, dst string, opt Options) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := Receive(ctx, conn, secret, dst, opt)
	return err
}

func TestUnsafePathsAreRefusedBeforeAnythingIsWritten(t *testing.T) {
	for _, path := range []string{
		"../fora.txt", "a/../../fora.txt", "/etc/passwd", "C:/Windows/x", `a\b.txt`, "", "a//b", "./a",
		"con.txt", "pasta/NUL", "COM1", "lpt9.log", "a<b", "a:b", "a|b", "a?b", "a*b", `a"b`, "fim.", "fim ", "a\x01b",
	} {
		t.Run(path, func(t *testing.T) {
			dst := t.TempDir()
			f, conn := startFake(t)
			go func() {
				f.readHello()
				f.frame(map[string]any{"items": []map[string]any{{"path": "ok.txt", "size": 1}, {"path": path, "size": 1}}})
			}()
			if err := receiveFrom(t, conn, dst, Options{}); err == nil {
				t.Errorf("a manifest with %q was accepted", path)
			}
			if g := tree(t, dst); len(g) != 0 {
				t.Errorf("wrote %v", g)
			}
		})
	}
}

func TestCorruptFileIsDeleted(t *testing.T) {
	dst := t.TempDir()
	f, conn := startFake(t)
	go func() {
		f.readHello()
		f.frame(map[string]any{"items": []map[string]any{{"path": "nota.txt", "size": 2}}})
		f.write([]byte("oi"))
		sum := sha256.Sum256([]byte("ok"))
		f.write(sum[:])
	}()
	if err := receiveFrom(t, conn, dst, Options{}); !errors.Is(err, ErrCorrupt) {
		t.Errorf("receive = %v, want ErrCorrupt", err)
	}
	if g := tree(t, dst); len(g) != 0 {
		t.Errorf("left %v behind", g)
	}
}

func TestStalledTransferIsCancelledAndItsPartDeleted(t *testing.T) {
	dst := t.TempDir()
	write(t, filepath.Join(dst, "antigo.txt"), "fica")
	f, conn := startFake(t)
	go func() {
		f.readHello()
		f.frame(map[string]any{"items": []map[string]any{{"path": "grande.bin", "size": 1000}}})
		f.write(bytes.Repeat([]byte{1}, 400))
	}()
	start := time.Now()
	err := receiveFrom(t, conn, dst, Options{StallTimeout: 200 * time.Millisecond})
	if !errors.Is(err, ErrStalled) {
		t.Errorf("receive = %v, want ErrStalled", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("gave up after %v", took)
	}
	if g := tree(t, dst); !equal(g, map[string]string{"antigo.txt": "fica"}) {
		t.Errorf("left %v", g)
	}
}

func TestSenderGoneMidwayDeletesThePart(t *testing.T) {
	dst := t.TempDir()
	f, conn := startFake(t)
	go func() {
		f.readHello()
		f.frame(map[string]any{"items": []map[string]any{{"path": "grande.bin", "size": 1000}}})
		f.write(bytes.Repeat([]byte{1}, 400))
		f.conn.Close()
	}()
	if err := receiveFrom(t, conn, dst, Options{}); !errors.Is(err, ErrPeerGone) {
		t.Errorf("receive = %v, want ErrPeerGone", err)
	}
	if g := tree(t, dst); len(g) != 0 {
		t.Errorf("left %v", g)
	}
}

func TestCancellingOneSideEndsTheOther(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "grande.bin"), strings.Repeat("x", 64<<20))
	offer, _ := Collect([]string{filepath.Join(src, "grande.bin")})

	ln := listen(t)
	sent := make(chan error, 1)
	go func() { sent <- Serve(context.Background(), ln, secret, offer, Options{}) }()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	_, err = Receive(ctx, conn, secret, dst, Options{Progress: func(p Progress) {
		if p.Done > 0 {
			cancel()
		}
	}})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("receive = %v, want context.Canceled", err)
	}
	select {
	case err := <-sent:
		if !errors.Is(err, ErrPeerGone) {
			t.Errorf("send = %v, want ErrPeerGone", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the sender kept going after the receiver cancelled")
	}
	if g := tree(t, dst); len(g) != 0 {
		t.Errorf("left %v", g)
	}
}

func equal(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}
