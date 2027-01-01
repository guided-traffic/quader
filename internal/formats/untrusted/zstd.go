package untrusted

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/errs"
)

// NewZstdReader returns a reader of the Zstandard stream r whose decompressed bytes are capped at lim.UncompressedBytes: a stream
// that decompresses to more fails with TooLarge instead of ending quietly (R-DEB-034), and so does a frame whose window is past
// [MaxWindow]. It charges the window to the work memory of ctx as [NewXZReader] does a dictionary.
func NewZstdReader(ctx context.Context, r io.Reader, lim Limits) (io.Reader, error) {
	return NewZstdReaderMax(ctx, r, effective(lim).UncompressedBytes)
}

// NewZstdReaderMax is [NewZstdReader] with the cap given in bytes (see [NewXZReaderMax]).
func NewZstdReaderMax(ctx context.Context, r io.Reader, max int64) (io.Reader, error) {
	return NewZstdReaderWindow(ctx, r, max, MaxWindow)
}

// NewZstdReaderWindow is [NewZstdReaderMax] with a bound of its own on the window a frame may declare (R-DEB-039): the decoder keeps
// a window's bytes in memory, and a frame may declare up to the decompressed cap. A frame that states a smaller size than its window is
// decoded with a window of that size.
func NewZstdReaderWindow(ctx context.Context, r io.Reader, max, window int64) (io.Reader, error) {
	work := newDecoderWork(ctx)
	zr, err := openZstd(newDeclaredZstdFrames(r, window, work), max, window)
	if err != nil {
		return nil, err
	}
	return &decoderStream{r: &zstdReader{zr: zr, r: Limit(zr, max), max: max, window: window}, work: work}, nil
}

// NewZstdReaderByNeed is [NewZstdReaderWindow] for a stream only Quader decodes (Q-ARCH-1598): window bounds what the decoder holds, not
// what the header of the first frame declares. The frame is decoded with the window its decoding needs, at most window, and only content
// that reaches back further is TooLarge under [ErrWindow]; every byte handed out before is right. A stream that another decoder reads
// after Quader, one that allocates what the header declares, is held to its declared window by the other readers.
func NewZstdReaderByNeed(ctx context.Context, r io.Reader, max, window int64) (io.Reader, error) {
	frames := newZstdFrames(r, max, window, newDecoderWork(ctx))
	return zstdByNeed(frames, frames)
}

// zstdByNeed decodes what frames hands on through r.
func zstdByNeed(frames *zstdFrames, r io.Reader) (io.Reader, error) {
	zr, err := openZstd(r, frames.bound, frames.bound)
	if err != nil {
		return nil, err
	}
	return &decoderStream{r: &zstdReader{zr: zr, r: Limit(zr, frames.limit), frames: frames}, work: frames.work}, nil
}

// openZstd opens the module's decoder on the reader's goroutine and in its low-memory mode: it holds a window and 1 MiB, where it would
// otherwise allocate twice the window. It always streams: the module would decode a small *bytes.Buffer whole, into a slice of the size
// the frame declares. more are options besides these.
func openZstd(r io.Reader, max, window int64, more ...zstd.DOption) (*zstd.Decoder, error) {
	zr, err := zstd.NewReader(r, append([]zstd.DOption{
		zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(uint64(max)), //nolint:gosec // G115: positive bounds
		zstd.WithDecoderMaxWindow(uint64(window)), zstd.WithDecoderLowmem(true), zstd.WithDecodeBuffersBelow(0), //nolint:gosec // G115: positive bounds
	}, more...)...)
	if err != nil {
		return nil, Refused("The content is not a valid Zstandard stream.", errs.WithCause(err))
	}
	return zr, nil
}

// zstdReader releases the decoder's goroutines when the stream ends or fails.
type zstdReader struct {
	zr *zstd.Decoder
	r  io.Reader
	// max is the cap of the decompressed bytes and window the bound of a frame's window. The decoder answers a frame of one segment, whose
	// window is its content's declared size, with ErrDecoderSizeExceeded past either: past the window's in any case where that is smaller.
	max, window int64
	// frames is what the decoder reads where the stream is read by need, and n what it decompressed so far.
	frames *zstdFrames
	n      int64
}

func (z *zstdReader) Read(p []byte) (int, error) {
	n, err := z.r.Read(p)
	z.n += int64(n)
	if err != nil {
		z.zr.Close()
		switch {
		case errors.Is(err, io.EOF):
		case z.frames != nil:
			err = z.frames.refusal(err, z.n)
		case errors.Is(err, zstd.ErrWindowSizeExceeded), z.window < z.max && errors.Is(err, zstd.ErrDecoderSizeExceeded):
			bound := min(z.window, z.max)
			err = windowTooLarge(fmt.Sprintf("a frame of the stream declares a window of more than %d bytes", bound), bound, 0)
		case errors.Is(err, zstd.ErrDecoderSizeExceeded):
			err = contentTooLarge(z.max)
		}
	}
	return n, err
}
