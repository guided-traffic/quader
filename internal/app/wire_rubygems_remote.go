package app

import (
	"github.com/guided-traffic/quader/internal/blob"
	rubygemsdata "github.com/guided-traffic/quader/internal/formatdata/rubygems"
)

// rubygemsBlobs is the blob reader of the RubyGems data port: the upstream's info file a remote stores, which a .gem's fill reads the
// file's line from, whole and verified against the digest (formats/rubygems.md R-GEMS-017).
func rubygemsBlobs(s *blob.Store) rubygemsdata.BlobReader {
	if s == nil {
		return nil
	}
	return npmBlobReader{s}
}
