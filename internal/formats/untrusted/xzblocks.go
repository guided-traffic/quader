package untrusted

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"hash/crc64"
	"io"

	"github.com/ulikunitz/xz/lzma"

	"github.com/guided-traffic/quader/internal/errs"
)

// NewXZBlocksReader reads the first stream of the xz container r block by block, with a dictionary of at most maxDict bytes per block and
// at most max decompressed bytes in all (R-DEB-039). The xz module allocates the dictionary a block header declares, up to 4 GiB, before
// it decodes a byte; this reader parses the container itself, refuses a block whose LZMA2 dictionary is larger than maxDict, and hands
// only the chunks of the block to the module's LZMA2 decoder with that dictionary. It accepts the one filter chain the module decodes, a
// lone LZMA2 filter (what dpkg-deb and xz write by default), and ends at the stream's index: the index, the footer and a second stream
// are not read, and the checks are not verified (the stored file's digest was, when it was stored). A malformed container is refused,
// a dictionary or a size over the bounds is TooLarge.
//
// Every block gets a dictionary of its own, so a stream of many small blocks would allocate one after another. A block that states its
// uncompressed size gets a dictionary of at most that size, and the dictionaries of all blocks together stay within the larger of
// maxDict and [MaxWindow] plus dictPerByte times the bytes decoded so far; past it the stream is TooLarge under [ErrWindow]
// (Q-ARCH-1561).
func NewXZBlocksReader(ctx context.Context, r io.Reader, max, maxDict int64) (io.Reader, error) {
	return openXZ(r, max, &xzBlocks{maxDict: maxDict, work: newDecoderWork(ctx)})
}

// NewXZStreamsReader is [NewXZBlocksReader] over every stream of r, as `xz -d` reads concatenated streams (malware-scanning.md R-MAL-007):
// after a stream's index and footer, stream padding is passed over and a stream that follows is read the same way. Anything else after a
// stream, which `xz -d` refuses too, is refused. The index and the footer are parsed for their length only.
func NewXZStreamsReader(ctx context.Context, r io.Reader, max, maxDict int64) (io.Reader, error) {
	return openXZ(r, max, &xzBlocks{maxDict: maxDict, streams: true, work: newDecoderWork(ctx)})
}

// xzHeadBytes is what [NewXZHeadReader] reads of a stream.
const xzHeadBytes = 512

// NewXZHeadReader is [NewXZStreamsReader] of the first 512 decompressed bytes, for a caller that tells content by them: it decodes them in
// a dictionary of 4 KiB, whatever a block declares, and refuses what that reader refuses, a dictionary past maxDict among it. No match is
// lost: until the caller has those bytes, the decoder reads ahead no further than the 4 KiB.
func NewXZHeadReader(ctx context.Context, r io.Reader, max, maxDict int64) (io.Reader, error) {
	work := newDecoderWork(ctx)
	x, err := openXZ(r, max, &xzBlocks{maxDict: maxDict, streams: true, head: true, work: work})
	if err != nil {
		return nil, err
	}
	return &decoderStream{r: io.LimitReader(x, xzHeadBytes), work: work}, nil
}

// newXZVerified is [NewXZStreamsReader] that also verifies what `xz -d` and Python's lzma verify (the xz file format, 2 and 3): the CRC32
// of the stream header, of every block header and of the index, the check of every block (CRC32, CRC64 or SHA-256; a check type the
// format reserves is passed over, as liblzma does), the sizes a block header states, the zero padding, every record of the index against
// the block it describes, and the stream footer against the header and the index. The tar reader reads a Conan archive with it
// ([XzCompressed]): an archive whose check fails is refused at the upload, not at the client's extraction (architecture.md Q-ARCH-1386).
// [NewXZReader] and [NewXZReaderMax] read with it too.
func newXZVerified(r io.Reader, max, maxDict int64, work *decoderWork) (io.Reader, error) {
	return openXZ(r, max, &xzBlocks{maxDict: maxDict, streams: true, verify: &xzVerify{}, work: work})
}

