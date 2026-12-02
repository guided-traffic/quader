package oci

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The statements of the sweep of unreferenced blobs (R-OCI-019).

// UnreferencedBlobs lists up to limit blob items of the repository that no manifest of their image name references and that are
// older than before, in path order (R-OCI-019). A blob that an unfinished upload session of the name holds the digest of is not
// listed.
func (s *Store) UnreferencedBlobs(ctx context.Context, repoID int64, before time.Time, limit int) ([]rows.Blob, error) {
	return s.UnreferencedBlobsAfter(ctx, repoID, before, "", limit)
}

// UnreferencedBlobsAfter is [Store.UnreferencedBlobs] after a cursor item path: the sweep pages with it, so that a candidate it
// leaves in place (a blob a manifest took in the meantime) is not read again.
func (s *Store) UnreferencedBlobsAfter(ctx context.Context, repoID int64, before time.Time, afterPath string, limit int) ([]rows.Blob, error) {
	if limit <= 0 {
		return nil, nil
	}
	var out []rows.Blob
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.OCIUnreferencedBlobs(ctx, q.OCIUnreferencedBlobsParams{
			RepoID: repoID, AfterPath: afterPath, Before: stamp(before), MaxRows: int32(limit), //nolint:gosec // bounded by the caller
		})
		if err != nil {
			return err
		}
		out = make([]rows.Blob, 0, len(rs))
		for _, r := range rs {
			d, ok := digestOf(r.Digest)
			if !ok {
				continue
			}
			out = append(out, rows.Blob{RepoID: repoID, Name: r.Name, Digest: d, Path: r.Path, Since: r.CreatedAt.Time})
		}
		return nil
	})
	return out, err
}

// StillUnreferenced is the sweep's re-check in the transaction that removes a blob item, after it locked the image name's package:
// no manifest of the name references the digest, the item is the one the scan saw and an unfinished upload session does not hold it.
func (s *Store) StillUnreferenced(ctx context.Context, tx meta.Tx, b rows.Blob, before time.Time) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	return qs.OCIBlobStillUnreferenced(ctx, q.OCIBlobStillUnreferencedParams{
		RepoID: b.RepoID, Name: b.Name, Digest: b.Digest[:], Path: b.Path, Before: stamp(before),
	})
}
