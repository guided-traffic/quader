// Package stored reads a stored document for the data ports.
package stored

import (
	"context"
	"io"
)

type blobs interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// Row is the blob the row of a stored document names.
type Row struct{ digest [32]byte }

// Read opens the blob.
func (r Row) Read(ctx context.Context, b blobs) (io.ReadCloser, error) {
	return b.Open(ctx, r.digest, 1)
}

// Digest opens nothing.
func (r Row) Digest() [32]byte { return r.digest }
