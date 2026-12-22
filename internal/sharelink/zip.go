package sharelink

import (
	"archive/zip"
	"hash/crc32"
	"io"
	"math"
	"time"
)

const (
	// zipDescriptor: a file's CRC comes after its bytes, being unknown until they were read.
	zipDescriptor = 0x8
	zipUTF8       = 0x800

	zipVersion   = 20
	zip64Version = 45
)

// writeZip writes a .zip of the sources, stored without compression, so that its size depends only
// on their names and sizes. body writes a source's bytes and returns their CRC-32.
func writeZip(w io.Writer, sources []source, body func(io.Writer, source) (uint32, error)) error {
	z := zip.NewWriter(w)
	for _, s := range sources {
		h := s.header()
		// CreateHeader would hash the zeros of zipSize too.
		out, err := z.CreateRaw(h)
		if err != nil {
			return err
		}
		// z reads it from h when it closes this file, for the descriptor, and for the directory.
		if h.CRC32, err = body(out, s); err != nil {
			return err
		}
	}
	return z.Close()
}

func (s source) header() *zip.FileHeader {
	h := &zip.FileHeader{
		Name: s.name, Method: zip.Store, Flags: zipDescriptor | zipUTF8, ReaderVersion: zipVersion,
		CompressedSize64: uint64(s.size), UncompressedSize64: uint64(s.size),
	}
	if h.UncompressedSize64 >= math.MaxUint32 {
		h.ReaderVersion = zip64Version
	}
	h.SetMode(s.mode.Perm())
	h.CreatorVersion |= h.ReaderVersion
	h.SetModTime(zipTime(s.modTime)) //nolint:staticcheck // CreateRaw ignores Modified.
	return h
}

// zipTime is t as a .zip keeps it: the hour on the clock, with no time zone, since 1980.
func zipTime(t time.Time) time.Time {
	t = t.Local()
	t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
	if first := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC); t.Before(first) {
		return first
	}
	return t
}

func zipFile(w io.Writer, s source) (uint32, error) {
	crc := crc32.NewIEEE()
	err := s.copyTo(io.MultiWriter(w, crc))
	return crc.Sum32(), err
}

// zipSize is how many bytes writeZip writes, found by writing as many zeros to nowhere.
func zipSize(sources []source) (int64, error) {
	var size counter
	zeros := make([]byte, 1<<20)
	err := writeZip(&size, sources, func(w io.Writer, s source) (uint32, error) {
		for left := s.size; left > 0; {
			n, err := w.Write(zeros[:min(left, int64(len(zeros)))])
			if err != nil {
				return 0, err
			}
			left -= int64(n)
		}
		return 0, nil
	})
	return int64(size), err
}

type counter int64

func (c *counter) Write(p []byte) (int, error) {
	*c += counter(len(p))
	return len(p), nil
}
