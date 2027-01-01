package untrusted

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
)

const (
	// zstdLook is how many compressed bytes of a frame are read ahead to see what it decompresses to. A frame that declares a window of no
	// more than this is not looked at.
	zstdLook = 1 << 20
	// zstdBlock is the most a block decompresses to (RFC 8878, 3.1.1.2.4). No window is cut below it, so a cut never refuses a block.
	zstdBlock = 128 << 10
)

// zstdFrames hands the module's decoder a Zstandard stream whose first frame declares the window its decoding needs instead of the one
// its header claims (Q-ARCH-1598): the smallest of the declared one, the bound, the size the frame states and, where the frame ends within
// the look, what its blocks can decompress to. The module allocates what a header declares and has no option that cuts a window. A mistake
// here can refuse a stream; it cannot make the decoder hold more, since the module holds the window it was given, nor change a byte, since
// the module checks every match against that window. A later frame is passed on as it is.
//
// The decoder reads no byte past the block it decodes, so when it fails, frame is the one it was in.
type zstdFrames struct {
	src lookahead
	// bound is the largest window handed on, limit the most content the caller takes.
	bound, limit int64
	// work is charged what the decoder allocates, and what the look holds, before it does.
	work *decoderWork
	// declared says that every frame keeps the window it declares, cut to the size it states ([NewZstdReaderWindow]): nothing is looked at
	// and nothing refused here.
	declared bool

	out     []byte // a header written here, handed on before anything else
	left    int64  // the bytes of src to hand on before the next header: a frame's or block's own, a checksum, a skippable frame
	inFrame bool   // the next header is a block's
	raw     bool   // the rest of src is handed on unread: what is no frame is the module's to refuse
	later   bool   // the first frame has begun
	frame   zstdFrame
}

// zstdFrame is what a frame's header declares and what became of it.
type zstdFrame struct {
	header     int64  // the bytes of the header
	window     int64  // the window; the content's size for a frame of one segment
	size       int64  // the content's size, -1 where the header states none
	dictionary uint32 // the dictionary it names, 0 for none
	single     bool   // one segment, which has no window descriptor
	checksum   bool
	cut        bool // decoded with the bound, though the frame declares that it reaches back further
	over       bool // a later frame that declares more than the bound, which the module refuses
}

// newZstdFrames reads r for a decoder that holds a window of at most window bytes and whose caller takes at most limit bytes of content.
func newZstdFrames(r io.Reader, limit, window int64, work *decoderWork) *zstdFrames {
	// The largest window a descriptor can say within the bound, and none past the content the caller takes.
	bound := zstdWindow(zstdDescriptor(max(window, zstdBlock)+1) - 1)
	bound = min(bound, zstdWindow(zstdDescriptor(max(limit, zstdBlock))))
	return &zstdFrames{src: lookahead{r: r}, bound: bound, limit: limit, work: work}
}

// newDeclaredZstdFrames reads r for a decoder that refuses a frame that declares a window of more than window bytes.
func newDeclaredZstdFrames(r io.Reader, window int64, work *decoderWork) *zstdFrames {
	return &zstdFrames{src: lookahead{r: r}, bound: window, work: work, declared: true}
}

// zstdWindow is the window a descriptor declares (RFC 8878, 3.1.1.1.2): 1 KiB to 3.75 TiB, ascending with the descriptor.
func zstdWindow(descriptor byte) int64 { return int64(8+descriptor&7) << (7 + descriptor>>3) }

// zstdDescriptor is the descriptor of the smallest window of at least n bytes, the largest one's past it.
func zstdDescriptor(n int64) byte {
	return byte(min(sort.Search(256, func(d int) bool { return zstdWindow(byte(d)) >= n }), 255)) //nolint:gosec // G115: 0 to 255
}

// zstdMemory is what the module allocates for a window before a frame's first block, in its low-memory mode.
func zstdMemory(window int64) int64 {
	if window < 2<<20 {
		return 2 * window
	}
	return window + 1<<20
}

func (z *zstdFrames) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		switch {
		case len(z.out) > 0:
			n := copy(p, z.out)
			z.out = z.out[n:]
			return n, nil
		case z.left > 0:
			n, err := z.src.Read(p[:min(int64(len(p)), z.left)])
			z.left -= int64(n)
			return n, err
		case z.raw:
			return z.src.Read(p)
		case z.inFrame:
			z.nextBlock()
		default:
			if err := z.nextFrame(); err != nil {
				return 0, err
			}
		}
	}
}

