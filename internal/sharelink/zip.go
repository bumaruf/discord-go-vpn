package sharelink

import (
	"bufio"
	"encoding/binary"
	"hash/crc32"
	"io"
	"math"
	"time"
)

const (
	zipLocal       = 0x04034b50
	zipDescriptor  = 0x08074b50
	zipDirectory   = 0x02014b50
	zipEnd         = 0x06054b50
	zip64End       = 0x06064b50
	zip64Locator   = 0x07064b50
	zip64Field     = 1
	zipVersion     = 20
	zip64Version   = 45
	zipMadeByUnix  = 3 << 8
	zipRegularFile = 0o100000
	// zipFlags: the CRC comes after the bytes, being unknown until they were read; names are UTF-8.
	zipFlags = 0x8 | 0x800
)

// writeZip writes a .zip of the sources, stored without compression, so that its size, which it
// returns, depends only on their names and sizes. body writes a source's bytes and returns their
// CRC-32.
//
// archive/zip won't do: past 4 GB it marks small files as zip64 in the directory but not beside
// their bytes, which unzip refuses as a bomb.
func writeZip(w io.Writer, sources []source, body func(io.Writer, source) (uint32, error)) (int64, error) {
	z := zipWriter{out: bufio.NewWriterSize(w, 64<<10)}
	var directory []byte
	for _, s := range sources {
		e := zipEntry{source: s, offset: z.size}
		z.write(e.local())
		if z.err != nil {
			return 0, z.err
		}
		var err error
		if e.crc, err = body(z.out, s); err != nil {
			return 0, err
		}
		z.size += uint64(s.size)
		z.write(e.descriptor())
		directory = append(directory, e.directory()...)
	}
	start := z.size
	z.write(directory)
	z.write(zipEnding(uint64(len(sources)), start, uint64(len(directory))))
	if z.err != nil {
		return 0, z.err
	}
	return int64(z.size), z.out.Flush()
}

type zipWriter struct {
	out  *bufio.Writer
	size uint64
	err  error
}

func (z *zipWriter) write(p []byte) {
	if z.err == nil {
		_, z.err = z.out.Write(p)
		z.size += uint64(len(p))
	}
}

type zipEntry struct {
	source
	offset uint64
	crc    uint32
}

var le = binary.LittleEndian

// zip64 says the entry needs 8-byte numbers, which every record of it then has.
func (e zipEntry) zip64() bool { return e.size >= math.MaxUint32 || e.offset >= math.MaxUint32 }

func (e zipEntry) version() uint16 {
	if e.zip64() {
		return zip64Version
	}
	return zipVersion
}

// local comes before the bytes.
func (e zipEntry) local() []byte {
	var sizes uint32 // zero: they are in the descriptor
	var extra []byte
	if e.zip64() {
		sizes = math.MaxUint32
		extra = e.sizes64(le.AppendUint16(le.AppendUint16(nil, zip64Field), 16))
	}
	b := le.AppendUint32(nil, zipLocal)
	b = e.common(b)
	b = le.AppendUint32(b, 0) // CRC
	b = le.AppendUint32(b, sizes)
	b = le.AppendUint32(b, sizes)
	b = le.AppendUint16(b, uint16(len(e.name)))
	b = le.AppendUint16(b, uint16(len(extra)))
	return append(append(b, e.name...), extra...)
}

// common is what the local header and the directory start with.
func (e zipEntry) common(b []byte) []byte {
	day, hour := dosTime(e.modTime)
	b = le.AppendUint16(b, e.version())
	b = le.AppendUint16(b, zipFlags)
	b = le.AppendUint16(b, 0) // stored
	b = le.AppendUint16(b, hour)
	return le.AppendUint16(b, day)
}

func (e zipEntry) sizes64(b []byte) []byte {
	return le.AppendUint64(le.AppendUint64(b, uint64(e.size)), uint64(e.size))
}

// descriptor comes after the bytes.
func (e zipEntry) descriptor() []byte {
	b := le.AppendUint32(le.AppendUint32(nil, zipDescriptor), e.crc)
	if e.zip64() {
		return e.sizes64(b)
	}
	return le.AppendUint32(le.AppendUint32(b, uint32(e.size)), uint32(e.size))
}

func (e zipEntry) directory() []byte {
	size, offset := uint32(e.size), uint32(e.offset)
	var extra []byte
	if e.zip64() {
		size, offset = math.MaxUint32, math.MaxUint32
		extra = e.sizes64(le.AppendUint16(le.AppendUint16(nil, zip64Field), 24))
		extra = le.AppendUint64(extra, e.offset)
	}
	b := le.AppendUint32(nil, zipDirectory)
	b = le.AppendUint16(b, zipMadeByUnix|e.version())
	b = e.common(b)
	b = le.AppendUint32(b, e.crc)
	b = le.AppendUint32(b, size)
	b = le.AppendUint32(b, size)
	b = le.AppendUint16(b, uint16(len(e.name)))
	b = le.AppendUint16(b, uint16(len(extra)))
	b = append(b, 0, 0, 0, 0, 0, 0) // comment length, disk and internal attributes
	b = le.AppendUint32(b, (zipRegularFile|uint32(e.mode.Perm()))<<16)
	b = le.AppendUint32(b, offset)
	return append(append(b, e.name...), extra...)
}

func zipEnding(files, start, size uint64) []byte {
	var b []byte
	if files >= math.MaxUint16 || start >= math.MaxUint32 || size >= math.MaxUint32 {
		b = le.AppendUint32(b, zip64End)
		b = le.AppendUint64(b, 44) // the rest of this record
		b = le.AppendUint16(b, zipMadeByUnix|zip64Version)
		b = le.AppendUint16(b, zip64Version)
		b = le.AppendUint64(b, 0) // disks
		b = le.AppendUint64(b, files)
		b = le.AppendUint64(b, files)
		b = le.AppendUint64(b, size)
		b = le.AppendUint64(b, start)
		b = le.AppendUint32(b, zip64Locator)
		b = le.AppendUint32(b, 0) // disk
		b = le.AppendUint64(b, start+size)
		b = le.AppendUint32(b, 1) // disks
		files, start, size = math.MaxUint16, math.MaxUint32, math.MaxUint32
	}
	b = le.AppendUint32(b, zipEnd)
	b = le.AppendUint32(b, 0) // disks
	b = le.AppendUint16(b, uint16(files))
	b = le.AppendUint16(b, uint16(files))
	b = le.AppendUint32(b, uint32(size))
	b = le.AppendUint32(b, uint32(start))
	return le.AppendUint16(b, 0) // comment length
}

// dosTime is t as a .zip keeps it: the clock's hour, with no time zone, from 1980 to 2107.
func dosTime(t time.Time) (day, hour uint16) {
	t = t.Local()
	switch {
	case t.Year() < 1980:
		return 1<<5 | 1, 0
	case t.Year() > 2107:
		return 127<<9 | 12<<5 | 31, 0
	}
	return uint16((t.Year()-1980)<<9 | int(t.Month())<<5 | t.Day()), uint16(t.Hour()<<11 | t.Minute()<<5 | t.Second()/2)
}

func zipFile(w io.Writer, s source) (uint32, error) {
	crc := crc32.NewIEEE()
	err := s.copyTo(io.MultiWriter(w, crc))
	return crc.Sum32(), err
}

// zipSize is how many bytes writeZip writes.
func zipSize(sources []source) (int64, error) {
	return writeZip(io.Discard, sources, func(io.Writer, source) (uint32, error) { return 0, nil })
}
