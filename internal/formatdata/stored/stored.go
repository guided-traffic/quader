// Package stored reads a document a remote repository stores for the data ports of the formats: whole from the blob store, outside every
// transaction, and in a transaction its digest alone, from its row (architecture.md R-ARCH-019, Q-ARCH-150040).
package stored

import (
	"context"
	"io"

	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// BlobReader reads a stored blob whole, verified against its digest.
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// Row is the blob the row of a stored document names, the zero Row for a document that is not stored.
type Row struct {
	digest [32]byte
	size   int64
	err    error
}

// RowOf is the Row of what a statement for one document answered.
func RowOf(sha256 []byte, size int64, err error) Row {
	switch {
	case postgres.IsNoRows(err):
		return Row{}
	case err != nil:
		return Row{err: err}
	case len(sha256) != 32:
		return Row{}
	}
	return Row{digest: [32]byte(sha256), size: size}
}

// Digest is the digest of the stored document, zero for none.
func (r Row) Digest() ([32]byte, error) { return r.digest, r.err }

// Read reads the document from blobs. found is false for a document that is not stored and for one larger than limit; sum is what Digest
// answers either way, also beside an error of the read.
func (r Row) Read(ctx context.Context, blobs BlobReader, limit int64) (doc []byte, sum [32]byte, found bool, err error) {
	if r.err != nil || r.digest == [32]byte{} || r.size > limit || blobs == nil {
		return nil, r.digest, false, r.err
	}
	rc, err := blobs.Open(ctx, r.digest, r.size)
	if err != nil {
		return nil, r.digest, false, err
	}
	defer func() { _ = rc.Close() }()
	doc, err = io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, r.digest, false, err
	}
	return doc, r.digest, int64(len(doc)) <= limit, nil
}
