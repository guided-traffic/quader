package index

import (
	"io"

	"example.test/fix/modules/xz"
)

// Write compresses, which declares a window and allocates none a stream names.
func Write(w io.Writer) (io.Writer, error) { return xz.NewWriter(w) }
