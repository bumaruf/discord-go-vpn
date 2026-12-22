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
	"sync"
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

// run sends bundle from one side and receives it into dst on the other, which alone reports progress.
func run(t *testing.T, bundle Bundle, dst string, opt Options) (got result, sendErr error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ln := listen(t)
	sent := make(chan error, 1)
	go func() { sent <- Serve(ctx, ln, secret, bundle, Options{StallTimeout: opt.StallTimeout}) }()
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

	bundle, err := Collect([]string{filepath.Join(src, "fotos"), filepath.Join(src, "nota.txt")})
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Files() != 3 || bundle.Bytes() != int64(len("areia")+len("arvore")+len("oi")) {
		t.Errorf("bundle = %d files, %d bytes", bundle.Files(), bundle.Bytes())
	}

	var last Progress
	got, sendErr := run(t, bundle, dst, Options{Progress: func(p Progress) { last = p }})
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
	if last.Done != bundle.Bytes() || last.Total != bundle.Bytes() {
		t.Errorf("last progress = %+v, want all %d bytes", last, bundle.Bytes())
	}
}

func TestEmptyFileArrives(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "vazio"), "")
	bundle, err := Collect([]string{filepath.Join(src, "vazio")})
	if err != nil {
		t.Fatal(err)
	}
	if got, sendErr := run(t, bundle, dst, Options{}); sendErr != nil || got.err != nil {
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

	bundle, err := Collect([]string{filepath.Join(src, "nota.txt"), filepath.Join(src, "fotos")})
	if err != nil {
		t.Fatal(err)
	}
	if got, sendErr := run(t, bundle, dst, Options{}); sendErr != nil || got.err != nil {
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
	bundle, _ := Collect([]string{filepath.Join(src, "nota.txt")})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ln := listen(t)
	sent := make(chan error, 1)
	go func() { sent <- Serve(ctx, ln, secret, bundle, Options{}) }()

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

// file sends content and its SHA-256.
func (f *fakeSender) file(content string) {
	sum := sha256.Sum256([]byte(content))
	f.write(append([]byte(content), sum[:]...))
}

// readAnswer reads the receiver's answer and hangs up, as a sender does.
func (f *fakeSender) readAnswer() {
	f.readHello()
	f.conn.Close()
}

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
		"con.txt", "pasta/NUL", "COM1", "lpt9.log", "com¹.txt", "CONIN$", "a<b", "a:b", "a|b", "a?b", "a*b", `a"b`, "fim.", "fim ", "a\x01b",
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
		f.readAnswer()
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
	seenPart := make(chan bool, 1)
	go func() {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			g := tree(t, dst)
			if _, ok := g["grande.bin.part"]; ok {
				_, final := g["grande.bin"]
				seenPart <- !final
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		seenPart <- false
	}()
	start := time.Now()
	err := receiveFrom(t, conn, dst, Options{StallTimeout: 500 * time.Millisecond})
	if !<-seenPart {
		t.Error("the file under way was not written as grande.bin.part alone")
	}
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
	bundle, _ := Collect([]string{filepath.Join(src, "grande.bin")})

	ln := listen(t)
	sent := make(chan error, 1)
	go func() { sent <- Serve(context.Background(), ln, secret, bundle, Options{}) }()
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

func TestTopLevelNamesNeverLandOnTheSameFile(t *testing.T) {
	dst := t.TempDir()
	write(t, filepath.Join(dst, "a.txt"), "velha")
	f, conn := startFake(t)
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		f.readHello()
		f.frame(map[string]any{"items": []map[string]any{{"path": "a.txt", "size": 1}, {"path": "a (1).txt", "size": 1}}})
		f.file("1")
		f.file("2")
		f.readAnswer()
	}()
	if err := receiveFrom(t, conn, dst, Options{}); err != nil {
		t.Fatal(err)
	}
	<-answered
	got := tree(t, dst)
	if len(got) != 3 || got["a.txt"] != "velha" {
		t.Errorf("received %v, want the old file and both new ones", got)
	}
}

func TestNumberingKeepsExtensionsOfFilesOnly(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	for _, name := range []string{".bashrc", "LEIAME", "v1.2/x"} {
		write(t, filepath.Join(src, filepath.FromSlash(name)), "nova")
		write(t, filepath.Join(dst, filepath.FromSlash(name)), "velha")
	}
	// A .part left by a crash takes the name too.
	write(t, filepath.Join(dst, "nota.txt"), "velha")
	write(t, filepath.Join(src, "nota.txt"), "nova")
	write(t, filepath.Join(dst, "nota (1).txt.part"), "lixo")
	bundle, err := Collect([]string{filepath.Join(src, ".bashrc"), filepath.Join(src, "LEIAME"), filepath.Join(src, "v1.2"), filepath.Join(src, "nota.txt")})
	if err != nil {
		t.Fatal(err)
	}
	if got, sendErr := run(t, bundle, dst, Options{}); sendErr != nil || got.err != nil {
		t.Fatalf("send = %v, receive = %v", sendErr, got.err)
	}
	got := tree(t, dst)
	for _, name := range []string{".bashrc (1)", "LEIAME (1)", "v1.2 (1)/x", "nota (2).txt"} {
		if got[name] != "nova" {
			t.Errorf("%s = %q, want the new file; got %v", name, got[name], got)
		}
	}
}

func TestNamesDifferingOnlyInCaseAreRefused(t *testing.T) {
	for _, paths := range [][]string{{"A.txt", "a.txt"}, {"F/x", "f/x"}, {"f", "F/x"}} {
		dst := t.TempDir()
		f, conn := startFake(t)
		go func() {
			f.readHello()
			f.frame(map[string]any{"items": []map[string]any{{"path": paths[0], "size": 1}, {"path": paths[1], "size": 1}}})
		}()
		if err := receiveFrom(t, conn, dst, Options{}); err == nil {
			t.Errorf("a manifest with %q and %q was accepted", paths[0], paths[1])
		}
	}
}

func TestSenderHearsTheFileArrivedCorrupt(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "a.txt"), "certo")
	write(t, filepath.Join(src, "b.txt"), strings.Repeat("y", 8<<20))
	bundle, _ := Collect([]string{filepath.Join(src, "a.txt"), filepath.Join(src, "b.txt")})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ln := listen(t)
	sent := make(chan error, 1)
	go func() { sent <- Serve(ctx, ln, secret, bundle, Options{}) }()

	// A receiver that flips a byte of the first file sees a corrupt file, as a broken disk would.
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Receive(ctx, &flipConn{Conn: conn, at: 4 + 200}, secret, t.TempDir(), Options{}); !errors.Is(err, ErrCorrupt) {
		t.Errorf("receive = %v, want ErrCorrupt", err)
	}
	if err := <-sent; !errors.Is(err, ErrCorrupt) {
		t.Errorf("send = %v, want ErrCorrupt", err)
	}
}

