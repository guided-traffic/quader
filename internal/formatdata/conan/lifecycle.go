package conan

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// What a removal, a restore and a copy read and write of a reference (R-CONAN-015).

// FilesBelow implements the port.
func (s *Store) FilesBelow(ctx context.Context, tx meta.Tx, k rows.Key) ([]rows.FileBelow, error) {
	var out []rows.FileBelow
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.ConanFilesBelow(ctx, q.ConanFilesBelowParams{
			RepoID: k.RepoID, Name: k.Name, Version: k.Version, Rrev: k.RRev, PackageID: k.PackageID, Prev: k.PRev,
		})
		out = make([]rows.FileBelow, 0, len(rs))
		for _, r := range rs {
			out = append(out, rows.FileBelow{Stored: r.Stored, Complete: r.Complete})
		}
		return err
	})
	return out, err
}

// HeldRevisions implements the port.
func (s *Store) HeldRevisions(ctx context.Context, tx meta.Tx, repoID int64, ref rows.Reference) ([]rows.HeldRevision, error) {
	var out []rows.HeldRevision
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.ConanHeldFiles(ctx, q.ConanHeldFilesParams{Manifest: manifest.FileName, Unchecked: rows.PropUnchecked, RepoID: repoID, Name: ref.Name, Version: ref.Version})
		out = nil
		for _, r := range rs {
			if len(out) == 0 || out[len(out)-1].ID != r.ID {
				out = append(out, rows.HeldRevision{
					ID: r.ID, RevisedAt: r.RevisedAt.Time.UTC(),
					Key: rows.Key{RepoID: repoID, Name: ref.Name, Version: ref.Version, RRev: r.Rrev, PackageID: r.PackageID, PRev: r.Prev},
				})
			}
			f := rows.File{ItemID: r.ItemID, Path: r.Path, Stored: r.Stored, Size: r.Size}
			if copy(f.SHA256[:], r.BlobSha256) != len(f.SHA256) {
				return errs.E(errs.Internal, errs.CodeInternal, "conan: a stored file has no SHA-256")
			}
			held := &out[len(out)-1]
			held.Files = append(held.Files, f)
			if r.Unchecked {
				held.Unchecked = r.Stored
			}
		}
		return err
	})
	return out, err
}

// CompleteCopy implements the port.
func (s *Store) CompleteCopy(ctx context.Context, tx meta.Tx, revisionID, sourceID int64, at time.Time) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.ConanCompleteCopy(ctx, q.ConanCompleteCopyParams{ID: revisionID, SourceID: sourceID, RevisedUs: at.UnixMicro()})
	})
}

// DropEmptied implements the port. The rows are locked first: a statement that waited for an upload's row would judge the revision by the
// files it saw before the wait, and take the row away under the file the upload recorded.
func (s *Store) DropEmptied(ctx context.Context, tx meta.Tx, repoID int64, ref rows.Reference) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		if err := qs.ConanLockRevisions(ctx, q.ConanLockRevisionsParams{RepoID: repoID, Name: ref.Name, Version: ref.Version}); err != nil {
			return err
		}
		return qs.ConanDropEmptied(ctx, q.ConanDropEmptiedParams{RepoID: repoID, Name: ref.Name, Version: ref.Version})
	})
}

// Adopt implements the port.
func (s *Store) Adopt(ctx context.Context, tx meta.Tx, repoID int64, ref rows.Reference, versionID int64) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.ConanAdoptTrashed(ctx, q.ConanAdoptTrashedParams{VersionID: versionID, RepoID: repoID, Name: ref.Name, Version: ref.Version})
	})
}

// EmptiedVersions implements the port.
func (s *Store) EmptiedVersions(ctx context.Context, tx meta.Tx, repoID int64, ref rows.Reference) ([]int64, error) {
	var out []int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		out, err = qs.ConanEmptiedVersions(ctx, q.ConanEmptiedVersionsParams{RepoID: repoID, Name: ref.Name, Version: ref.Version})
		return err
	})
	return out, err
}
