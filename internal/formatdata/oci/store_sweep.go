package oci

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/layersweep"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

var _ layersweep.Source = (*Store)(nil)

// UnnamedLayers implements [layersweep.Source]: the blob items of the repository that no manifest of their image name references and that
// are older than before (R-OCI-019). A blob that an unfinished upload session of the name holds the digest of is not listed.
func (s *Store) UnnamedLayers(ctx context.Context, repoID int64, before time.Time, after string, limit int) ([]layersweep.Layer, error) {
	var out []layersweep.Layer
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.OCIUnreferencedBlobs(ctx, q.OCIUnreferencedBlobsParams{
			RepoID: repoID, AfterPath: after, Before: stamp(before), MaxRows: int32(limit), //nolint:gosec // bounded by the caller
		})
		if err != nil {
			return err
		}
		out = make([]layersweep.Layer, 0, len(rs))
		for _, r := range rs {
			if d, ok := digestOf(r.Digest); ok {
				out = append(out, layersweep.Layer{Name: r.Name, Digest: d, Path: r.Path})
			}
		}
		return nil
	})
	return out, err
}

// Unrecorded implements [layersweep.Source].
func (s *Store) Unrecorded(ctx context.Context, tx meta.Tx, repoID int64, name string, trash bool) (out []layersweep.Manifest, err error) {
	err = s.read(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.OCIUnrecordedManifests(ctx, q.OCIUnrecordedManifestsParams{RepoID: repoID, Name: name, Trash: trash})
		out = make([]layersweep.Manifest, len(rs))
		for i, r := range rs {
			out[i] = layersweep.Manifest(r)
		}
		return err
	})
	return out, err
}

// StillUnnamed implements [layersweep.Source]: no manifest of the name references the digest, the item is the one the scan saw and an
// unfinished upload session does not hold it.
func (s *Store) StillUnnamed(ctx context.Context, tx meta.Tx, repoID int64, l layersweep.Layer, before time.Time) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	return qs.OCIBlobStillUnreferenced(ctx, q.OCIBlobStillUnreferencedParams{
		RepoID: repoID, Name: l.Name, Digest: l.Digest[:], Path: l.Path, Before: stamp(before),
	})
}
