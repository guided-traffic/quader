package conan

import (
	"context"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/stored"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// What a remote reads and writes beyond the rows of a local (formats/conan.md R-CONAN-017, R-CONAN-018): the upstream's documents it
// stores, which give a revision its time, the manifest its files are held to, the files of a version, and the purge of its cache after a
// restore that left the remote caches out. A remote's rows are those of conan_revisions and conan_files that an upload writes, written by
// the fill of a file.

// BlobReader reads a stored blob whole, verified against its digest.
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// StoredDocument implements the port.
func (s *Store) StoredDocument(ctx context.Context, repoID int64, path string, limit int64) (doc []byte, sum [32]byte, found bool, err error) {
	return s.documentRow(ctx, nil, repoID, path).Read(ctx, s.o.Blobs, limit)
}

// DocumentDigest implements the port.
func (s *Store) DocumentDigest(ctx context.Context, tx meta.Tx, repoID int64, path string) ([32]byte, error) {
	return s.documentRow(ctx, tx, repoID, path).Digest()
}

// HoldDocumentDigest implements the port.
func (s *Store) HoldDocumentDigest(ctx context.Context, tx meta.Tx, repoID int64, path string) ([32]byte, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return [32]byte{}, err
	}
	sum, err := qs.ConanHoldRemoteDocument(ctx, q.ConanHoldRemoteDocumentParams{RepoID: repoID, Path: path})
	return stored.RowOf(sum, 0, err).Digest()
}

func (s *Store) documentRow(ctx context.Context, tx meta.Tx, repoID int64, path string) stored.Row {
	var r q.ConanStoredDocumentRow
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		r, err = qs.ConanStoredDocument(ctx, q.ConanStoredDocumentParams{RepoID: repoID, Path: path})
		return err
	})
	return stored.RowOf(r.BlobSha256, r.Size, err)
}

// StoredMetadata implements the port.
func (s *Store) StoredMetadata(ctx context.Context, tx meta.Tx, repoID int64, folder string) (paths []string, err error) {
	err = s.run(ctx, tx, func(qs *q.Queries) (err error) {
		// "0" is the character after "/": every path below the folder.
		paths, err = qs.ConanStoredMetadata(ctx, q.ConanStoredMetadataParams{RepoID: repoID, Lo: folder + "/", Hi: folder + "0"})
		return err
	})
	return paths, err
}

// StoredFile implements the port.
func (s *Store) StoredFile(ctx context.Context, repoID int64, path string, limit int64) (data []byte, sum [32]byte, found bool, err error) {
	return s.fileRow(ctx, nil, repoID, path).Read(ctx, s.o.Blobs, limit)
}

// FileDigest implements the port.
func (s *Store) FileDigest(ctx context.Context, tx meta.Tx, repoID int64, path string) ([32]byte, error) {
	return s.fileRow(ctx, tx, repoID, path).Digest()
}

func (s *Store) fileRow(ctx context.Context, tx meta.Tx, repoID int64, path string) stored.Row {
	var r q.ConanStoredFileRow
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		r, err = qs.ConanStoredFile(ctx, q.ConanStoredFileParams{RepoID: repoID, Path: path})
		return err
	})
	return stored.RowOf(r.BlobSha256, r.Size, err)
}

// VersionFiles implements the port.
func (s *Store) VersionFiles(ctx context.Context, tx meta.Tx, repoID int64, name, version string) ([]rows.File, error) {
	var out []rows.File
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.ConanVersionFiles(ctx, q.ConanVersionFilesParams{RepoID: repoID, Name: name, Version: version})
		out = make([]rows.File, 0, len(rs))
		for _, r := range rs {
			f := rows.File{ItemID: r.ItemID, Path: r.Path, Stored: r.Stored, Size: r.Size}
			if copy(f.SHA256[:], r.BlobSha256) != len(f.SHA256) {
				return errs.E(errs.Internal, errs.CodeInternal, "conan: a stored file has no SHA-256")
			}
			out = append(out, f)
		}
		return err
	})
	return out, err
}

// UpstreamRevisions implements the port: the listed revisions of the key's level lose their mark, and with gone the others get one.
func (s *Store) UpstreamRevisions(ctx context.Context, tx meta.Tx, k rows.Key, listed []string, gone bool) error {
	if listed == nil {
		listed = []string{}
	}
	return s.run(ctx, tx, func(qs *q.Queries) error {
		if len(listed) > 0 {
			if _, err := qs.ConanUpstreamClear(ctx, q.ConanUpstreamClearParams{
				RepoID: k.RepoID, Name: k.Name, Version: k.Version, PackageID: k.PackageID, Rrev: k.RRev, Listed: listed,
			}); err != nil {
				return err
			}
		}
		if !gone {
			return nil
		}
		_, err := qs.ConanUpstreamMark(ctx, q.ConanUpstreamMarkParams{
			RepoID: k.RepoID, Name: k.Name, Version: k.Version, PackageID: k.PackageID, Rrev: k.RRev, Prev: k.PRev, Listed: listed,
		})
		return err
	})
}

// EraseFunc empties one remote repository's cached items through the storage delete path (R-STOR-018, the trash can bypassed), so the
// format's storage hook removes its versions and packages.rev_seq grows. It is idempotent.
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

// PurgeRemoteCaches empties the cache of every Conan remote repository after a restore from a backup that left the remote caches out
// (R-BAK-008, formats/conan.md R-CONAN-017): per repository the cached files through erase, then its cache entries (the upstream's
// documents among them) and the rows of its revisions, so that the first request reads the upstream as on an empty remote. It leaves local
// repositories alone. A resumed restore runs it again; every step finds what is left.
func PurgeRemoteCaches(ctx context.Context, db meta.Runner, erase EraseFunc) error {
	type remote struct {
		id   int64
		name qname.Repo
	}
	var repos []remote
	err := db.InTx(ctx, func(tx meta.Tx) error {
		repos = repos[:0]
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.BackupRemoteRepositories(ctx, "conan")
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("conan remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "conan"); err != nil {
			return fmt.Errorf("conan remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.BackupDeleteCacheEntries(ctx, r.id); err != nil {
				return err
			}
			_, err = qs.BackupConanDeleteRemoteRevisions(ctx, r.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("conan remote caches: drop the rows of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
