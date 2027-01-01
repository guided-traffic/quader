package untrusted

import (
	"context"
	"io"
)

// MaxWindow is the largest dictionary of an xz block and the largest window of a Zstandard frame a stream of someone else's is decoded
// with, whatever its header declares (Q-ARCH-1560): a decoder allocates it before the first byte. It is the dictionary of xz -9 and the
// window of zstd up to level 21. A stream that declares more is refused, except where a Zstandard stream is read by need
// ([NewZstdReaderByNeed]).
const MaxWindow = 64 << 20

// MaxNeededWindow is the largest window a Zstandard stream read by need is decoded with where its reader is sized for it: the reader of a
// conda package and the malware walk, which reads what that one accepted (Q-ARCH-7330). It is the window of zstd's highest level, 22, and
// the most the zstd tool decodes without a flag.
const MaxNeededWindow = 128 << 20

// NewXZReader returns a reader of the xz stream r whose decompressed bytes are capped at lim.UncompressedBytes: a stream that
// decompresses to more fails with TooLarge instead of ending quietly (R-DEB-034), and so does a block whose dictionary is past
// [MaxWindow]. Quader parses the container itself and verifies its checks ([newXZVerified]); the xz module, whose own reader allocates
// the dictionary a block declares (Q-DEB-24), decodes the LZMA2 chunks alone. Like every decoder of this package that takes a context, it
// charges what it is about to allocate to the work memory of ctx by itself and gives it back at the stream's end or its first error
// (Q-ARCH-219300); a guard without room ends the read with its own refusal ([NoRoom]).
func NewXZReader(ctx context.Context, r io.Reader, lim Limits) (io.Reader, error) {
	return NewXZReaderMax(ctx, r, effective(lim).UncompressedBytes)
}

// NewXZReaderMax is [NewXZReader] with the cap given in bytes, for a reader whose bound is its own: the parse of a remote's index
// reads up to 1 GiB (R-DEB-023, R-DEB-034), which the shared defaults never allow.
func NewXZReaderMax(ctx context.Context, r io.Reader, max int64) (io.Reader, error) {
	return newXZVerified(r, max, MaxWindow, newDecoderWork(ctx))
}
