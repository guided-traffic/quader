// Package untrusted is where the decoders are opened.
package untrusted

import (
	"io"

	"example.test/fix/modules/xz"
)

// XZ opens an xz stream.
func XZ(r io.Reader) (io.Reader, error) { return xz.NewReader(r) }

// WithoutArchiveRatio leaves the ratio of the archive out of a walk.
func WithoutArchiveRatio() {}