// nextBlock reads the header of a block and hands the block on, after the last one the frame's checksum with it.
func (z *zstdFrames) nextBlock() {
	head, ok := z.src.peek(3)
	if !ok {
		z.raw = true
		return
	}
	b := readZstdBlock(head)
	z.raw = !b.valid
	z.left = 3 + b.stored
	if b.last {
		z.inFrame = false
		if z.frame.checksum {
			z.left += 4
		}
	}
}

// nextFrame reads the header of a frame and hands it on, the first one's with the window its decoding needs.
func (z *zstdFrames) nextFrame() error {
	head, ok := z.src.peek(5)
	if !ok {
		z.raw = true // the end of the stream, or of what the source gives
		return nil
	}
	if head[0]&0xF0 == 0x50 && string(head[1:4]) == "\x2a\x4d\x18" { // a skippable frame
		if head, ok = z.src.peek(8); ok {
			z.left = 8 + int64(binary.LittleEndian.Uint32(head[4:]))
		}
		z.raw = !ok
		return nil
	}
	f, ok := readZstdHeader(&z.src)
	if !ok {
		z.raw = true
		return nil
	}
	z.inFrame, z.left = true, f.header
	if z.declared {
		return z.asDeclared(f)
	}
	if f.size > z.limit {
		return contentTooLarge(z.limit) // or the frame states a wrong size, and is damaged
	}
	window := f.window
	switch {
	case !z.later:
		z.later = true
		if window, f.cut = z.need(f); window < f.window {
			z.declare(f, window)
		}
	case window > z.bound:
		f.over = true
	}
	z.frame = f
	if f.over {
		return nil
	}
	return z.allocate(window)
}

// asDeclared hands on a frame with the window it declares, or with that of the size it states where that is smaller. One that declares more
// than the bound is the module's to refuse.
func (z *zstdFrames) asDeclared(f zstdFrame) error {
	if f.window > z.bound {
		return nil
	}
	window := f.window
	if f.size >= 0 {
		window = min(window, zstdWindow(zstdDescriptor(max(f.size, zstdBlock))))
	}
	if window < f.window {
		z.declare(f, window)
	}
	return z.allocate(window)
}

// readZstdHeader reads the frame header (RFC 8878, 3.1.1.1) src begins with and hands none of it on. ok is false for one the module
// refuses, and where src ends or fails within it.
func readZstdHeader(src *lookahead) (f zstdFrame, ok bool) {
	head, ok := src.peek(5)
	if !ok {
		return f, false
	}
	d := head[4]
	if string(head[:4]) != "\x28\xb5\x2f\xfd" || d&0x08 != 0 {
		return f, false
	}
	f = zstdFrame{size: -1, single: d&0x20 != 0, checksum: d&0x04 != 0}
	dictionary := int64(1) << (d & 3) >> 1 // 0, 1, 2 or 4 bytes
	stated := int64(1) << (d >> 6)         // 2, 4 or 8 bytes; one for a frame of one segment, else none
	if stated == 1 && !f.single {
		stated = 0
	}
	at := 5 + dictionary
	if !f.single {
		at++
	}
	f.header = at + stated
	if head, ok = src.peek(int(f.header)); !ok {
		return f, false
	}
	var id [4]byte
	copy(id[:], head[at-dictionary:at])
	f.dictionary = binary.LittleEndian.Uint32(id[:])
	if stated > 0 {
		var le [8]byte
		copy(le[:], head[at:])
		size := binary.LittleEndian.Uint64(le[:])
		if stated == 2 {
			size += 256
		}
		f.size = int64(min(size, math.MaxInt64)) //nolint:gosec // G115: bounded
	}
	if f.window = f.size; !f.single {
		f.window = zstdWindow(head[5])
	}
	return f, true
}

// need is the window the first frame is decoded with; cut says that it is the bound and the frame may reach back further.
func (z *zstdFrames) need(f zstdFrame) (window int64, cut bool) {
	content := f.window
	switch {
	case f.single:
	case f.size >= 0:
		content = f.size
	case f.window > zstdLook:
		content = z.look(f)
	}
	if content >= f.window && f.window <= z.bound {
		return f.window, false
	}
	content = max(min(content, f.window), zstdBlock)
	return min(zstdWindow(zstdDescriptor(content)), z.bound, f.window), content > z.bound
}

