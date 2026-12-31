package rubygems

import (
	"context"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/formatdata/stored"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// What a remote reads beyond the rows of a local (formats/rubygems.md R-GEMS-015 to R-GEMS-017): the upstream's info file it stores,
// which a .gem's fill reads the file's line from, and the purge of its cache after a restore that left the remote caches out.

// BlobReader reads a stored blob: whole, verified against its digest, or a range of it, which no digest verifies (R-STOR-013).
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
	OpenRange(ctx context.Context, sha256 [32]byte, size, off, n int64) (io.ReadCloser, error)
}

// StoredDocument implements the port: the document a remote stores at path, read whole from the blob store, outside every transaction, and
// verified against its digest; none when it is not stored or larger than limit.
func (s *Store) StoredDocument(ctx context.Context, repoID int64, path string, limit int64) (doc []byte, sum [32]byte, found bool, err error) {
	return s.documentRow(ctx, repoID, path).Read(ctx, s.o.Blobs, limit)
}

// HoldDocumentDigest implements the port.
func (s *Store) HoldDocumentDigest(ctx context.Context, tx meta.Tx, repoID int64, path string) ([32]byte, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return [32]byte{}, err
	}
	sum, err := qs.RubyGemsHoldRemoteDocument(ctx, q.RubyGemsHoldRemoteDocumentParams{RepoID: repoID, Path: path})
	return stored.RowOf(sum, 0, err).Digest()
}

func (s *Store) documentRow(ctx context.Context, repoID int64, path string) stored.Row {
	var r q.RubyGemsStoredDocumentRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		r, err = qs.RubyGemsStoredDocument(ctx, q.RubyGemsStoredDocumentParams{RepoID: repoID, Path: path})
		return err
	})
	return stored.RowOf(r.BlobSha256, r.Size, err)
}

// EraseFunc empties one remote repository's cached items through the storage delete path (R-STOR-018, the trash can bypassed), so the
// format's storage hook updates its rows and packages.rev_seq grows. It is idempotent.
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

// PurgeRemoteCaches empties the cache of every RubyGems remote repository after a restore from a backup that left the remote caches out
// (R-BAK-008, formats/rubygems.md R-GEMS-015): per repository the cached files through erase, then its cache entries (the stored
// documents among them) and its gems' and files' rows, whose tombstones the erase left, so that the first request reads the upstream as
// on an empty remote. It leaves local and virtual repositories alone. A resumed restore runs it again; every step finds what is left.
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
		rs, err := qs.BackupRemoteRepositories(ctx, "rubygems")
		if err != nil {
			return err
		}
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("rubygems remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "rubygems"); err != nil {
			return fmt.Errorf("rubygems remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.BackupDeleteCacheEntries(ctx, r.id); err != nil {
				return err
			}
			_, err = qs.BackupRubyGemsDeleteRemoteGems(ctx, r.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("rubygems remote caches: drop the rows of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
