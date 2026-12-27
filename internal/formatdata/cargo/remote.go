package cargo

import (
	"context"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// What a remote reads and writes beyond the rows of a local (formats/cargo.md R-CARGO-015, R-CARGO-016): the upstream's index file it
// stores, which a .crate's address and its fill read the version's line from, the upstream's later lines of the versions it holds, and
// the purge of its cache after a restore that left the remote caches out.

// BlobReader reads a stored blob whole, verified against its digest.
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// StoredIndex implements the port: the index file a remote stores at path, read in tx and whole from the blob store, verified against its
// digest; none when it is not stored or larger than limit.
func (s *Store) StoredIndex(ctx context.Context, tx meta.Tx, repoID int64, path string, limit int64) ([]byte, bool, error) {
	if s.o.Blobs == nil {
		return nil, false, nil
	}
	var r q.CargoRemoteIndexRow
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		r, err = qs.CargoRemoteIndex(ctx, q.CargoRemoteIndexParams{RepoID: repoID, Path: path})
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
	var sum [32]byte
	copy(sum[:], r.BlobSha256)
	rc, err := s.o.Blobs.Open(ctx, sum, r.Size)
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

// SetRemoteLines implements the port.
func (s *Store) SetRemoteLines(ctx context.Context, tx meta.Tx, repoID int64, canonical string, lines []rows.RemoteLine) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	changed := false
	for _, l := range lines {
		n, err := qs.CargoSetRemoteLine(ctx, q.CargoSetRemoteLineParams{
			Line: l.Line, Yanked: l.Yanked, RepoID: repoID, NameCanon: canonical, VersionCanon: l.VersionCanon,
		})
		if err != nil {
			return false, err
		}
		changed = changed || n > 0
	}
	return changed, nil
}

// SetRemoteFacts implements the port; the facts are cleaned as versionRow cleans them.
func (s *Store) SetRemoteFacts(ctx context.Context, tx meta.Tx, repoID int64, canonical, versionCanon string, facts []byte, readme rows.Readme) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	p := versionRow(rows.Version{Facts: facts, Readme: readme})
	return qs.CargoSetRemoteFacts(ctx, q.CargoSetRemoteFactsParams{
		Facts: p.Facts, Readme: p.Readme, ReadmeCut: p.ReadmeCut, RepoID: repoID, NameCanon: canonical, VersionCanon: versionCanon,
	})
}

// EraseFunc empties one remote repository's cached items through the storage delete path (R-STOR-018, the trash can bypassed), so the
// format's storage hook updates its rows and packages.rev_seq grows. It is idempotent.
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

// PurgeRemoteCaches empties the cache of every Cargo remote repository after a restore from a backup that left the remote caches out
// (R-BAK-008, formats/cargo.md R-CARGO-015): per repository the cached .crate files through erase, then its cache entries (the stored
// index files and config.json among them) and the repository's cargo_versions rows, whose tombstones the erase left, so that the first
// request reads the upstream as on an empty remote. It leaves local and virtual repositories alone. A resumed restore runs it again;
// every step finds what is left.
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
		rs, err := qs.BackupRemoteRepositories(ctx, "cargo")
		if err != nil {
			return err
		}
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("cargo remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "cargo"); err != nil {
			return fmt.Errorf("cargo remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.BackupDeleteCacheEntries(ctx, r.id); err != nil {
				return err
			}
			_, err = qs.BackupCargoDeleteRemoteVersions(ctx, r.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("cargo remote caches: drop the rows of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
