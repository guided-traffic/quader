package repodata

import (
	"io"

	"github.com/klauspost/compress/zstd"
)

// level is the Zstandard level of every index Quader compresses: zstd's default, level 3 (R-CONDA-006).
var level = zstd.EncoderLevelFromZstd(3)

// What a compressor holds beside what it reads and writes: its window and tables, which it takes with the first block past the smallest one.
const (
	compressorBytes      = 19 << 20
	smallCompressorBytes = 2 << 20
	smallContent         = 64 << 10
)

// CompressorBytes is what the compressor of n bytes holds, -1 for a stream whose length is not known: what a request charges to the
// replica's memory guard before it compresses (Q-CONDA-20050).
func CompressorBytes(n int64) int64 {
	if n >= 0 && n <= smallContent {
		return smallCompressorBytes
	}
	return compressorBytes
}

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
