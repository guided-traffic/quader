package pub

import (
	"context"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/formats/pub/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// What a remote reads and writes beyond the rows of a local (formats/pub.md R-PUB-014 to R-PUB-016): the upstream's listing it stores,
// which an archive's fill reads its version's time and retraction from, what a listing says of the package and the versions the remote
// holds, mirrored into their rows, and the purge of its cache after a restore that left the remote caches out. A remote's rows are those
// of pub_packages and pub_versions that a local's publish writes, written by the fill of an archive.

// BlobReader reads a stored blob whole, verified against its digest.
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// StoredListing implements the port: the listing a remote stores at path, read in tx and whole from the blob store, verified against its
// digest; none when it is not stored or larger than limit.
func (s *Store) StoredListing(ctx context.Context, tx meta.Tx, repoID int64, path string, limit int64) ([]byte, bool, error) {
	if s.o.Blobs == nil {
		return nil, false, nil
	}
	var r q.PubRemoteListingRow
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		r, err = qs.PubRemoteListing(ctx, q.PubRemoteListingParams{RepoID: repoID, Path: path})
		return err
	})
	switch {
	case postgres.IsNoRows(err):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case r.Size > limit || len(r.BlobSha256) != 32:
		return nil, false, nil
	}
	rc, err := s.o.Blobs.Open(ctx, [32]byte(r.BlobSha256), r.Size)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = rc.Close() }()
	doc, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, false, err
	}
	return doc, int64(len(doc)) <= limit, nil
}

// MirrorListing implements the port: the listing's discontinuation onto the package's row in the spelling name, and its retraction onto
// the live rows of the versions it names. Rows that already say it are left alone.
func (s *Store) MirrorListing(ctx context.Context, tx meta.Tx, repoID int64, fold, name string, l rows.Listed) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		replacedBy := ""
		if l.Discontinued {
			replacedBy = l.ReplacedBy
		}
		err := qs.PubMirrorDiscontinued(ctx, q.PubMirrorDiscontinuedParams{
			RepoID: repoID, NameFold: fold, Name: name, Discontinued: l.Discontinued, ReplacedBy: replacedBy,
		})
		if err != nil || len(l.Versions) == 0 {
			return err
		}
		return qs.PubMirrorRetracted(ctx, q.PubMirrorRetractedParams{
			RepoID: repoID, NameFold: fold, Name: name, Listed: l.Versions, Retracted: textArray(l.Retracted),
		})
	})
}

// textArray is a list a text[] parameter binds as an empty array, never as NULL, which ANY would compare to unknown.
func textArray(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// EraseFunc empties one remote repository's cached items through the storage delete path (R-STOR-018, the trash can bypassed), so the
// format's storage hook updates its rows and packages.rev_seq grows. It is idempotent.
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

// PurgeRemoteCaches empties the cache of every pub remote repository after a restore from a backup that left the remote caches out
// (R-BAK-008, formats/pub.md R-PUB-015): per repository the cached archives through erase, then its cache entries (the stored listings
// among them) and its packages' and versions' rows, whose tombstones the erase left, so that the first request reads the upstream as on
// an empty remote. It leaves local and virtual repositories alone. A resumed restore runs it again; every step finds what is left.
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
		rs, err := qs.BackupRemoteRepositories(ctx, "pub")
		if err != nil {
			return err
		}
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("pub remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "pub"); err != nil {
			return fmt.Errorf("pub remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.BackupDeleteCacheEntries(ctx, r.id); err != nil {
				return err
			}
			_, err = qs.BackupPubDeleteRemotePackages(ctx, r.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("pub remote caches: drop the rows of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
