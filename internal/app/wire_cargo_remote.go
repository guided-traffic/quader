package app

import (
	"github.com/guided-traffic/quader/internal/blob"
	cargodata "github.com/guided-traffic/quader/internal/formatdata/cargo"
)

// cargoBlobs is the blob reader of the Cargo data port: the upstream's index file a remote stores, which a .crate's address and its
// fill read the version's line from, whole and verified against the digest (formats/cargo.md R-CARGO-015).
func cargoBlobs(s *blob.Store) cargodata.BlobReader {
	if s == nil {
		return nil
	}
	return npmBlobReader{s}
}