// flipConn flips one byte of what it reads, counted from the start.
type flipConn struct {
	net.Conn
	at, read int
}

func (c *flipConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	for i := range n {
		if c.read+i == c.at {
			p[i] ^= 0xff
		}
	}
	c.read += n
	return n, err
}

func TestWrongSecretGetsNotOneByte(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "nota.txt"), "oi")
	bundle, _ := Collect([]string{filepath.Join(src, "nota.txt")})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ln := listen(t)
	go func() { _ = Serve(ctx, ln, secret, bundle, Options{}) }()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	body, _ := json.Marshal(map[string]string{"secret": "errado"})
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], uint32(len(body)))
	if _, err := conn.Write(append(n[:], body...)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if got, err := io.ReadAll(conn); len(got) != 0 || err != nil {
		t.Errorf("an intruder read %d bytes, %v; want nothing and a closed connection", len(got), err)
	}
}

func TestProgressNamesEachFileOnBothSides(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "a.txt"), "aaa")
	write(t, filepath.Join(src, "b.txt"), "bbbbb")
	bundle, _ := Collect([]string{filepath.Join(src, "a.txt"), filepath.Join(src, "b.txt")})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ln := listen(t)
	var sentProgress []Progress
	sent := make(chan error, 1)
	go func() {
		sent <- Serve(ctx, ln, secret, bundle, Options{Progress: func(p Progress) { sentProgress = append(sentProgress, p) }})
	}()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	var got []Progress
	if _, err := Receive(ctx, conn, secret, dst, Options{Progress: func(p Progress) { got = append(got, p) }}); err != nil {
		t.Fatal(err)
	}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	want := []Progress{
		{Path: "a.txt", File: 1, Files: 2, FileDone: 3, FileSize: 3, Done: 3, Total: 8},
		{Path: "b.txt", File: 2, Files: 2, FileDone: 5, FileSize: 5, Done: 8, Total: 8},
	}
	for side, p := range map[string][]Progress{"receiver": got, "sender": sentProgress} {
		if len(p) != 2 || p[0] != want[0] || p[1] != want[1] {
			t.Errorf("%s progress = %+v, want %+v", side, p, want)
		}
	}
}

