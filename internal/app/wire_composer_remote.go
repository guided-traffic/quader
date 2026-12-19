package app

import (
	"github.com/guided-traffic/quader/internal/blob"
	composerdata "github.com/guided-traffic/quader/internal/formatdata/composer"
)

// composerBlobs is the blob reader of the Composer data port: the upstream's document a remote stores, which an archive's version and its
// fill read the entry from, whole and verified against the digest (formats/composer.md R-COMPOSER-014).
func composerBlobs(s *blob.Store) composerdata.BlobReader {
	if s == nil {
		return nil
	}
	return npmBlobReader{s}
}
