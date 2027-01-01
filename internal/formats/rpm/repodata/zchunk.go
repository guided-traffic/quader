package repodata

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // one of the checksums a zchunk file may name, compared, never trusted alone
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"fmt"
	"hash"
	"io"
	"math"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The zchunk files a repository offers beside its lists (Q-RPM-214): the text in chunks, each compressed on its own, so that a client
// downloads only those it lacks.
//
//	lead    "\0ZCK1", a checksum type, the header's size, the header's checksum
//	header  the data's checksum, the flags, the compression
//	        the index: its size, a checksum type, the number of chunks, and of each its checksum, its size and its content's size
//	        the number of signatures
//	data    the chunks, the first of them the dictionary of the others, empty without one
//
// The header is held whole, since its checksum vouches for the index; the chunks are streamed. What createrepo_c and zck write by
// default is read, anything else the format allows is refused: a client that reads it would read what Quader did not.
const (
	zckMagic = "\x00ZCK1"
	// zckLead is the least a file holds, and the most its lead does before the header's checksum.
	zckLead = 15
	zckZstd = 2
	// maxZckHeader bounds the header: Fedora 43's lists have one of 0.6 MB for 28,000 chunks [measured 2026-12-24].
	maxZckHeader = 8 << 20
	// maxZckDict bounds the dictionary: zstd --train writes one of at most 110 KiB unless told otherwise.
	maxZckDict = 1 << 20
)

// zckFields reads the fields of a header one after the other.
type zckFields []byte

// int reads a compressed integer of at most 32 bits: seven bits a byte, the lowest first, the last byte marked by its high bit.
func (f *zckFields) int() (int64, bool) {
	var v int64
	for i, c := range *f {
		if i == 5 {
			break
		}
		v |= int64(c&0x7f) << (7 * i)
		if c&0x80 != 0 {
			*f = (*f)[i+1:]
			return v, v <= math.MaxUint32
		}
	}
	return 0, false
}

func (f *zckFields) take(n int) ([]byte, bool) {
	if n > len(*f) {
		return nil, false
	}
	b := (*f)[:n]
	*f = (*f)[n:]
	return b, true
}

// zckSum is a checksum type: its hash, and how many of the hash's bytes are kept.
type zckSum struct {
	hash func() hash.Hash
	size int
}

func (f *zckFields) sum() (zckSum, bool) {
	types := []zckSum{{sha1.New, sha1.Size}, {sha256.New, sha256.Size}, {sha512.New, sha512.Size}, {sha512.New, 16}}
	typ, ok := f.int()
	if !ok || typ >= int64(len(types)) {
		return zckSum{}, false
	}
	return types[typ], true
}

func (s zckSum) is(h hash.Hash, want []byte) bool { return bytes.Equal(h.Sum(nil)[:s.size], want) }

// zckChunk is an entry of the index.
type zckChunk struct {
	sum             []byte
	size, plainSize int64
}

func (f *zckFields) chunk(s zckSum) (c zckChunk, ok bool) {
	if c.sum, ok = f.take(s.size); !ok {
		return c, false
	}
	if c.size, ok = f.int(); !ok {
		return c, false
	}
	c.plainSize, ok = f.int()
	return c, ok && (c.size > 0 || c.plainSize == 0)
}

// zchunk reads the content of the chunks one after the other.
type zchunk struct {
	// file is the file from its data on, body the same with every byte counted in data.
	file, body io.Reader
	data       hash.Hash
	dataSum    []byte
	fileSum    zckSum
	chunkSum   zckSum
	// index holds the entries of the chunks not begun yet.
	index  zckFields
	pieces *untrusted.ZstdPieces
	// The chunk being read: its entry, what is left of it, the hash of what was read, and its content.
	chunk   zckChunk
	in      *io.LimitedReader
	hash    hash.Hash
	content io.Reader
	err     error
}

var errZckHeader = errors.New("its header is not one of a zchunk file")

// newZchunk reads the header and the dictionary of a zchunk file and returns a reader of its content, at most max bytes.
func newZchunk(ctx context.Context, r io.Reader, max int64) (io.Reader, error) {
	z, err := openZchunk(bufio.NewReader(r), max)
	if err != nil {
		return nil, err
	}
	if z.pieces, err = untrusted.NewZstdPieces(ctx, nil, untrusted.MaxWindow); err != nil {
		return nil, err
	}
	dict, err := z.dictionary()
	if err == nil && dict == nil {
		return z, nil
	}
	z.pieces.Close() // and what it was charged, whether the dictionary read or not
	if err != nil {
		return nil, err
	}
	if z.pieces, err = untrusted.NewZstdPieces(ctx, dict, untrusted.MaxWindow); err != nil {
		return nil, err
	}
	return z, nil
}