func TestSenderCancellingEndsTheReceiver(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "pasta", "grande.bin"), strings.Repeat("x", 64<<20))
	bundle, _ := Collect([]string{filepath.Join(src, "pasta")})
	ctx, cancel := context.WithCancel(context.Background())
	ln := listen(t)
	sent := make(chan error, 1)
	go func() {
		sent <- Serve(ctx, ln, secret, bundle, Options{Progress: func(p Progress) {
			if p.Done > 0 {
				cancel()
			}
		}})
	}()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer rcancel()
	if _, err := Receive(rctx, conn, secret, dst, Options{}); !errors.Is(err, ErrPeerGone) {
		t.Errorf("receive = %v, want ErrPeerGone", err)
	}
	if err := <-sent; !errors.Is(err, context.Canceled) {
		t.Errorf("send = %v, want context.Canceled", err)
	}
	if g := tree(t, dst); len(g) != 0 {
		t.Errorf("left %v", g)
	}
	if entries, _ := os.ReadDir(dst); len(entries) != 0 {
		t.Errorf("left the folder %v", entries)
	}
}

func TestSenderStallsWhenTheReceiverStopsReading(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "grande.bin"), strings.Repeat("x", 64<<20))
	bundle, _ := Collect([]string{filepath.Join(src, "grande.bin")})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ln := listen(t)
	sent := make(chan error, 1)
	go func() { sent <- Serve(ctx, ln, secret, bundle, Options{StallTimeout: 300 * time.Millisecond}) }()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	body, _ := json.Marshal(map[string]string{"secret": secret})
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], uint32(len(body)))
	if _, err := conn.Write(append(n[:], body...)); err != nil {
		t.Fatal(err)
	}
	if err := <-sent; !errors.Is(err, ErrStalled) {
		t.Errorf("send = %v, want ErrStalled", err)
	}
}

// transferflow takes the path down as soon as Receive returns.
func TestSenderHearsTheAnswerBeforeTheReceiverTakesThePathDown(t *testing.T) {
	for name, tc := range map[string]struct {
		// flipAt, when set, corrupts the received bytes there, so the answer is a problem.
		flipAt int
		want   error
	}{
		"saved":   {want: nil},
		"corrupt": {flipAt: 4 + 50, want: ErrCorrupt},
	} {
		t.Run(name, func(t *testing.T) {
			src := t.TempDir()
			write(t, filepath.Join(src, "a.txt"), "conteúdo")
			bundle, _ := Collect([]string{filepath.Join(src, "a.txt")})
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			ln := listen(t)
			sent := make(chan error, 1)
			go func() { sent <- Serve(ctx, ln, secret, bundle, Options{StallTimeout: time.Second}) }()

			conn, err := net.Dial("tcp", ln.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			path := newLaggyConn(conn, 50*time.Millisecond)
			t.Cleanup(func() { close(path.queue); conn.Close() })
			var received net.Conn = path
			if tc.flipAt > 0 {
				received = &flipConn{Conn: path, at: tc.flipAt}
			}
			if _, err := Receive(ctx, received, secret, t.TempDir(), Options{}); !errors.Is(err, tc.want) {
				t.Fatalf("receive = %v, want %v", err, tc.want)
			}
			path.takeDown()
			if err := <-sent; !errors.Is(err, tc.want) {
				t.Errorf("send = %v, want %v", err, tc.want)
			}
		})
	}
}

// laggyConn is a path that delivers what is written to it lag later, and loses what it still
// carries, a hang-up included, once taken down.
type laggyConn struct {
	net.Conn
	queue chan func()
	mu    sync.Mutex
	down  bool
}

func newLaggyConn(c net.Conn, lag time.Duration) *laggyConn {
	l := &laggyConn{Conn: c, queue: make(chan func(), 1024)}
	go func() {
		for deliver := range l.queue {
			time.Sleep(lag)
			l.mu.Lock()
			if !l.down {
				deliver()
			}
			l.mu.Unlock()
		}
	}()
	return l
}

func (l *laggyConn) Write(p []byte) (int, error) {
	b := bytes.Clone(p)
	l.queue <- func() { _, _ = l.Conn.Write(b) }
	return len(p), nil
}

func (l *laggyConn) Close() error {
	l.queue <- func() { _ = l.Conn.Close() }
	return nil
}

func (l *laggyConn) takeDown() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.down = true
}

func TestAgainNamesTheFilesThatAreGone(t *testing.T) {
	for _, tc := range []struct {
		gone []string
		want string
	}{
		{[]string{"a"}, "não encontrei a neste PC"},
		{[]string{"a", "c"}, "não encontrei a e mais 1 arquivo neste PC"},
		{[]string{"a", "b", "c"}, "não encontrei a e mais 2 arquivos neste PC"},
	} {
		dir := t.TempDir()
		var paths []string
		for _, name := range []string{"a", "b", "c"} {
			paths = append(paths, filepath.Join(dir, name))
			if err := os.WriteFile(paths[len(paths)-1], []byte("um"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		b, err := Collect(paths)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range tc.gone {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := b.Again(); err == nil || err.Error() != tc.want {
			t.Errorf("without %v: %v, want %q", tc.gone, err, tc.want)
		}
	}
}
