// Package zstd stands in for the Zstandard module.
package zstd

import "io"

// NewReader opens a stream.
func NewReader(r io.Reader) (io.Reader, error) { return r, nil }
