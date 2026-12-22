package sharelink

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// tree writes files (name → text) under root.
func tree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func collect(t *testing.T, paths ...string) Content {
	t.Helper()
	c, err := Collect(paths)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// unzip reads the content as a receiver would, checking that it has the size promised.
func unzip(t *testing.T, c Content) map[string]string {
	t.Helper()
	data, err := c.open()
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	all, err := io.ReadAll(data)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(all)) != c.Size {
		t.Errorf("the .zip has %d bytes, not the %d promised", len(all), c.Size)
	}
	z, err := zip.NewReader(bytes.NewReader(all), int64(len(all)))
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) != c.Files {
		t.Errorf("the .zip has %d files, not the %d promised", len(z.File), c.Files)
	}
	out := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(r)
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		out[f.Name] = string(text)
	}
	return out
}

func TestOneFileGoesAsItIs(t *testing.T) {
	dir := t.TempDir()
	tree(t, dir, map[string]string{"notas.txt": "oi"})
	c := collect(t, filepath.Join(dir, "notas.txt"))
	if c.Name != "notas.txt" || c.Size != 2 || c.Files != 0 {
		t.Errorf("content = %+v", c)
	}
}

func TestAFolderGoesAsOneZip(t *testing.T) {
	root := filepath.Join(t.TempDir(), "férias")
	tree(t, root, map[string]string{"a.txt": "a", "praia/b.txt": strings.Repeat("b", 100_000), "praia/vazio": ""})
	if err := os.Mkdir(filepath.Join(root, "nada"), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink("/etc/hostname", filepath.Join(root, "atalho")); err != nil {
			t.Fatal(err)
		}
	}
	c := collect(t, root)
	if c.Name != "férias.zip" {
		t.Errorf("name = %q", c.Name)
	}
	want := map[string]string{"férias/a.txt": "a", "férias/praia/b.txt": strings.Repeat("b", 100_000), "férias/praia/vazio": ""}
	if got := unzip(t, c); !maps.Equal(got, want) {
		t.Errorf("the .zip has %v", slices.Sorted(maps.Keys(got)))
	}
}

func TestSeveralPicksGoTogetherWithoutMeeting(t *testing.T) {
	dir := t.TempDir()
	tree(t, dir, map[string]string{"x/foto.jpg": "1", "y/Foto.jpg": "2", "z/foto.jpg/dentro": "3"})
	c := collect(t, filepath.Join(dir, "x", "foto.jpg"), filepath.Join(dir, "y", "Foto.jpg"), filepath.Join(dir, "z", "foto.jpg"))
	if c.Name != "arquivos.zip" {
		t.Errorf("name = %q", c.Name)
	}
	want := map[string]string{"foto.jpg": "1", "Foto (2).jpg": "2", "foto (3).jpg/dentro": "3"}
	if got := unzip(t, c); !maps.Equal(got, want) {
		t.Errorf("the .zip has %v", got)
	}
}

