package huggingface

import (
	"context"
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// EraseFunc empties one remote repository's cache through the storage delete path (internal/backup/fixup's Env.Items).
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

var errForeignTx = errors.New("huggingface: the transaction is not one of internal/meta/postgres")

func txQueries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// PurgeRemoteCaches empties the cache of every Hugging Face remote repository after a restore from a backup that left the remote caches
// out (R-BAK-008): per repository the cached files through erase, then its cache entries, the stored model infos, refs and listings
// among them, so that the first request reads the Hub as on an empty remote. The format keeps no side rows. A resumed restore runs it
// again; every step finds what is left.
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
		rs, err := qs.BackupRemoteRepositories(ctx, "huggingface")
		if err != nil {
			return err
		}
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("huggingface remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "huggingface"); err != nil {
			return fmt.Errorf("huggingface remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			_, err = qs.BackupDeleteCacheEntries(ctx, r.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("huggingface remote caches: drop the cache entries of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
