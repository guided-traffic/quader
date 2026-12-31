package vsix

import (
	"context"
	"io"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Directories keeps the zip directories of stored .vsix files on a replica, bounded in bytes, by the SHA-256 of the file (R-VSX-008,
// Q-VSX-16920). A file of a digest never changes, so a directory it keeps is never out of date.
type Directories interface {
	// Directory returns the directory kept of the file; found is false for none.
	Directory(sha256 []byte) (d *untrusted.ZipDirectory, found bool)
	// KeepDirectory keeps the directory of the file, in the place of those not read for longest.
	KeepDirectory(sha256 []byte, d *untrusted.ZipDirectory)
}

// OpenStored opens the stored .vsix of that digest in ra, size bytes long, within l: from the directory kept of it, else by reading and
// checking its directory (untrusted.NewZip), which is kept then. Its refusals are untrusted's;
// the caller closes the reader.
func OpenStored(ctx context.Context, ra io.ReaderAt, size int64, sha256 []byte, l untrusted.Limits, kept Directories) (*untrusted.ZipReader, error) {
	if d, ok := kept.Directory(sha256); ok {
		return d.Open(ctx, ra), nil
	}
	z, err := untrusted.NewZip(ctx, ra, size, l)
	if err != nil {
		return nil, err
	}
	kept.KeepDirectory(sha256, z.Directory())
	return z, nil
}