// openXZ reads the header of r's first stream into x.
func openXZ(r io.Reader, max int64, x *xzBlocks) (io.Reader, error) {
	x.src = &sourceReader{r: r}
	x.br = bufio.NewReaderSize(x.src, 64<<10)
	head := make([]byte, 12)
	if _, err := io.ReadFull(x.br, head); err != nil || !xzStreamHeader(head) || x.verify != nil && !xzHeaderCRC(head) {
		return nil, x.failure(Refused("The content is not a valid xz stream."))
	}
	x.check = xzCheckSize(head[7])
	if x.verify != nil {
		x.verify.flags = head[7]
	}
	return &decoderStream{r: Limit(x, max), work: x.work}, nil
}

// dictPerByte is what the dictionaries of a stream's blocks may add up to for each byte decoded (Q-ARCH-1561): blocks of 1 MiB with the
// 64 MiB dictionary of xz -9 pass.
const dictPerByte = 64

// sourceReader keeps the first error of its source other than its end, so that a source that fails is told from content that is refused.
type sourceReader struct {
	r   io.Reader
	err error
}

func (s *sourceReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) && s.err == nil {
		s.err = err
	}
	return n, err
}

// xzHeaderCRC verifies the CRC32 of a stream header's flags.
func xzHeaderCRC(h []byte) bool {
	return crc32.ChecksumIEEE(h[6:8]) == binary.LittleEndian.Uint32(h[8:12])
}

func xzStreamHeader(h []byte) bool {
	return bytes.Equal(h[:6], []byte{0xFD, '7', 'z', 'X', 'Z', 0}) && h[6] == 0 && h[7] <= 0x0F
}

type xzBlocks struct {
	src     *sourceReader
	br      *bufio.Reader
	check   int
	maxDict int64
	streams bool
	head    bool      // the first bytes alone are read, in the smallest dictionary
	block   io.Reader // the LZMA2 decoder of the current block, nil between blocks
	counted *countingReader
	decoded int64 // the bytes all blocks decoded to so far
	dicts   int64 // the sum of the dictionaries allocated so far
	done    bool
	err     error
	verify  *xzVerify    // nil where nothing is verified
	work    *decoderWork // charged the dictionary of a block before it is allocated
}

// failure is the error a read ends with: the source's where a read of it failed, else err.
func (x *xzBlocks) failure(err error) error {
	if x.src.err != nil {
		return x.src.err
	}
	return err
}

// xzVerify is what a verifying reader keeps of the current stream and block.
type xzVerify struct {
	flags   byte        // the check type of the stream header
	sum     hash.Hash   // the check of the current block, nil for none or a reserved type
	out     int64       // the bytes the current block decoded to
	header  int64       // the length of the current block header
	sizes   [2]int64    // the compressed and uncompressed sizes the block header states, -1 where it states none
	records [][2]uint64 // the unpadded and uncompressed size of every block of the stream so far
}

// newCheck is the hash of a block's check for the stream's check type, nil for none and for a type the format reserves.
func newCheck(flags byte) hash.Hash {
	switch flags {
	case 0x01:
		return crc32.NewIEEE()
	case 0x04:
		return crc64.New(crc64.MakeTable(crc64.ECMA)) // the table of ECMA is built once by the package
	case 0x0A:
		return sha256.New()
	}
	return nil
}

