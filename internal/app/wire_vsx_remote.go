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

// vsxRanges gives the VS Code extension package view its ranged reads over a stored .vsix (formats/vsx.md R-VSX-025): the readme and the
// icon of a version are members of its .vsix, and the central directory, the manifest and that member are all that is read. A nil store
// gives none, and the view then has no readme.
func vsxRanges(s *blob.Store) vsxdata.BlobRanges {
	if s == nil {
		return nil
	}
	return blobRanges{s}
}
