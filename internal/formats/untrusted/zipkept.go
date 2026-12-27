package untrusted

import (
	"archive/zip"
	"compress/flate"
	"context"
	"errors"
	"hash"
	"hash/crc32"
	"io"
)

// ZipDirectory is what [NewZip] read and checked of an archive, without the archive: where each member lies and how it is stored. A caller
// keeps it for an archive that never changes, such as a stored blob, and reads a member of it later without reading the directory and the
// local headers again. It is read only, so any number of readers may share one.
type ZipDirectory struct {
	l       Limits
	size    int64
	entries []ZipEntry
	stored  []storedAs
	bytes   int64
}

// storedAs is how a member is stored: its checksum and its compression method.
type storedAs struct {
	crc    uint32
	method uint16
}

// entryBytes is what a directory holds of an entry beside its names: a ZipEntry and a storedAs.
const entryBytes = 72 + 8

// Directory is the archive's directory, to be kept beside an archive that never changes. It holds nothing of the reader's source.
func (z *ZipReader) Directory() *ZipDirectory {
	if z.kept != nil {
		return z.kept
	}
	d := &ZipDirectory{l: z.l, size: z.src.size, entries: z.entries, stored: make([]storedAs, len(z.zr.File))}
	d.bytes = int64(cap(d.entries)) * entryBytes
	for i, f := range z.zr.File {
		d.stored[i] = storedAs{crc: f.CRC32, method: f.Method}
		d.bytes += int64(len(z.entries[i].Name) + len(z.entries[i].unicode))
	}
	return d
}

// Bytes is about the memory the directory holds.
func (d *ZipDirectory) Bytes() int64 { return d.bytes }

// Open reads members of the archive in ra, which must be the one the directory was read from, within the limits it was opened with. It
// reads nothing itself; a member costs its local header and its data. A member whose bytes are not those of the directory's checksum is
// Refused, as [NewZip]'s reader refuses it.
func (d *ZipDirectory) Open(ctx context.Context, ra io.ReaderAt) *ZipReader {
	return &ZipReader{ctx: ctx, l: d.l, src: &sourceAt{ra: ra, size: d.size}, entries: d.entries, kept: d}
}

// open opens the content of an entry of the directory in src.
func (d *ZipDirectory) open(src *sourceAt, e ZipEntry) (io.ReadCloser, error) {
	var h [localLen]byte
	if _, err := src.ReadAt(h[:], e.local); err != nil {
		return nil, err
	}
	if le.Uint32(h[:]) != sigLocal {
		return nil, zip.ErrFormat
	}
	data := e.local + localLen + int64(le.Uint16(h[26:])) + int64(le.Uint16(h[28:]))
	if e.CompressedSize > d.size-data {
		return nil, zip.ErrFormat
	}
	st := d.stored[e.index]
	content := io.NopCloser(io.NewSectionReader(src, data, e.CompressedSize))
	if st.method == methodFlate {
		content = flate.NewReader(content)
	}
	return &summed{ReadCloser: content, sum: crc32.NewIEEE(), want: st.crc}, nil
}

// summed fails at the end of a content whose checksum is not the one its archive states.
type summed struct {
	io.ReadCloser
	sum  hash.Hash32
	want uint32
}

func (s *summed) Read(p []byte) (int, error) {
	n, err := s.ReadCloser.Read(p)
	_, _ = s.sum.Write(p[:n])
	if errors.Is(err, io.EOF) && s.sum.Sum32() != s.want {
		return n, zip.ErrChecksum
	}
	return n, err
}
