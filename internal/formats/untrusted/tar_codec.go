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
	open func(r io.Reader, l Limits, limit int64) (io.Reader, error)
}

// ZstdCompressed reads a Zstandard-compressed tar, with every other rule and bound alike: a conda package's info member
// (formats/conda.md R-CONDA-004). The decoder is [NewZstdReaderWindow]'s: its window is bound by Limits.UncompressedBytes, what the read
// may hold in memory, so a frame that declares a larger window is TooLarge before the decoder allocates it.
func ZstdCompressed() TarOption {
	return func(t *TarReader) {
		t.codec = &tarCodec{name: "Zstandard", open: func(r io.Reader, l Limits, limit int64) (io.Reader, error) {
			return NewZstdReaderWindow(r, limit, l.UncompressedBytes)
		}}
	}
}

// Bzip2Compressed reads a bzip2-compressed tar, with every other rule and bound alike: a conda package of the format .tar.bz2
// (formats/conda.md R-CONDA-004). The standard library's decoder holds one block of at most 900 kB.
func Bzip2Compressed() TarOption {
	return func(t *TarReader) {
		t.codec = &tarCodec{name: "bzip2", open: func(r io.Reader, _ Limits, _ int64) (io.Reader, error) {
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
		t.codec = &tarCodec{name: "xz", open: func(r io.Reader, l Limits, limit int64) (io.Reader, error) {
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
