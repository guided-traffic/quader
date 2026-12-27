package untrusted

import (
	"bytes"
	"errors"
	"fmt"
	"io"
)

// The .Z format of compress(1): two magic bytes, a byte with the longest code's bits and whether the table may be cleared, and LZW codes
// of 9 bits and more, their lowest bit first, in groups of eight.
const (
	lzwMagic     = "\x1f\x9d"
	lzwHeaderLen = 3
	lzwMinBits   = 9
	lzwMaxBits   = 16
	lzwClear     = 256 // the code that clears the table, where it may be
)

var errLZW = errors.New("the compress stream holds a code that names nothing")

// CompressHeader tells whether head begins like a stream of compress(1): its header, and codes that name something as far as head reaches.
// The two bytes of its magic alone tell little.
func CompressHeader(head []byte) bool {
	r, err := NewCompressReader(bytes.NewReader(head), int64(len(head))<<lzwMinBits) // a code of head names less than len(head) bytes
	if err != nil {
		return false
	}
	_, err = io.Copy(io.Discard, r)
	return err == nil
}

// NewCompressReader reads the stream of compress(1) r holds to r's end, which is the stream's: the format marks none and has no checksum.
// At most max decompressed bytes. The decoder holds 256 KiB.
func NewCompressReader(r io.Reader, max int64) (io.Reader, error) {
	var h [lzwHeaderLen]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, fmt.Errorf("the header of a compress stream: %w", err)
	}
	bits := uint(h[2] & 0x1f)
	if string(h[:2]) != lzwMagic || h[2]&0x60 != 0 || bits < lzwMinBits || bits > lzwMaxBits {
		return nil, errors.New("the header of a compress stream is not valid")
	}
	d := &lzwReader{r: r, max: bits, clears: h[2]&0x80 != 0, old: -1}
	d.reset()
	for i := range lzwClear {
		d.suffix[i] = byte(i)
	}
	d.pos = len(d.stack)
	return Limit(d, max), nil
}

type lzwReader struct {
	r      io.Reader
	max    uint // the longest code's bits
	clears bool

	bits   uint // the current code's bits
	last   int  // the last code of so many bits
	free   int  // the next code the table gives out
	old    int  // the code before, -1 for none
	first  byte // the first byte of what it names
	prefix [1 << lzwMaxBits]uint16
	suffix [1 << lzwMaxBits]byte

	group    [lzwMaxBits]byte // eight codes, or what is left of them
	at, have uint             // the bits of the group that were read, and those it has

	stack [1 << lzwMaxBits]byte // what the last code names, from pos on
	pos   int
	err   error
}

// reset begins the table anew, and the group.
func (d *lzwReader) reset() {
	d.bits, d.free = lzwMinBits, lzwClear
	if d.clears {
		d.free++
	}
	d.last = 1<<d.bits - 1
	d.at, d.have = 0, 0
}

func (d *lzwReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	n := 0
	for n < len(p) {
		if d.pos == len(d.stack) {
			if d.err == nil {
				d.err = d.decode()
			}
			if d.err != nil {
				break
			}
			continue
		}
		k := copy(p[n:], d.stack[d.pos:])
		d.pos += k
		n += k
	}
	if n > 0 {
		return n, nil
	}
	return 0, d.err
}

// code reads the next code; the bits left over at the end of the stream are none.
func (d *lzwReader) code() (int, error) {
	if d.free > d.last { // the codes grow, and what is left of the group is passed over
		d.bits++
		if d.last = 1<<d.bits - 1; d.bits == d.max {
			d.last = 1 << d.bits
		}
		d.at, d.have = 0, 0
	}
	if d.at+d.bits > d.have {
		if d.have > 0 && d.have < 8*d.bits {
			return 0, io.EOF // the last group
		}
		n, err := io.ReadFull(d.r, d.group[:d.bits])
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return 0, err
		}
		if d.at, d.have = 0, uint(n)*8; d.have < d.bits { //nolint:gosec // G115: at most 16
			return 0, io.EOF
		}
	}
	i, v := d.at/8, 0
	for k := range uint(3) {
		if i+k < uint(len(d.group)) {
			v |= int(d.group[i+k]) << (8 * k)
		}
	}
	v = v >> (d.at % 8) & (1<<d.bits - 1)
	d.at += d.bits
	return v, nil
}

// decode puts what the next code names on the stack.
func (d *lzwReader) decode() error {
	code, err := d.code()
	if err != nil {
		return err
	}
	if d.old < 0 {
		if code >= lzwClear {
			return errLZW
		}
		d.old, d.first = code, byte(code) //nolint:gosec // G115: compared above
		d.push(d.first)
		return nil
	}
	if d.clears && code == lzwClear {
		d.reset()
		d.free-- // the first code after it adds an entry nothing names
		return nil
	}
	next := code
	switch {
	case code > d.free, code == d.free && d.free >= 1<<d.max:
		return errLZW
	case code == d.free: // what the code before names, and its first byte once more
		d.push(d.first)
		code = d.old
	}
	for code >= lzwClear {
		d.push(d.suffix[code])
		code = int(d.prefix[code])
	}
	d.first = byte(code)
	d.push(d.first)
	if d.free < 1<<d.max {
		d.prefix[d.free], d.suffix[d.free] = uint16(d.old), d.first //nolint:gosec // G115: a code has at most 16 bits
		d.free++
	}
	d.old = next
	return nil
}

func (d *lzwReader) push(b byte) {
	d.pos--
	d.stack[d.pos] = b
}
