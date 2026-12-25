package untrusted

import (
	"compress/bzip2"
	"errors"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
)

// tarCodec is a compression a TarReader reads other than gzip. Its stream sits on the reader's count of compressed bytes, so the ratio
// of every entry read and the cap of inflated bytes hold for it as they hold for gzip.
type tarCodec struct {
	name string
	// open returns the decompressed stream of r; limit is the reader's cap of inflated bytes.
	open func(r *countReader, l Limits, limit int64) (io.Reader, error)
}

// ZstdCompressed reads a Zstandard-compressed tar, with every other rule and bound alike: a conda package's info member
// (formats/conda.md R-CONDA-004). The decoder reads by need ([NewZstdReaderByNeed]) with a window of at most Limits.UncompressedBytes,
// what the read may hold in memory.
func ZstdCompressed() TarOption { return ZstdCharged(0, func(int64) error { return nil }) }

// ZstdCharged is [ZstdCompressed] with a window of its own, 0 for Limits.UncompressedBytes, for a caller that charges what the decoder
// allocates (R-ARCH-005): charge is called with the bytes before they are allocated, for the first frame and for a later one that needs
// more, and its error ends the read.
func ZstdCharged(window int64, charge func(bytes int64) error) TarOption {
	return func(t *TarReader) {
		t.codec = &tarCodec{name: "Zstandard", open: func(r *countReader, l Limits, limit int64) (io.Reader, error) {
			// The frames are looked at below the count, so the ratio of an entry is held to the bytes the decoder took for it and not to
			// what the look read ahead.
			held := window
			if held <= 0 {
				held = l.UncompressedBytes
			}
			frames := newZstdFrames(r.br, limit, held, func(n int64) error {
				if err := charge(n); err != nil {
					return t.st.fail(err) // the reader's error whatever the tar reader above makes of it
				}
				return nil
			})
			r.r = frames
			return zstdByNeed(frames, r)
		}}
	}
}

// Bzip2Compressed reads a bzip2-compressed tar, with every other rule and bound alike: a conda package of the format .tar.bz2
// (formats/conda.md R-CONDA-004). The standard library's decoder holds one block of at most 900 kB.
func Bzip2Compressed() TarOption {
	return func(t *TarReader) {
		t.codec = &tarCodec{name: "bzip2", open: func(r *countReader, _ Limits, _ int64) (io.Reader, error) {
			return bzip2.NewReader(r), nil
		}}
	}
}

// XzCompressed reads an xz-compressed tar, with every other rule and bound alike: a Conan archive .txz (formats/conan.md R-CONAN-012,
// Q-CONAN-12). The decoder reads concatenated streams, as Python's lzma does, with a dictionary bound by Limits.UncompressedBytes, so a
// block that declares a larger one is TooLarge before the decoder allocates it; and it verifies the checks of the blocks, the index and
// the footer, as the gzip reader verifies its CRC32 (architecture.md Q-ARCH-1386).
func XzCompressed() TarOption {
	return func(t *TarReader) {
		t.codec = &tarCodec{name: "xz", open: func(r *countReader, l Limits, limit int64) (io.Reader, error) {
			xr, err := newXZVerified(r, limit, l.UncompressedBytes)
			if err != nil {
				return nil, xzDamage(err)
			}
			return xzStream{xr}, nil
		}}
	}
}

// xzStream hands the decoder's refusal of a damaged stream to the tar reader as a plain error, which it names as a damaged xz-compressed
// tar; a bound the decoder meets stays TooLarge.
type xzStream struct{ r io.Reader }

func (x xzStream) Read(p []byte) (int, error) {
	n, err := x.r.Read(p)
	return n, xzDamage(err)
}

func xzDamage(err error) error {
	var e *errs.Error
	if errors.As(err, &e) && e.Kind == errs.Unprocessable {
		return errors.New(e.Detail)
	}
	return err
}
