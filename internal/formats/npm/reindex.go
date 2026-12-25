package npm

import (
	"context"
	"io"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/npm/tarball"
)

// StoredTarballs is the reader of a stored tarball for the reindex of a local repository (formats/npm.md R-NPM-035) and for the
// description of a remote's cached versions (R-NPM-050): the streaming
// pass of a publish (R-NPM-007 step 3) with the publish limits of the replica's configuration, so what a fix of the reader or a change
// of the limits makes of a tarball is what the reindex writes. A tarball the pass refuses answers the *errs.Error of the refusal; an
// error of r or the context is returned wrapped. The composition root gives it to the data port's jobs.
func StoredTarballs(cfg config.NPMPublish) func(ctx context.Context, r io.Reader) (*tarball.Result, error) {
	lim := tarball.Limits{
		MaxCompressedBytes: int64(cfg.MaxTarballSize), MaxUnpackedBytes: int64(cfg.MaxUnpackedSize), MaxEntries: cfg.MaxTarEntries,
	}
	return func(ctx context.Context, r io.Reader) (*tarball.Result, error) { return tarball.Validate(ctx, r, lim) }
}
