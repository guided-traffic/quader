package app

import (
	"github.com/guided-traffic/quader/internal/blob"
	conandata "github.com/guided-traffic/quader/internal/formatdata/conan"
)

// conanBlobs is the blob reader of the Conan data port: the upstream's documents a remote stores, which give a revision its time, and the
// manifest each of its files is held to, whole and verified against the digest (formats/conan.md R-CONAN-018).
func conanBlobs(s *blob.Store) conandata.BlobReader {
	if s == nil {
		return nil
	}
	return npmBlobReader{s}
}
