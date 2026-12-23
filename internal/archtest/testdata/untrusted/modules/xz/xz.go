// Package xz stands in for the xz module.
package xz

import "io"

// ReaderConfig opens a reader.
type ReaderConfig struct{ DictCap int }

// NewReader opens a stream.
func (c ReaderConfig) NewReader(r io.Reader) (io.Reader, error) { return r, nil }

// NewReader opens a stream.
func NewReader(r io.Reader) (io.Reader, error) { return r, nil }

// NewWriter writes a stream.
func NewWriter(w io.Writer) (io.Writer, error) { return w, nil }
