package untrusted

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"

	"github.com/ulikunitz/xz/lzma"
)

// The records of an lzip member (the lzip manual, "File format"): the magic, the version and the coded dictionary size, an LZMA stream with
// fixed properties that ends with a marker, and the content's CRC32, its size and the member's size.
const (
	lzipMagic      = "LZIP"
	lzipHeaderLen  = 6
	lzipTrailerLen = 20
	// lzipProperties is the properties' byte of an LZMA stream with lc 3, lp 0 and pb 2.
	lzipProperties = 0x5d
)

// LzipHeader tells whether head begins with the header of an lzip member and the first byte of its LZMA stream, which is zero.
func LzipHeader(head []byte) bool {
	_, ok := lzipDictionary(head)
	return ok && len(head) > lzipHeaderLen && head[lzipHeaderLen] == 0
}

// lzipDictionary is the dictionary the header at the beginning of head states: a power of two less some sixteenths of it, 4 KiB to 512 MiB.
func lzipDictionary(head []byte) (int64, bool) {
	if len(head) < lzipHeaderLen || string(head[:4]) != lzipMagic || head[4] != 1 {
		return 0, false
	}
	size := int64(1) << (head[5] & 0x1f)
	size -= size / 16 * int64(head[5]>>5)
	return size, size >= lzma.MinDictCap && size <= 512<<20
}

// NewLzipReader reads the lzip members br holds one after another, at most max decompressed bytes, each with a dictionary of at most
// [MaxWindow] bytes, and ends before the first bytes that do not begin like a member, which it leaves in br. The dictionaries of all
// members together are bounded as those of an xz stream's blocks are ([NewXZBlocksReader], Q-ARCH-1561). The checksum and the sizes a
// member ends with are verified. The dictionaries are charged to the work memory of ctx as [NewXZReader] charges them.
func NewLzipReader(ctx context.Context, br *bufio.Reader, max int64) io.Reader {
	work := newDecoderWork(ctx)
	return &decoderStream{r: Limit(&lzipReader{br: br, work: work}, max), work: work}
}

type lzipReader struct {
	br     *bufio.Reader
	member io.Reader // the decoder of the current member, nil between members
	in     *lzipBody
	crc    uint32
	out    int64 // the bytes the current member decoded to
	// decoded are the bytes all members decoded to so far, dicts the sum of the dictionaries allocated so far.
	decoded, dicts int64
	work           *decoderWork
	begun          bool
	err            error
}

// lzipBody is a member's LZMA stream behind the header of the classic format, which states what lzip fixes. It counts the stream's bytes.
type lzipBody struct {
	head []byte
	br   *bufio.Reader
	n    int64
}

func (b *lzipBody) ReadByte() (byte, error) {
	if len(b.head) > 0 {
		c := b.head[0]
		b.head = b.head[1:]
		return c, nil
	}
	c, err := b.br.ReadByte()
	if err == nil {
		b.n++
	}
	return c, err
}

func (b *lzipBody) Read(p []byte) (int, error) {
	for i := range p {
		c, err := b.ReadByte()
		if err != nil {
			return i, err
		}
		p[i] = c
	}
	return len(p), nil
}

func (l *lzipReader) Read(p []byte) (int, error) {
	for l.err == nil {
		if l.member == nil {
			l.err = l.next()
			continue
		}
		n, err := l.member.Read(p)
		l.crc = crc32.Update(l.crc, crc32.IEEETable, p[:n])
		l.out += int64(n)
		l.decoded += int64(n)
		switch {
		case errors.Is(err, io.EOF):
			l.err = l.end()
		case err != nil:
			l.err = lzipBroken(err)
		}
		if n > 0 {
			return n, nil
		}
	}
	return 0, l.err
}

// lzipBroken is the refusal of a member that breaks with err, which stays under it.
func lzipBroken(err error) error { return fmt.Errorf("the lzip member is not valid: %w", err) }

// next begins the member that follows; io.EOF where none does.
func (l *lzipReader) next() error {
	head, err := l.br.Peek(lzipHeaderLen)
	if len(head) == 0 && err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if l.begun && !bytes.HasPrefix(head, []byte(lzipMagic)) {
		return io.EOF
	}
	dict, ok := lzipDictionary(head)
	if !ok {
		return lzipBroken(errors.New("its header states no version or dictionary the format has"))
	}
	if dict > MaxWindow {
		return windowTooLarge(fmt.Sprintf("an lzip member declares a dictionary of %d bytes, more than %d", dict, MaxWindow), MaxWindow, dict)
	}
	if l.dicts += dict; l.dicts > MaxWindow+dictPerByte*l.decoded {
		return windowTooLarge(fmt.Sprintf("the members of an lzip stream declare dictionaries of %d bytes together for %d bytes of content", l.dicts, l.decoded),
			MaxWindow+dictPerByte*l.decoded, l.dicts)
	}
	if err := l.work.hold(dict); err != nil {
		return err
	}
	_, _ = l.br.Discard(lzipHeaderLen)                                                // it was peeked
	classic := binary.LittleEndian.AppendUint32([]byte{lzipProperties}, uint32(dict)) //nolint:gosec // G115: at most MaxWindow
	classic = append(classic, bytes.Repeat([]byte{0xff}, 8)...)                       // no size: the stream ends with its marker
	l.in = &lzipBody{head: classic, br: l.br}
	dec, err := lzma.ReaderConfig{DictCap: MaxWindow}.NewReader(l.in)
	if err != nil {
		return lzipBroken(err)
	}
	l.member, l.crc, l.out, l.begun = dec, 0, 0, true
	return nil
}

// end verifies what a member ends with.
func (l *lzipReader) end() error {
	l.member = nil
	var t [lzipTrailerLen]byte
	if _, err := io.ReadFull(l.br, t[:]); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return lzipBroken(err)
	}
	le := binary.LittleEndian
	if le.Uint32(t[:]) != l.crc || le.Uint64(t[4:]) != uint64(l.out) || le.Uint64(t[12:]) != uint64(l.in.n+lzipHeaderLen+lzipTrailerLen) { //nolint:gosec // G115: counts are positive
		return lzipBroken(errors.New("its checksum or its sizes do not match its content"))
	}
	return nil
}
