package app

import (
	"github.com/guided-traffic/quader/internal/blob"
	vsxdata "github.com/guided-traffic/quader/internal/formatdata/vsx"
)

// vsxBlobs is the blob reader of the VS Code extension data port: the .sigzip and the key a remote stored, which the fill of a .vsix checks
// its signature with, whole and verified against the digest (formats/vsx.md R-VSX-015).
func vsxBlobs(s *blob.Store) vsxdata.BlobReader {
	if s == nil {
		return nil
	}
	return npmBlobReader{s}
}
