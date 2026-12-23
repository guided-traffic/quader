// Package backup opens a decoder in a file the test allows.
package backup

import (
	"io"

	"example.test/fix/modules/zstd"
)

// List opens the list of a backup.
func List(r io.Reader) (io.Reader, error) { return zstd.NewReader(r) }
