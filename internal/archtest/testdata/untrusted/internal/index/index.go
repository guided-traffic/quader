// Package index opens decoders of its own: every one is a violation.
package index

import (
	"io"

	"example.test/fix/modules/xz"
	"example.test/fix/modules/xz/lzma"
	zs "example.test/fix/modules/zstd"
)

// Open hands a decoder's constructor on.
var Open = zs.NewReader

// XZ opens an xz stream by the module's configuration.
func XZ(r io.Reader) (io.Reader, error) { return xz.ReaderConfig{}.NewReader(r) }

// Chunks opens the chunks of a block.
func Chunks(r io.Reader) (io.Reader, error) { return lzma.Reader2Config{}.NewReader2(r) }
