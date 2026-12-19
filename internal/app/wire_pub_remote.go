package app

import (
	"github.com/guided-traffic/quader/internal/blob"
	pubdata "github.com/guided-traffic/quader/internal/formatdata/pub"
)

// pubBlobs is the blob reader of the pub data port: the upstream's listing a remote stores, which an archive's fill reads its version's
// time and retraction from, whole and verified against the digest (formats/pub.md R-PUB-015).
func pubBlobs(s *blob.Store) pubdata.BlobReader {
	if s == nil {
		return nil
	}
	return npmBlobReader{s}
}
