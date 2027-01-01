package index

import (
	"io"

	"example.test/fix/internal/formats/untrusted"
	"example.test/fix/modules/xz"
)

// Write compresses, which declares a window and allocates none a stream names.
func Write(w io.Writer) (io.Writer, error) { return xz.NewWriter(w) }

// walk reads an archive without its ratio.
func walk() { untrusted.WithoutArchiveRatio() }
