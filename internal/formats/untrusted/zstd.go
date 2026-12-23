package untrusted

import (
	"errors"
	"fmt"
	"io"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/errs"
)

// NewZstdReader returns a reader of the Zstandard stream r whose decompressed bytes are capped at lim.UncompressedBytes: a stream
// that decompresses to more fails with TooLarge instead of ending quietly (R-DEB-034), and so does a frame whose window is past
// [MaxWindow].
func NewZstdReader(r io.Reader, lim Limits) (io.Reader, error) {
	return NewZstdReaderMax(r, effective(lim).UncompressedBytes)
}

// NewZstdReaderMax is [NewZstdReader] with the cap given in bytes (see [NewXZReaderMax]).
func NewZstdReaderMax(r io.Reader, max int64) (io.Reader, error) {
	return NewZstdReaderWindow(r, max, MaxWindow)
}

// NewZstdReaderWindow is [NewZstdReaderMax] with a bound of its own on the window a frame may declare (R-DEB-039): the decoder keeps
// a window's bytes in memory, and a frame may declare up to the decompressed cap. The decoder runs on the reader's goroutine and in its
// low-memory mode: it holds a window and 1 MiB, where it would otherwise allocate twice the window. It always streams: the module would
// decode a small *bytes.Buffer whole, into a slice of the size the frame declares.
func NewZstdReaderWindow(r io.Reader, max, window int64) (io.Reader, error) {
	zr, err := zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(uint64(max)), //nolint:gosec // G115: positive bounds
		zstd.WithDecoderMaxWindow(uint64(window)), zstd.WithDecoderLowmem(true), zstd.WithDecodeBuffersBelow(0)) //nolint:gosec // G115: positive bounds
	if err != nil {
		return nil, Refused("The content is not a valid Zstandard stream.", errs.WithCause(err))
	}
	return &zstdReader{zr: zr, r: Limit(zr, max), max: max, window: window}, nil
}

// zstdReader releases the decoder's goroutines when the stream ends or fails.
type zstdReader struct {
	zr *zstd.Decoder
	r  io.Reader
	// max is the cap of the decompressed bytes and window the bound of a frame's window. The decoder answers a frame of one segment, whose
	// window is its content's declared size, with ErrDecoderSizeExceeded past either: past the window's in any case where that is smaller.
	max, window int64
}

func (z *zstdReader) Read(p []byte) (int, error) {
	n, err := z.r.Read(p)
	if err != nil {
		z.zr.Close()
		switch {
		case errors.Is(err, zstd.ErrWindowSizeExceeded), z.window < z.max && errors.Is(err, zstd.ErrDecoderSizeExceeded):
			err = windowTooLarge(fmt.Sprintf("a frame of the stream declares a window of more than %d bytes", min(z.window, z.max)))
		case errors.Is(err, zstd.ErrDecoderSizeExceeded):
			err = TooLarge("the content is larger than the limit for a decompressed stream")
		}
	}
	return n, err
}