func TestNamesEverySystemAccepts(t *testing.T) {
	for name, want := range map[string]string{
		"normal.txt": "normal.txt", ".gitignore": ".gitignore", "maçã 🍎.png": "maçã 🍎.png",
		"..\\..\\fora.exe": ".._.._fora.exe", "a:b?.txt": "a_b_.txt", "fim. ": "fim__", "..": "__",
		"con": "_con", "Lpt1.txt": "_Lpt1.txt", "com10": "com10", "console.log": "console.log",
		"linha\nnova": "linha_nova", "\xff.txt": "_.txt",
	} {
		if got := safeName(name); got != want {
			t.Errorf("safeName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestWhatCantBeReadIsSaidBeforeTheLink(t *testing.T) {
	empty := t.TempDir()
	if _, err := Collect([]string{empty}); !errors.Is(err, errNothing) {
		t.Errorf("an empty folder = %v", err)
	}
	if _, err := Collect([]string{filepath.Join(empty, "missing.txt")}); err == nil || !strings.Contains(err.Error(), "missing.txt") {
		t.Errorf("a missing file = %v", err)
	}
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	tree(t, empty, map[string]string{"secreto.txt": "x"})
	if err := os.Chmod(filepath.Join(empty, "secreto.txt"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := Collect([]string{empty}); err == nil || !strings.Contains(err.Error(), "secreto.txt") {
		t.Errorf("a file that can't be read = %v", err)
	}
}

var zeros = make([]byte, 1<<20)

// sparse is a .zip in memory without the blocks of zeros in it.
type sparse struct {
	size  int64
	parts []part
}

type part struct {
	at   int64
	data []byte
}

func (s *sparse) Write(p []byte) (int, error) {
	if len(p) < len(zeros) || !bytes.Equal(p, zeros) {
		s.parts = append(s.parts, part{s.size, bytes.Clone(p)})
	}
	s.size += int64(len(p))
	return len(p), nil
}

func (s *sparse) ReadAt(p []byte, off int64) (int, error) {
	clear(p)
	for _, part := range s.parts {
		if from := part.at - off; from < int64(len(p)) && from+int64(len(part.data)) > 0 {
			copy(p[max(from, 0):], part.data[max(-from, 0):])
		}
	}
	if left := s.size - off; left < int64(len(p)) {
		return int(max(left, 0)), io.EOF
	}
	return len(p), nil
}

// The limits of the original format are 4 GB in a file and before it, and 65535 files.
func TestZip64(t *testing.T) {
	const gb = 1 << 30
	many := make([]source, 70_000)
	for i := range many {
		many[i] = source{name: "f" + strings.Repeat("x", i%7), size: int64(i % 3)}
	}
	for name, sources := range map[string][]source{
		"a file over 4 GB":           {{name: "filme.mkv", size: 5 * gb}, {name: "depois.txt", size: 3}},
		"exactly the limit":          {{name: "a", size: 1<<32 - 1}, {name: "b", size: 1<<32 - 2}},
		"small files past the limit": {{name: "a", size: 3 * gb}, {name: "b", size: 3 * gb}, {name: "c", size: 3}},
		"more than 65535 files":      many,
	} {
		t.Run(name, func(t *testing.T) {
			var out sparse
			_, err := writeZip(&out, sources, func(w io.Writer, s source) (uint32, error) {
				for left := s.size; left > 0; left -= int64(len(zeros)) {
					if _, err := w.Write(zeros[:min(left, int64(len(zeros)))]); err != nil {
						return 0, err
					}
				}
				return 0, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if size, err := zipSize(sources); err != nil || size != out.size {
				t.Errorf("zipSize = %d, %v; the .zip has %d bytes", size, err, out.size)
			}
			z, err := zip.NewReader(&out, out.size)
			if err != nil {
				t.Fatal(err)
			}
			if len(z.File) != len(sources) {
				t.Fatalf("%d files, want %d", len(z.File), len(sources))
			}
			for i, f := range z.File {
				if f.Name != sources[i].name || f.UncompressedSize64 != uint64(sources[i].size) {
					t.Fatalf("file %d = %s with %d bytes, want %+v", i, f.Name, f.UncompressedSize64, sources[i])
				}
			}
			// A reader that takes the bytes in order finds each record as long as the directory says:
			// past 4 GB, 20 bytes more before a file and 8 more after it.
			var at int64
			for i, f := range z.File {
				local, descriptor := int64(30+len(f.Name)), int64(16)
				if at >= 1<<32-1 || sources[i].size >= 1<<32-1 {
					local, descriptor = local+20, descriptor+8
				}
				if data, err := f.DataOffset(); err != nil || data != at+local {
					t.Fatalf("file %d is at %d, %v, want %d", i, data, err, at+local)
				}
				at += local + sources[i].size + descriptor
			}
		})
	}
}

func TestAZipStopsAtTheFileThatChanged(t *testing.T) {
	for name, change := range map[string]func(path string) error{
		"gone":      os.Remove,
		"rewritten": func(path string) error { return os.WriteFile(path, []byte("other"), 0o600) },
		"touched":   func(path string) error { return os.Chtimes(path, time.Now(), time.Now().Add(time.Hour)) },
	} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "fotos")
			tree(t, root, map[string]string{"a.bin": strings.Repeat("a", 1<<20), "b.bin": "b"})
			c := collect(t, root)
			data, err := c.open()
			if err != nil {
				t.Fatal(err)
			}
			defer data.Close()
			if _, err := io.ReadFull(data, make([]byte, 1000)); err != nil {
				t.Fatal(err)
			}
			if err := change(filepath.Join(root, "b.bin")); err != nil {
				t.Fatal(err)
			}
			var changed changedError
			if _, err := io.Copy(io.Discard, data); !errors.As(err, &changed) || changed.name != "fotos/b.bin" {
				t.Errorf("reading on = %v", err)
			}
			if _, err := c.open(); !errors.As(err, &changed) {
				t.Errorf("opening it again = %v", err)
			}
		})
	}
}

func TestAZipKeepsTheHourAndTheMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "roda.sh")
	tree(t, dir, map[string]string{"roda.sh": "x", "velho.txt": "x"})
	saved := time.Date(2026, 12, 22, 18, 4, 10, 0, time.Local)
	if err := errors.Join(os.Chmod(path, 0o755), os.Chtimes(path, saved, saved), os.Chtimes(filepath.Join(dir, "velho.txt"), time.Unix(0, 0), time.Unix(0, 0))); err != nil {
		t.Fatal(err)
	}
	c := collect(t, path, filepath.Join(dir, "velho.txt"))
	data, err := c.open()
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	all, _ := io.ReadAll(data)
	z, err := zip.NewReader(bytes.NewReader(all), int64(len(all)))
	if err != nil {
		t.Fatal(err)
	}
	if got := z.File[0].Modified.Format(time.DateTime); got != "2026-12-22 18:04:10" {
		t.Errorf("saved at %s", got)
	}
	if runtime.GOOS != "windows" && z.File[0].Mode().Perm() != 0o755 {
		t.Errorf("mode = %v", z.File[0].Mode())
	}
	if got := z.File[1].Modified.Year(); got != 1980 {
		t.Errorf("a file from before 1980 is from %d", got)
	}
}

func TestAFolderArrivesInABrowser(t *testing.T) {
	app, browser, _ := lan(t)
	root := filepath.Join(t.TempDir(), "fotos")
	tree(t, root, map[string]string{"a.bin": strings.Repeat("a", 3<<20), "b/c.txt": "c"})
	s := startShare(t, app, root)
	p := s.visit(t, browser)
	file := p.hear(t, msgFile)
	if file.Name != "fotos.zip" || file.Files != 2 || *file.Size != s.link.Content.Size {
		t.Errorf("the page was told %+v", file)
	}
	p.say(t, message{Type: msgStart})
	p.download(t, *file.Size)
	if r := s.result(t); r.Outcome != OutcomeDone || r.Bytes != *file.Size {
		t.Errorf("result = %+v", r)
	}

	if err := os.Remove(filepath.Join(root, "b", "c.txt")); err != nil {
		t.Fatal(err)
	}
	p = s.visit(t, browser)
	p.hear(t, msgFile)
	p.say(t, message{Type: msgStart})
	if stop := p.hear(t, msgStop); stop.Reason != stopFileChanged {
		t.Errorf("the page was told %+v", stop)
	}
	if r := s.result(t); r.Outcome != OutcomeFileChanged || r.Changed != "fotos/b/c.txt" {
		t.Errorf("result = %+v", r)
	}
}
