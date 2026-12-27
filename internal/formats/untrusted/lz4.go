package untrusted

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"

	"github.com/pierrec/lz4/v4"
)

// ErrDictionary is under the refusal of an LZ4 frame that names a dictionary, which is not part of the stream: who has it reads the frame.
var ErrDictionary = errors.New("the lz4 frame names a dictionary the stream does not hold")

// The magic numbers of an LZ4 stream: a frame, a frame of the legacy format, and a frame a reader passes over, whatever its last byte.
const (
	lz4Magic, lz4Legacy, lz4Skippable = 0x184d2204, 0x184c2102, 0x184d2a50
	// lz4HeaderMax is the longest header of a frame, its magic included.
	lz4HeaderMax = 19
)

// LZ4Header tells whether head begins with a whole header of an LZ4 frame, or with the magic of the legacy format, which has no other.
func LZ4Header(head []byte) bool {
	if len(head) < 4 {
		return false
	}
	if m := binary.LittleEndian.Uint32(head); m != lz4Magic && m != lz4Legacy {
		return false
	}
	ok, err := lz4.ValidFrameHeader(head[:min(len(head), lz4HeaderMax)])
	return ok && err == nil
}

// NewLZ4Reader reads the LZ4 frames br holds one after another, at most max decompressed bytes, and ends before the first bytes that are no
// frame, which it leaves in br; a stream that begins in the legacy format is read to br's end. The decoder holds a block as it is stored
// and one decompressed: 8 MiB together, 16 MiB of the legacy format.
func NewLZ4Reader(br *bufio.Reader, max int64) io.Reader {
	return Limit(lz4.NewReader(&lz4Frames{br: br}), max)
}

// lz4Frames is the LZ4 frames br holds one after another, as they stand.
type lz4Frames struct {
	br     *bufio.Reader
	left   int64 // what is still to be read of the part br stands in: a header, a block, a frame's end
	blocks bool  // the part after it is a block, or the frame's end
	begun  bool  // a frame was read
	// blockSum and sum are the lengths of the checksums after each block and after the frame's end.
	blockSum, sum int64
}

func (f *lz4Frames) Read(p []byte) (int, error) {
	if f.left == 0 {
		if err := f.next(); err != nil {
			return 0, err
		}
	}
	n, err := f.br.Read(p[:min(int64(len(p)), f.left)])
	f.left -= int64(n)
	return n, err
}

// next measures the part br stands at by its first bytes (the LZ4 frame format 1.6). Of one cut short the decoder reads what there is.
func (f *lz4Frames) next() error {
	b, err := f.br.Peek(8)
	if err != nil && !errors.Is(err, io.EOF) && len(b) == 0 {
		return err
	}
	if len(b) < 4 || !f.blocks && len(b) < 5 {
		if f.begun && !f.blocks && !lz4Begins(b) {
			return io.EOF
		}
		f.left = 1
		return nil
	}
	size := func(flag byte, n int64) int64 {
		if b[4]&flag == 0 {
			return 0
		}
		return n
	}
	switch v := binary.LittleEndian.Uint32(b); {
	case f.blocks && v == 0:
		f.left, f.blocks = 4+f.sum, false
	case f.blocks:
		f.left = 4 + int64(v&math.MaxInt32) + f.blockSum // the highest bit marks a block that is not compressed
	case v == lz4Magic && b[4]&0x01 != 0:
		return ErrDictionary
	case v == lz4Magic:
		f.left, f.blocks = 4+3+size(0x08, 8), true // the content's size
		f.blockSum, f.sum = size(0x10, 4), size(0x04, 4)
	case v == lz4Legacy && !f.begun:
		f.left = math.MaxInt64
	case v>>8 == lz4Skippable>>8 && len(b) == 8:
		f.left = 8 + int64(binary.LittleEndian.Uint32(b[4:]))
	case v>>8 == lz4Skippable>>8:
		f.left = int64(len(b))
	case !f.begun:
		f.left = int64(len(b)) // the decoder says what is wrong
	default:
		return io.EOF
	}
	f.begun = true
	return nil
}

// lz4Begins tells whether the few bytes b may be the beginning of a frame that is cut short.
func lz4Begins(b []byte) bool {
	magic := binary.LittleEndian.AppendUint32(nil, lz4Magic)
	return len(b) > 0 && bytes.HasPrefix(b, magic[:min(len(b), len(magic))])
}
