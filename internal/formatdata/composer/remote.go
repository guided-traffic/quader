package composer

import (
	"context"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/formatdata/stored"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// What a remote reads and writes beyond the rows of a local (formats/composer.md R-COMPOSER-012, R-COMPOSER-014, R-COMPOSER-016): the
// upstream's documents it stores, which an archive's version and its fill read the entry from, the row of a version it stored with the
// entry as it came, the abandoned marks its documents state, and the purge of its cache after a restore that left the remote caches out.

// BlobReader reads a stored blob whole, verified against its digest.
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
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
	sum, err := qs.ComposerHoldRemoteDocument(ctx, q.ComposerHoldRemoteDocumentParams{RepoID: repoID, Path: path})
	return stored.RowOf(sum, 0, err).Digest()
}

func (s *Store) documentRow(ctx context.Context, repoID int64, path string) stored.Row {
	var r q.ComposerStoredDocumentRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		r, err = qs.ComposerStoredDocument(ctx, q.ComposerStoredDocumentParams{RepoID: repoID, Path: path})
		return err
	})
	return stored.RowOf(r.BlobSha256, r.Size, err)
}

// PutRemoteVersion implements the port.
func (s *Store) PutRemoteVersion(ctx context.Context, tx meta.Tx, v rows.Version) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	var published int64 // none: the time it is stored
	if !v.PublishedAt.IsZero() {
		published = v.PublishedAt.Unix()
	}
	return qs.ComposerPutRemoteVersion(ctx, q.ComposerPutRemoteVersionParams{
		RepoID: v.RepoID, Name: v.Name, VersionNormalized: v.Normalized, Version: v.Version, SortKey: v.SortKey, Sha1: v.SHA1[:],
		Sha256: v.SHA256[:], Entry: v.Entry, Readme: readmeText(v.Readme), ReadmeFile: v.Readme.File, PublishedUnix: published,
	})
}

// SetRemoteReadme implements the port.
func (s *Store) SetRemoteReadme(ctx context.Context, tx meta.Tx, repoID int64, name, normalized string, sha256 [32]byte, r rows.Readme) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return qs.ComposerSetRemoteReadme(ctx, q.ComposerSetRemoteReadmeParams{
		RepoID: repoID, Name: name, VersionNormalized: normalized, Sha256: sha256[:], Readme: readmeText(r), ReadmeFile: r.File,
	})
}

// VersionsBySHA256 implements the port.
func (s *Store) VersionsBySHA256(ctx context.Context, tx meta.Tx, repoID int64, name string, sha256 [32]byte) ([]rows.Named, error) {
	var found []q.ComposerVersionsBySHA256Row
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		found, err = qs.ComposerVersionsBySHA256(ctx, q.ComposerVersionsBySHA256Params{RepoID: repoID, Name: name, Sha256: sha256[:]})
		return err
	})
	out := make([]rows.Named, len(found))
	for i, r := range found {
		out[i] = rows.Named{Normalized: r.VersionNormalized, Version: r.Version}
	}
	return out, err
}

// MirrorAbandoned implements the port: the mark as the upstream states it, no event.
func (s *Store) MirrorAbandoned(ctx context.Context, tx meta.Tx, repoID int64, name string, a *rows.Abandoned) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	var n int64
	if a == nil {
		n, err = qs.ComposerClearAbandoned(ctx, q.ComposerClearAbandonedParams{RepoID: repoID, Name: name})
	} else {
		n, err = qs.ComposerSetAbandoned(ctx, q.ComposerSetAbandonedParams{RepoID: repoID, Name: name, Replacement: a.Replacement})
	}
	return n > 0, err
}

// EraseFunc empties one remote repository's cached items through the storage delete path (R-STOR-018, the trash can bypassed), so the
// format's storage hook updates its rows and packages.rev_seq grows. It is idempotent.
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

// PurgeRemoteCaches empties the cache of every Composer remote repository after a restore from a backup that left the remote caches out
// (R-BAK-008, formats/composer.md R-COMPOSER-014): per repository the cached archives through erase, then its cache entries (the stored
// documents and packages.json among them), its composer_versions rows, whose tombstones the erase left, and the abandoned marks its
// documents mirrored, so that the first request reads the upstream as on an empty remote. It leaves local and virtual repositories alone.
// A resumed restore runs it again; every step finds what is left.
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
		rs, err := qs.BackupRemoteRepositories(ctx, "composer")
		if err != nil {
			return err
		}
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("composer remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "composer"); err != nil {
			return fmt.Errorf("composer remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.BackupDeleteCacheEntries(ctx, r.id); err != nil {
				return err
			}
			if _, err := qs.BackupComposerDeleteRemoteVersions(ctx, r.id); err != nil {
				return err
			}
			_, err = qs.BackupComposerDeleteRemoteAbandoned(ctx, r.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("composer remote caches: drop the rows of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
