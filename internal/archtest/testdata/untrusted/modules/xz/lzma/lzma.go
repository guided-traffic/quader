// Package lzma stands in for the xz module's LZMA decoder.
package lzma

import "io"

// Reader2Config opens a reader.
type Reader2Config struct{ DictCap int }

// NewReader2 opens a chunk sequence.
func (c Reader2Config) NewReader2(r io.Reader) (io.Reader, error) { return r, nil }
