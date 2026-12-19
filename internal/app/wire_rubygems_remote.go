package app

import (
	"context"
	"io"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	rubygemsdata "github.com/guided-traffic/quader/internal/formatdata/rubygems"
)

// rubygemsBlobs is the blob reader of the RubyGems data port (formats/rubygems.md R-GEMS-017, R-GEMS-020): the upstream's info file a
// remote stores, which a .gem's fill reads the file's line from, whole and verified against the digest; a build's files and a remote
// member's stored versions, whole or by a range, which a client's Range asks and a build reads the tail of.
func rubygemsBlobs(s *blob.Store) rubygemsdata.BlobReader {
	if s == nil {
		return nil
	}
	return rubygemsBlobReader{s}
}

type rubygemsBlobReader struct{ s *blob.Store }

func (b rubygemsBlobReader) Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error) {
	return b.s.Open(ctx, blob.Digest(sha256), size, blob.OpenOptions{})
}

func (b rubygemsBlobReader) OpenRange(ctx context.Context, sha256 [32]byte, size, off, n int64) (io.ReadCloser, error) {
	return b.s.Open(ctx, blob.Digest(sha256), size, blob.OpenOptions{Range: &object.ByteRange{Offset: off, Length: n}})
}
