package repodata

import (
	"io"

	"github.com/klauspost/compress/zstd"
)

// level is the Zstandard level of every index Quader compresses: zstd's default, level 3 (R-CONDA-006).
var level = zstd.EncoderLevelFromZstd(3)

// Compress compresses an index or a shard in one frame on one goroutine, so that the same bytes compress to the same bytes on every
// replica of one build.
func Compress(b []byte) ([]byte, error) {
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(level), zstd.WithEncoderConcurrency(1))
	if err != nil {
		return nil, err
	}
	return enc.EncodeAll(b, nil), enc.Close()
}

// NewCompressor compresses a stream to w at the same level, on one goroutine: a classic index written while it is sent or stored
// (R-CONDA-007). The caller closes it to end the frame.
func NewCompressor(w io.Writer) (io.WriteCloser, error) {
	return zstd.NewWriter(w, zstd.WithEncoderLevel(level), zstd.WithEncoderConcurrency(1))
}
