package maven

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
)

// EraseFunc empties one remote repository's cached items through the storage delete path (R-STOR-018, the trash bypassed), so the
// format's storage hook updates its rows and packages.rev_seq grows. It is idempotent.
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

// PurgeRemoteCaches empties the cache of every Maven remote repository after a restore from a backup that left the remote caches out
// (R-BAK-008, formats/maven.md R-MVN-014): per repository the cached files through erase, then its cache entries (the stored documents
// and the upstream's checksum files) and the rows of its files and builds, so that the first request reads the upstream as on an empty
// remote. It leaves local and virtual repositories alone. A resumed restore runs it again; every step finds what is left.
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
		rs, err := qs.BackupRemoteRepositories(ctx, "maven")
		if err != nil {
			return err
		}
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("maven remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "maven"); err != nil {
			return fmt.Errorf("maven remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.BackupDeleteCacheEntries(ctx, r.id); err != nil {
				return err
			}
			if _, err := qs.BackupMavenDeleteRemoteFiles(ctx, r.id); err != nil {
				return err
			}
			_, err = qs.BackupMavenDeleteRemoteBuilds(ctx, r.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("maven remote caches: drop the rows of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
