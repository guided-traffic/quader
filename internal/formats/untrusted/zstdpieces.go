package untrusted

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/errs"
)

// ZstdPieces decodes the pieces of a container that compresses each into a Zstandard frame of its own, all with one dictionary (a zchunk
// file, formats/rpm.md Q-RPM-214). One decoder serves every piece: a file has tens of thousands.
//
// The reference decoder takes the dictionary it was given for a frame that names none; the module decodes such a frame without one, to
// another text. So a frame states its dictionary and its size, as the reference encoder writes both, or it is refused.
type ZstdPieces struct {
	zr         *zstd.Decoder
	src        lookahead
	dictionary uint32
	window     int64
	work       *decoderWork
}

// NewZstdPieces returns a decoder of frames whose window is at most window bytes, compressed with dict, a dictionary in Zstandard's own
// format, or without one where dict is empty. The windows are charged to the work memory of ctx until Close, as [NewXZReader] charges a
// dictionary.
func NewZstdPieces(ctx context.Context, dict []byte, window int64) (*ZstdPieces, error) {
	z := &ZstdPieces{window: window, work: newDecoderWork(ctx)}
	var err error
	if len(dict) == 0 {
		z.zr, err = openZstd(nil, math.MaxInt64, window) // Piece bounds a frame's content
		return z, err
	}
	if z.zr, err = openZstd(nil, math.MaxInt64, window, zstd.WithDecoderDicts(dict)); err != nil {
		return nil, Refused("The dictionary is not a Zstandard dictionary.", errs.WithCause(err))
	}
	z.dictionary = binary.LittleEndian.Uint32(dict[4:]) // behind the magic number the decoder checked; never 0
	return z, nil
}

// Piece returns a reader of the content of the frame r holds, exactly size bytes: a frame that declares or holds another number is
// refused. The reader is valid until the next call.
func (z *ZstdPieces) Piece(r io.Reader, size int64) (io.Reader, error) {
	z.src = lookahead{r: r, buf: z.src.buf[:0]}
	f, ok := readZstdHeader(&z.src)
	switch {
	case !ok && z.src.err != nil && !errors.Is(z.src.err, io.EOF):
		return nil, z.src.err
	case !ok:
		return nil, Refused("The content is not a Zstandard frame.")
	case f.size != size:
		return nil, Refused(fmt.Sprintf("A Zstandard frame does not declare the %d bytes its container names.", size))
	case f.dictionary != z.dictionary:
		return nil, Refused(fmt.Sprintf("A Zstandard frame names the dictionary %d, its container has %d.", f.dictionary, z.dictionary))
	case f.window > z.window:
		return nil, windowTooLarge(fmt.Sprintf("a frame declares a window of more than %d bytes", z.window), z.window, f.window)
	}
	if err := z.work.hold(zstdMemory(f.window)); err != nil {
		return nil, err
	}
	if err := z.zr.Reset(&z.src); err != nil {
		return nil, err
	}
	return &pieceReader{zr: z.zr, left: size}, nil
}

// Close releases the decoder and gives back what it was charged.
func (z *ZstdPieces) Close() {
	z.zr.Close()
	z.work.release()
}

// pieceReader reads left bytes and the end of the frame after them. What follows the frame in its piece is decoded too, as the reference
// decoder does, so only frames without content may follow.
type pieceReader struct {
	zr   *zstd.Decoder
	left int64
}

func (f *pieceReader) Read(p []byte) (int, error) {
	n, err := f.zr.Read(p)
	f.left -= int64(n)
	if f.left < 0 || f.left > 0 && errors.Is(err, io.EOF) {
		return 0, Refused("A Zstandard frame does not hold the number of bytes it declares.")
	}
	return n, err
}
