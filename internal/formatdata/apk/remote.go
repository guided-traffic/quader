package apk

import (
	"context"
	"fmt"
	"math"

	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The rows of a remote's upstream indexes (migration 00303, formats/alpine.md R-APK-015) are data as the packages' rows are: a restore
// that left the remote caches out drops them with the caches (PurgeRemoteCaches), so that the first request reads the upstream again.
func init() {
	tables.Register("apk_remote_indexes", tables.Data, tables.Options{})
	tables.Register("apk_remote_entries", tables.Data, tables.Options{})
}

// entryBatch is how many entries one statement writes: Alpine's v3.25/community/x86_64 lists about 20,000 packages, 20 statements.
const entryBatch = 1000

func sum32(b []byte) [32]byte {
	var out [32]byte
	copy(out[:], b)
	return out
}

// RemoteIndex implements the port.
func (s *Store) RemoteIndex(ctx context.Context, tx meta.Tx, repoID int64, path string) (rows.RemoteIndex, bool, error) {
	var out rows.RemoteIndex
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.RemoteIndex{}, false
		rs, err := qs.ApkRemoteIndex(ctx, q.ApkRemoteIndexParams{RepoID: repoID, Path: path})
		if err != nil || len(rs) == 0 {
			return err
		}
		out = rows.RemoteIndex{Path: path, Dir: rs[0].Dir, DocSHA256: sum32(rs[0].DocSha256), KeysSHA256: sum32(rs[0].KeysSha256)}
		found = true
		return nil
	})
	return out, found, err
}

// PutRemoteIndex implements the port.
func (s *Store) PutRemoteIndex(ctx context.Context, tx meta.Tx, repoID int64, ix rows.RemoteIndex, es []rows.RemoteEntry) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		if err := qs.ApkRemotePutIndex(ctx, q.ApkRemotePutIndexParams{
			RepoID: repoID, Path: ix.Path, Dir: ix.Dir, DocSha256: ix.DocSHA256[:], KeysSha256: ix.KeysSHA256[:],
		}); err != nil {
			return err
		}
		if err := qs.ApkRemoteDropEntries(ctx, q.ApkRemoteDropEntriesParams{RepoID: repoID, IndexPath: ix.Path}); err != nil {
			return err
		}
		for len(es) > 0 {
			n := min(len(es), entryBatch)
			p := q.ApkRemotePutEntriesParams{
				RepoID: repoID, IndexPath: ix.Path, Dir: ix.Dir, Names: make([]string, n), Versions: make([]string, n),
				PackageArchs: make([]string, n), Identities: make([][]byte, n), Sizes: make([]int64, n), Origins: make([]string, n),
			}
			for i := range es[:n] {
				e := &es[i]
				p.Names[i], p.Versions[i], p.PackageArchs[i], p.Identities[i], p.Sizes[i] = e.Name, e.Version, e.PackageArch, e.Identity, e.Size
				p.Origins[i] = e.Origin
			}
			if err := qs.ApkRemotePutEntries(ctx, p); err != nil {
				return err
			}
			es = es[n:]
		}
		return nil
	})
}

// SetRemoteIndexKeys implements the port.
func (s *Store) SetRemoteIndexKeys(ctx context.Context, repoID int64, path string, doc, keys [32]byte) error {
	return s.run(ctx, nil, func(qs *q.Queries) error {
		_, err := qs.ApkRemoteSetIndexKeys(ctx, q.ApkRemoteSetIndexKeysParams{RepoID: repoID, Path: path, DocSha256: doc[:], KeysSha256: keys[:]})
		return err
	})
}

// DropRemoteIndexes implements the port.
func (s *Store) DropRemoteIndexes(ctx context.Context, tx meta.Tx, repoID int64, paths []string) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.ApkRemoteDropIndexes(ctx, q.ApkRemoteDropIndexesParams{RepoID: repoID, Paths: paths})
	})
}

