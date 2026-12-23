// Package indextest is a test double and not checked.
package indextest

import (
	"io"

	"example.test/fix/modules/xz"
)

// Open opens what a test wrote.
func Open(r io.Reader) (io.Reader, error) { return xz.NewReader(r) }