// dictionary reads the first chunk, the dictionary of the others; nil where the file has none.
func (z *zchunk) dictionary() ([]byte, error) {
	if err := z.begin(); err != nil {
		return nil, err
	}
	switch {
	case z.chunk.size == 0:
		return nil, nil
	case z.chunk.plainSize > maxZckDict:
		return nil, untrusted.TooLarge(fmt.Sprintf("its dictionary is larger than %d bytes", maxZckDict),
			errs.WithBound(errs.BoundReadBytes, maxZckDict, z.chunk.plainSize))
	}
	dict, err := io.ReadAll(z.content)
	if err != nil {
		return nil, err
	}
	if len(dict) == 0 {
		return nil, errZckHeader
	}
	return dict, z.end()
}

// openZchunk reads the lead and the header, and leaves the data to be read.
func openZchunk(r *bufio.Reader, max int64) (*zchunk, error) {
	lead, err := r.Peek(zckLead)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	f := zckFields(lead)
	if magic, ok := f.take(len(zckMagic)); !ok || string(magic) != zckMagic {
		return nil, errors.New("it is no zchunk file")
	}
	fileSum, ok := f.sum()
	size, sized := f.int()
	if !ok || !sized {
		return nil, errZckHeader
	}
	if size > maxZckHeader {
		return nil, untrusted.TooLarge(fmt.Sprintf("its header is larger than %d bytes", maxZckHeader),
			errs.WithBound(errs.BoundReadBytes, maxZckHeader, size))
	}
	h := fileSum.hash()
	n := len(lead) - len(f)
	h.Write(lead[:n])
	_, _ = r.Discard(n) //nolint:errcheck // peeked
	head, err := io.ReadAll(io.LimitReader(r, int64(fileSum.size)+size))
	if err != nil {
		return nil, err
	}
	want, header := head[:min(fileSum.size, len(head))], head[min(fileSum.size, len(head)):]
	if h.Write(header); int64(len(header)) != size || !fileSum.is(h, want) {
		return nil, errors.New("its header is not the one its checksum names")
	}
	z := &zchunk{file: r, data: fileSum.hash(), fileSum: fileSum}
	z.body = io.TeeReader(r, z.data)
	return z, z.header(header, max)
}

// header reads the header's fields and checks every entry of the index, whose contents together may hold max bytes.
func (z *zchunk) header(f zckFields, max int64) error {
	var ok bool
	if z.dataSum, ok = f.take(z.fileSum.size); !ok {
		return errZckHeader
	}
	if flags, ok := f.int(); !ok || flags != 0 {
		return errors.New("its header has flags Quader does not read")
	}
	if compression, ok := f.int(); !ok || compression != zckZstd {
		return errors.New("its chunks are not compressed with Zstandard")
	}
	size, ok := f.int()
	index, held := f.take(int(size))
	if signatures, none := f.int(); !ok || !held || !none || signatures != 0 || len(f) > 0 {
		return errZckHeader
	}
	f = index
	if z.chunkSum, ok = f.sum(); !ok {
		return errZckHeader
	}
	count, ok := f.int()
	if !ok || count == 0 {
		return errZckHeader
	}
	z.index = f
	total := int64(0)
	for ; count > 0 && ok; count-- {
		var c zckChunk
		c, ok = f.chunk(z.chunkSum)
		total += c.plainSize
	}
	switch {
	case !ok || len(f) > 0:
		return errZckHeader
	case total > max:
		return untrusted.TooLarge(fmt.Sprintf("the content is larger than %d bytes", max), errs.WithBound(errs.BoundReadBytes, max, total))
	}
	return nil
}

func (z *zchunk) Read(p []byte) (int, error) {
	for z.err == nil {
		if z.content == nil {
			z.err = z.begin()
			continue
		}
		n, err := z.content.Read(p)
		if errors.Is(err, io.EOF) {
			err = z.end()
		}
		if z.err = err; n > 0 || len(p) == 0 {
			return n, nil
		}
	}
	z.pieces.Close()
	return 0, z.err
}

// begin opens the next chunk that holds anything; without one the file must end, and its data be what the header names.
func (z *zchunk) begin() error {
	if len(z.index) == 0 {
		if n, err := io.ReadFull(z.file, make([]byte, 1)); n > 0 || !errors.Is(err, io.EOF) {
			if n == 0 {
				return err
			}
			return errors.New("the file goes on behind its last chunk")
		}
		if !z.fileSum.is(z.data, z.dataSum) {
			return errors.New("its data are not those its checksum names")
		}
		return io.EOF
	}
	z.chunk, _ = z.index.chunk(z.chunkSum) // header read every entry
	if z.chunk.size == 0 {
		return nil
	}
	z.in, z.hash = &io.LimitedReader{R: z.body, N: z.chunk.size}, z.chunkSum.hash()
	var err error
	z.content, err = z.pieces.Piece(io.TeeReader(z.in, z.hash), z.chunk.plainSize)
	return err
}

// end closes the chunk whose content was read to its end.
func (z *zchunk) end() error {
	z.content = nil
	if z.in.N > 0 {
		return errors.New("the file ends before its last chunk does")
	}
	if !z.chunkSum.is(z.hash, z.chunk.sum) {
		return errors.New("a chunk is not the one its checksum names")
	}
	return nil
}
