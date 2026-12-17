package untrusted

import (
	"compress/bzip2"
	"io"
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