// xzCheckSize is the length of a block's check field for the stream's check type.
func xzCheckSize(t byte) int {
	if t == 0 {
		return 0
	}
	return 4 << ((t - 1) / 3)
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func (c *countingReader) ReadByte() (byte, error) {
	var b [1]byte
	_, err := io.ReadFull(c, b[:])
	return b[0], err
}

func (x *xzBlocks) Read(p []byte) (int, error) {
	for x.err == nil {
		if x.block == nil {
			switch {
			case !x.done:
				x.end(x.nextBlock())
			case x.streams:
				x.end(x.nextStream())
			default:
				return 0, io.EOF
			}
			continue
		}
		n, err := x.block.Read(p)
		x.decoded += int64(n)
		if v := x.verify; v != nil && n > 0 {
			v.out += int64(n)
			if v.sum != nil {
				v.sum.Write(p[:n])
			}
		}
		if errors.Is(err, io.EOF) {
			x.end(x.endBlock())
			if n > 0 {
				return n, nil
			}
			continue
		}
		if err != nil {
			x.end(Refused("The content is not a valid xz stream."))
			return n, x.err
		}
		return n, nil
	}
	return 0, x.err
}

// end keeps the error a step of the read ended with, if any.
func (x *xzBlocks) end(err error) {
	if err != nil {
		x.err = x.failure(err)
	}
}

// nextBlock reads a block header, or the index indicator that ends the stream's blocks.
func (x *xzBlocks) nextBlock() error {
	b, err := x.br.ReadByte()
	if err != nil {
		return Refused("The xz stream ends before its index.")
	}
	if b == 0 {
		x.done = true
		return nil
	}
	hdr := make([]byte, (int(b)+1)*4)
	hdr[0] = b
	if _, err := io.ReadFull(x.br, hdr[1:]); err != nil {
		return Refused("An xz block header is cut off.")
	}
	if x.verify != nil {
		if err := x.verify.blockHeader(hdr); err != nil {
			return err
		}
	}
	dict, err := x.dictionary(hdr)
	if err != nil {
		return err
	}
	if err := x.work.hold(int64(dict)); err != nil {
		return err
	}
	x.counted = &countingReader{r: x.br}
	dec, err := lzma.Reader2Config{DictCap: dict}.NewReader2(x.counted)
	if err != nil {
		return Refused("An xz block cannot be decoded.")
	}
	x.block = struct{ io.Reader }{dec}
	x.counted.n += int64(len(hdr))
	return nil
}

// dictionary is the dictionary the decoder of the block with the header hdr gets: what the header declares, cut to the uncompressed size
// it states, and TooLarge where the declared one is past maxDict or the stream's dictionaries together are past their budget; of a reader
// of the first bytes the smallest one, once the declared one has passed.
func (x *xzBlocks) dictionary(hdr []byte) (int, error) {
	dict, size, err := blockDict(hdr)
	if err != nil {
		return 0, err
	}
	if dict > x.maxDict {
		return 0, windowTooLarge(fmt.Sprintf("an xz block declares a dictionary of %d bytes, more than %d", dict, x.maxDict), x.maxDict, dict)
	}
	if size >= 0 {
		dict = min(dict, size)
	}
	dict = max(dict, lzma.MinDictCap)
	x.dicts += dict
	if budget := max(x.maxDict, MaxWindow) + dictPerByte*x.decoded; x.dicts > budget {
		return 0, windowTooLarge(fmt.Sprintf("the blocks of an xz stream declare dictionaries of %d bytes together for %d bytes of content", x.dicts, x.decoded),
			budget, x.dicts)
	}
	if x.head {
		return lzma.MinDictCap, nil
	}
	return int(dict), nil
}

// nextStream reads past a stream's index (its indicator was read) and footer, passes over stream padding, and starts the stream that
// follows; io.EOF when none does (the xz file format, 4 and 5).
func (x *xzBlocks) nextStream() error {
	index := crc32.NewIEEE()
	index.Write([]byte{0}) // the index indicator, read by nextBlock
	c := &countingReader{r: io.TeeReader(x.br, index), n: 1}
	records, err := readVLI(c)
	var got [][2]uint64
	for i := uint64(0); err == nil && i < records; i++ {
		// A record's unpadded and uncompressed size; each takes a byte of the input at least, so the input bounds the loop.
		var rec [2]uint64
		if rec[0], err = readVLI(c); err == nil {
			rec[1], err = readVLI(c)
		}
		if x.verify != nil && err == nil {
			if len(got) >= len(x.verify.records) {
				return Refused("The index of an xz stream names more blocks than the stream holds.")
			}
			got = append(got, rec)
		}
	}
	if err != nil {
		return Refused("The index of an xz stream is not valid.")
	}
	tail := make([]byte, int((4-c.n%4)%4)+4+12) // the index's padding and CRC32, the stream footer
	if _, err := io.ReadFull(x.br, tail); err != nil || !bytes.Equal(tail[len(tail)-2:], []byte("YZ")) {
		return Refused("The footer of an xz stream is not valid.")
	}
	if x.verify != nil {
		if err := x.verify.index(got, index, tail, c.n); err != nil {
			return err
		}
	}
	for {
		b, err := x.br.Peek(12)
		switch {
		case len(b) == 0 && errors.Is(err, io.EOF):
			return io.EOF
		case len(b) >= 4 && bytes.Equal(b[:4], []byte{0, 0, 0, 0}):
			_, _ = x.br.Discard(4)
			continue
		case len(b) == 12 && xzStreamHeader(b):
			if x.verify != nil {
				if !xzHeaderCRC(b) {
					return Refused("The header of an xz stream is not valid.")
				}
				x.verify.flags = b[7]
			}
			_, _ = x.br.Discard(12)
			x.check, x.done = xzCheckSize(b[7]), false
			return nil
		}
		return Refused("An xz stream is followed by content that is no xz stream.")
	}
}

// readVLI reads a variable-length integer of the xz file format (1.2): at most nine bytes, seven bits each.
func readVLI(r io.ByteReader) (uint64, error) {
	var v uint64
	for k := 0; k < 9; k++ {
		c, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		v |= uint64(c&0x7F) << (7 * k)
		if c&0x80 == 0 {
			return v, nil
		}
	}
	return 0, errors.New("xz: a variable-length integer is longer than nine bytes")
}

// endBlock skips the padding and the check after a block's data; a verifying reader compares them.
func (x *xzBlocks) endBlock() error {
	pad := (4 - x.counted.n%4) % 4
	skip := int(pad) + x.check
	if x.verify != nil {
		tail := make([]byte, skip)
		if _, err := io.ReadFull(x.br, tail); err != nil {
			return Refused("An xz block is cut off.")
		}
		if err := x.verify.endBlock(tail[:pad], tail[pad:], x.counted.n); err != nil {
			return err
		}
		x.block = nil
		return nil
	}
	if _, err := x.br.Discard(skip); err != nil {
		return Refused("An xz block is cut off.")
	}
	x.block = nil
	return nil
}

// blockHeader verifies the CRC32 of a block header and keeps what the next block is compared with: the sizes it states and the check of
// the stream's type.
func (v *xzVerify) blockHeader(h []byte) error {
	if crc32.ChecksumIEEE(h[:len(h)-4]) != binary.LittleEndian.Uint32(h[len(h)-4:]) {
		return Refused("An xz block header is not valid: its CRC32 does not match.")
	}
	v.sizes, v.out, v.header, v.sum = [2]int64{-1, -1}, 0, int64(len(h)), newCheck(v.flags)
	i := 2
	for k, flag := range [2]byte{0x40, 0x80} {
		if h[1]&flag == 0 {
			continue
		}
		var n uint64
		var ok bool
		n, i, ok = headerVLI(h, i)
		if !ok || n > 1<<62 {
			return Refused("An xz block header is not valid.")
		}
		v.sizes[k] = int64(n) //nolint:gosec // G115: bounded above
	}
	return nil
}

// headerVLI reads a variable-length integer of a block header at i, before its CRC32.
func headerVLI(h []byte, i int) (uint64, int, bool) {
	var n uint64
	for k := 0; k < 9 && i < len(h)-4; k++ {
		c := h[i]
		i++
		n |= uint64(c&0x7F) << (7 * k)
		if c&0x80 == 0 {
			return n, i, true
		}
	}
	return 0, i, false
}

// endBlock compares a block's padding, its check and the sizes its header stated; counted is the length of its header and compressed
// data.
func (v *xzVerify) endBlock(pad, check []byte, counted int64) error {
	if !bytes.Equal(pad, make([]byte, len(pad))) {
		return Refused("An xz block is not valid: its padding is not zero.")
	}
	if v.sum != nil && !bytes.Equal(checkBytes(v.sum), check) {
		return Refused("An xz block does not match its check.")
	}
	compressed := counted - v.header
	if v.sizes[0] >= 0 && v.sizes[0] != compressed || v.sizes[1] >= 0 && v.sizes[1] != v.out {
		return Refused("An xz block does not have the sizes its header states.")
	}
	v.records = append(v.records, [2]uint64{uint64(counted) + uint64(len(check)), uint64(v.out)}) //nolint:gosec // G115: counts are positive
	return nil
}

// checkBytes is a check as the stream stores it: CRC32 and CRC64 little-endian, SHA-256 as its digest.
func checkBytes(h hash.Hash) []byte {
	sum := h.Sum(nil)
	if h.Size() <= 8 {
		for i, j := 0, len(sum)-1; i < j; i, j = i+1, j-1 {
			sum[i], sum[j] = sum[j], sum[i]
		}
	}
	return sum
}

// index compares a stream's index with its blocks and its footer with its header and index: got are the records read, crc the CRC32 of
// the index up to its padding, tail the padding, the index's CRC32 and the footer, size the bytes of the index before its padding.
func (v *xzVerify) index(got [][2]uint64, crc hash.Hash32, tail []byte, size int64) error {
	pad := len(tail) - 16
	crc.Write(tail[:pad])
	footer := tail[pad+4:]
	backward := (int64(binary.LittleEndian.Uint32(footer[4:8])) + 1) * 4
	switch {
	case len(got) != len(v.records):
		return Refused("The index of an xz stream names fewer blocks than the stream holds.")
	case !bytes.Equal(tail[:pad], make([]byte, pad)) || crc.Sum32() != binary.LittleEndian.Uint32(tail[pad:pad+4]):
		return Refused("The index of an xz stream is not valid: its CRC32 does not match.")
	case crc32.ChecksumIEEE(footer[4:10]) != binary.LittleEndian.Uint32(footer[:4]) || footer[8] != 0 || footer[9] != v.flags ||
		backward != size+int64(pad)+4:
		return Refused("The footer of an xz stream does not match its header and index.")
	}
	for i, rec := range got {
		if rec != v.records[i] {
			return Refused("The index of an xz stream does not match its blocks.")
		}
	}
	v.records = v.records[:0]
	return nil
}

// blockDict reads the dictionary size of the lone LZMA2 filter of a block header and the uncompressed size the header states, -1 where
// it states none (the xz file format, 3.1).
func blockDict(h []byte) (dict, size int64, err error) {
	flags := h[1]
	if flags&0x3C != 0 || flags&0x03 != 0 {
		return 0, 0, Refused("An xz block uses a filter chain Quader does not read; only a lone LZMA2 filter is read.", errs.WithCause(ErrFilter))
	}
	i := 2
	size = -1
	for _, flag := range [2]byte{0x40, 0x80} {
		if flags&flag == 0 {
			continue
		}
		var n uint64
		var ok bool
		if n, i, ok = headerVLI(h, i); !ok || n > 1<<62 {
			return 0, 0, Refused("An xz block header is not valid.")
		}
		if flag == 0x80 {
			size = int64(n) //nolint:gosec // G115: bounded above
		}
	}
	id, i, ok := headerVLI(h, i)
	if !ok || id != 0x21 {
		return 0, 0, Refused("An xz block uses a filter Quader does not read; only LZMA2 is read.", errs.WithCause(ErrFilter))
	}
	props, i, ok := headerVLI(h, i)
	if !ok || props != 1 || i >= len(h)-4 {
		return 0, 0, Refused("An xz block header is not valid.")
	}
	bits := h[i] & 0x3F
	if h[i]&0xC0 != 0 || bits > 40 {
		return 0, 0, Refused("An xz block header is not valid.")
	}
	if bits == 40 {
		return 0xFFFFFFFF, size, nil
	}
	return int64(2|bits&1) << (bits/2 + 11), size, nil
}