// RemoteFileEntries implements the port.
func (s *Store) RemoteFileEntries(ctx context.Context, tx meta.Tx, repoID int64, keys [32]byte, dir, name, version string) ([]rows.RemoteEntry, error) {
	var out []rows.RemoteEntry
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.ApkRemoteFileEntries(ctx, q.ApkRemoteFileEntriesParams{
			RepoID: repoID, Dir: dir, Name: name, Version: version, KeysSha256: keys[:],
		})
		if err != nil {
			return err
		}
		out = make([]rows.RemoteEntry, len(rs))
		for i, r := range rs {
			out[i] = rows.RemoteEntry{
				IndexPath: r.IndexPath, Dir: dir, Name: name, Version: version, PackageArch: r.PackageArch, Identity: r.Identity, Size: r.Size,
			}
		}
		return nil
	})
	return out, err
}

// RemoteDirs implements the port.
func (s *Store) RemoteDirs(ctx context.Context, repoID int64) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.ApkRemoteDirs(ctx, repoID)
		return err
	})
	return out, err
}

// RemoteIndexPaths implements the port.
func (s *Store) RemoteIndexPaths(ctx context.Context, repoID int64) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.ApkRemoteIndexPaths(ctx, repoID)
		return err
	})
	return out, err
}

// RemoteNames implements the port.
func (s *Store) RemoteNames(ctx context.Context, repoID int64, dirs []string, after string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		var err error
		out, err = qs.ApkRemoteNames(ctx, q.ApkRemoteNamesParams{RepoID: repoID, Dirs: dirs, After: after, PageSize: lim(limit)})
		return err
	})
	return out, err
}

// RemoteSearch implements the port. Each word is matched as textfold.Pattern makes it: Quader folds the case, the database compares the
// code points it is given (R-HA-013).
func (s *Store) RemoteSearch(ctx context.Context, repoID int64, dirs, words []string, after string, limit int) ([]string, error) {
	patterns := make([]string, 0, len(words))
	for _, w := range words {
		if p := textfold.Pattern(w); p != "" {
			patterns = append(patterns, p)
		}
	}
	if dirs == nil {
		dirs = []string{}
	}
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.ApkRemoteSearch(ctx, q.ApkRemoteSearchParams{RepoID: repoID, After: after, Dirs: dirs, Patterns: patterns, Lim: lim(limit)})
		return err
	})
	return out, err
}

// lim is a page size as the statements take it.
func lim(n int) int32 {
	return int32(min(max(n, 0), math.MaxInt32)) //nolint:gosec // G115: clamped to the int32 range
}

// RemoteNameEntries implements the port.
func (s *Store) RemoteNameEntries(ctx context.Context, repoID int64, name string, dirs []string) ([]rows.RemoteEntry, error) {
	var out []rows.RemoteEntry
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		if dirs == nil {
			dirs = []string{}
		}
		rs, err := qs.ApkRemoteNameEntries(ctx, q.ApkRemoteNameEntriesParams{RepoID: repoID, Name: name, Dirs: dirs})
		if err != nil {
			return err
		}
		out = make([]rows.RemoteEntry, len(rs))
		for i, r := range rs {
			out[i] = rows.RemoteEntry{Dir: r.Dir, Name: name, Version: r.Version, Size: r.Size}
		}
		return nil
	})
	return out, err
}

// EraseFunc empties one remote repository's cached items through the storage delete path (R-STOR-018, the trash bypassed), so the
// format's storage hook drops their rows. It is idempotent.
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

// PurgeRemoteCaches empties the cache of every apk remote repository after a restore from a backup that left the remote caches out
// (R-BAK-008, formats/alpine.md R-APK-015): per repository the cached package files through erase, then its cache entries (the stored
// upstream indexes among them) and the records of those indexes with their entries, so that the first request reads the upstream as on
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
		rs, err := qs.BackupRemoteRepositories(ctx, "apk")
		if err != nil {
			return err
		}
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("apk remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "apk"); err != nil {
			return fmt.Errorf("apk remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.BackupDeleteCacheEntries(ctx, r.id); err != nil {
				return err
			}
			return qs.BackupApkDeleteRemoteRows(ctx, r.id)
		})
		if err != nil {
			return fmt.Errorf("apk remote caches: drop the rows of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
