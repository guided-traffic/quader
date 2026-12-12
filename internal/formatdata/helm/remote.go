package helm

import (
	"context"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// The rows of a remote's upstream index (migration 00251, formats/helm.md R-HELM-013) are data as the versions' rows are: a restore that
// left the remote caches out drops them with the caches (PurgeRemoteCaches), so that the first request reads the upstream again.
func init() {
	tables.Register("helm_remote_entries", tables.Data, tables.Options{})
}

// entryBatch is how many entries one statement writes or deletes: a fill of an index of 30,000 versions is 30 statements.
const entryBatch = 1000

// RemoteEntrySums implements the port.
func (s *Store) RemoteEntrySums(ctx context.Context, tx meta.Tx, repoID int64) (map[rows.EntryKey][32]byte, error) {
	var out map[rows.EntryKey][32]byte
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.HelmRemoteEntrySums(ctx, repoID)
		if err != nil {
			return err
		}
		out = make(map[rows.EntryKey][32]byte, len(rs))
		for _, r := range rs {
			out[rows.EntryKey{Name: r.Name, Version: r.Version}] = digest(r.EntrySha256)
		}
		return nil
	})
	return out, err
}

// PutRemoteEntries implements the port.
func (s *Store) PutRemoteEntries(ctx context.Context, tx meta.Tx, repoID int64, es []rows.RemoteEntry) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		for len(es) > 0 {
			n := min(len(es), entryBatch)
			p := q.HelmRemotePutEntriesParams{
				RepoID: repoID, Names: make([]string, n), Versions: make([]string, n), DisplayVersions: make([]string, n),
				Sha256s: make([][]byte, n), Createds: make([]string, n), Charts: make([]string, n), EntrySha256s: make([][]byte, n),
			}
			for i := range es[:n] {
				e := &es[i]
				p.Names[i], p.Versions[i], p.DisplayVersions[i], p.Charts[i] = e.Name, e.Version, e.Display, string(e.Chart)
				p.Sha256s[i], p.EntrySha256s[i] = []byte{}, e.Sum[:]
				if e.HasDigest {
					p.Sha256s[i] = e.SHA256[:]
				}
				if !e.Created.IsZero() {
					p.Createds[i] = e.Created.UTC().Format(time.RFC3339Nano)
				}
			}
			if err := qs.HelmRemotePutEntries(ctx, p); err != nil {
				return err
			}
			es = es[n:]
		}
		return nil
	})
}

// DropRemoteEntries implements the port.
func (s *Store) DropRemoteEntries(ctx context.Context, tx meta.Tx, repoID int64, keys []rows.EntryKey) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		for len(keys) > 0 {
			n := min(len(keys), entryBatch)
			p := q.HelmRemoteDropEntriesParams{RepoID: repoID, Names: make([]string, n), Versions: make([]string, n)}
			for i, k := range keys[:n] {
				p.Names[i], p.Versions[i] = k.Name, k.Version
			}
			if _, err := qs.HelmRemoteDropEntries(ctx, p); err != nil {
				return err
			}
			keys = keys[n:]
		}
		return nil
	})
}

// RemoteEntry implements the port.
func (s *Store) RemoteEntry(ctx context.Context, tx meta.Tx, repoID int64, name, version string) (rows.RemoteEntry, bool, error) {
	var out rows.RemoteEntry
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.RemoteEntry{}, false
		rs, err := qs.HelmRemoteEntry(ctx, q.HelmRemoteEntryParams{RepoID: repoID, Name: name, Version: version})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out = rows.RemoteEntry{Name: name, Version: version, Display: r.DisplayVersion, Chart: r.Chart}
		if len(r.Sha256) == 32 {
			out.SHA256, out.HasDigest = digest(r.Sha256), true
		}
		if r.Created.Valid {
			out.Created = r.Created.Time
		}
		found = true
		return nil
	})
	return out, found, err
}

// RemoteChartEntries implements the port.
func (s *Store) RemoteChartEntries(ctx context.Context, repoID int64, name string) ([]rows.RemoteEntry, error) {
	var out []rows.RemoteEntry
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.HelmRemoteChartEntries(ctx, q.HelmRemoteChartEntriesParams{RepoID: repoID, Name: name})
		if err != nil {
			return err
		}
		out = make([]rows.RemoteEntry, len(rs))
		for i, r := range rs {
			out[i] = rows.RemoteEntry{Name: name, Version: r.Version, Display: r.DisplayVersion, Chart: r.Chart}
			if len(r.Sha256) == 32 {
				out[i].SHA256, out[i].HasDigest = digest(r.Sha256), true
			}
			if r.Created.Valid {
				out[i].Created = r.Created.Time
			}
		}
		return nil
	})
	return out, err
}

// RemoteIndexRows implements the port: HelmRemoteIndexRows read as its rows arrive, in a transaction of its own, as IndexRows.
func (s *Store) RemoteIndexRows(ctx context.Context, repoID int64, begin func(rows.Revision) error, row func(*rows.IndexRow) error) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errForeignTx
		}
		rs, err := ptx.Query(ctx, q.HelmRemoteIndexRowsSQL, repoID)
		if err != nil {
			return err
		}
		defer rs.Close()
		begun := false
		var r q.HelmRemoteIndexRowsRow
		var out rows.IndexRow
		for rs.Next() {
			if err := rs.Scan(&r.Revision, &r.ChangedAt, &r.Name, &r.DisplayVersion, &r.Sha256, &r.Chart, &r.Created); err != nil {
				return err
			}
			if !begun {
				begun = true
				if err := begin(rows.Revision{Revision: r.Revision, ChangedAt: r.ChangedAt.Time}); err != nil {
					return err
				}
			}
			if !r.Name.Valid {
				continue // a revision without a version
			}
			out = rows.IndexRow{Name: r.Name.String, Display: r.DisplayVersion.String, SHA256: digest(r.Sha256), Chart: r.Chart}
			if r.Created.Valid {
				out.UploadedAt = r.Created.Time
			}
			if err := row(&out); err != nil {
				return err
			}
		}
		if err := rs.Err(); err != nil {
			return err
		}
		if !begun {
			return begin(rows.Revision{})
		}
		return nil
	})
}

// EraseFunc empties one remote repository's cached items through the storage delete path (R-STOR-018, the trash bypassed), so the
// format's storage hook updates its rows and packages.rev_seq grows. It is idempotent.
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

// PurgeRemoteCaches empties the cache of every Helm remote repository after a restore from a backup that left the remote caches out
// (R-BAK-008, formats/helm.md R-HELM-013): per repository the cached archives and provenance files through erase, then its cache entries
// (the stored upstream index among them, with the URL map's rows of its archives), the rows of the upstream's index and the versions'
// rows, whose tombstones the erase left, and the index revision raised, so that no replica serves a rendition of the rows that are gone
// and the first request reads the upstream as on an empty remote. It leaves local and virtual repositories alone. A resumed restore runs
// it again; every step finds what is left.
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
		rs, err := qs.BackupRemoteRepositories(ctx, "helm")
		if err != nil {
			return err
		}
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("helm remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "helm"); err != nil {
			return fmt.Errorf("helm remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.BackupDeleteCacheEntries(ctx, r.id); err != nil {
				return err
			}
			if err := qs.BackupHelmDeleteRemoteRows(ctx, r.id); err != nil {
				return err
			}
			_, err = qs.HelmRaiseRevision(ctx, r.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("helm remote caches: drop the rows of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