// look is the most the blocks of a frame that states no size decompress to, where the frame ends or breaks off within the look, else the
// window the frame declares.
func (z *zstdFrames) look(f zstdFrame) int64 {
	content := int64(0)
	for at := f.header; at <= f.header+zstdLook && content < min(f.window, z.bound); {
		head, ok := z.src.peek(int(at) + 3)
		if !ok {
			return content
		}
		b := readZstdBlock(head[at:])
		if !b.valid {
			return content
		}
		content += b.content
		if b.last {
			return content
		}
		at += 3 + b.stored
	}
	return f.window
}

// declare writes the frame's header with the descriptor of window: in the place of its own, or into the header of a frame of one segment.
func (z *zstdFrames) declare(f zstdFrame, window int64) {
	head, _ := z.src.peek(int(f.header))
	rest := head[5:]
	if !f.single {
		rest = head[6:]
	}
	z.out = append(append(slices.Clone(head[:4]), head[4]&^0x20, zstdDescriptor(window)), rest...)
	z.src.skip(int(f.header))
	z.left = 0
}

// allocate says what the decoder allocates for a window, and what the look holds, before it does. The decoder keeps the allocation of an
// earlier frame that is large enough.
func (z *zstdFrames) allocate(window int64) error {
	return z.work.hold(zstdMemory(window) + int64(cap(z.src.buf)))
}

// refusal is the error the decoder of z ended with after read bytes, as the reader answers it: a bound where a later frame declares more
// than it or the content of a frame that was cut reaches back further, else the error itself.
func (z *zstdFrames) refusal(err error, read int64) error {
	if z.frame.over {
		return windowTooLarge(fmt.Sprintf("a later frame of the stream declares a window of more than %d bytes", z.bound), z.bound, z.frame.window)
	}
	// The module has no error value for a match past the window. One past the content so far, or past the window the frame declares, is
	// damage.
	var offset, inBlock int64
	if _, serr := fmt.Sscanf(err.Error(), "match offset (%d) bigger than current history (%d)", &offset, &inBlock); serr != nil ||
		!z.frame.cut || offset <= z.bound || offset > min(z.frame.window, read+inBlock) {
		return err
	}
	if offset > z.limit {
		return contentTooLarge(z.limit)
	}
	return windowTooLarge(fmt.Sprintf("the content needs a window of more than %d bytes to decompress", z.bound), z.bound, offset)
}

// zstdBlockHeader is what the three bytes before a block say (RFC 8878, 3.1.1.2).
type zstdBlockHeader struct {
	stored  int64 // the bytes of the block in the stream
	content int64 // the most it decompresses to
	last    bool
	valid   bool // false for the reserved type
}

func readZstdBlock(head []byte) zstdBlockHeader {
	h := int64(head[0]) | int64(head[1])<<8 | int64(head[2])<<16
	b := zstdBlockHeader{stored: h >> 3, content: h >> 3, last: h&1 != 0, valid: true}
	switch h >> 1 & 3 {
	case 1: // run-length
		b.stored = 1
	case 2: // compressed
		b.content = zstdBlock
	case 3:
		b.valid = false
	}
	return b
}

// lookahead reads ahead of what it hands on, and no byte more than it is asked for.
type lookahead struct {
	r   io.Reader
	buf []byte // read ahead
	at  int    // what of buf is handed on
	err error  // what ended r, answered once buf is handed on
}

// peek returns the next n bytes; ok is false where r ends or fails before them. They are valid until the next call.
func (l *lookahead) peek(n int) (b []byte, ok bool) {
	if more := l.at + n - len(l.buf); more > 0 {
		l.buf = slices.Grow(l.buf, more)
	}
	for len(l.buf) < l.at+n && l.err == nil {
		m, err := l.r.Read(l.buf[len(l.buf) : l.at+n])
		l.buf, l.err = l.buf[:len(l.buf)+m], err
	}
	if len(l.buf) < l.at+n {
		return nil, false
	}
	return l.buf[l.at : l.at+n], true
}

func (l *lookahead) skip(n int) {
	if l.at += n; l.at < len(l.buf) {
		return
	}
	l.buf, l.at = l.buf[:0], 0
	if cap(l.buf) > 1<<10 {
		l.buf = nil // the look is over
	}
}

func (l *lookahead) Read(p []byte) (int, error) {
	if l.at < len(l.buf) {
		n := copy(p, l.buf[l.at:])
		l.skip(n)
		return n, nil
	}
	if l.err != nil {
		return 0, l.err
	}
	return l.r.Read(p)
}
