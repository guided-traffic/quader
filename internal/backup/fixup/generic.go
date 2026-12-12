package fixup

import (
	"context"
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
)

// The generic purger (R-BAK-008, formats/generic.md R-GENERIC-023): after a restore from a backup that left the remote caches out, it
// empties every generic remote repository's cache through the storage delete path and drops the repository's cache entries, the names a
// redirect gave a path among them (Q-GENERIC-42). The format keeps no side rows; local repositories are not touched. A resumed restore
// runs it again, and every step finds what is left.
func init() {
	RegisterPurger(CachePurger{
		Name: "generic-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the generic purger needs the storage delete path (Env.Items)")
			}
			return purgeGenericRemotes(ctx, db, env.Items)
		},
	})
}

// genericFormat is the format's ID as the repository rows store it; the fixups name no format package (they import none).
const genericFormat = "generic"

func purgeGenericRemotes(ctx context.Context, db meta.Runner, items CacheEraser) error {
	type remote struct {
		id   int64
		name qname.Repo
	}
	var repos []remote
	err := db.InTx(ctx, func(tx meta.Tx) error {
		repos = repos[:0]
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.BackupRemoteRepositories(ctx, genericFormat)
		if err != nil {
			return err
		}
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("generic remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := items.EraseCache(ctx, r.id, r.name, genericFormat); err != nil {
			return fmt.Errorf("generic remote caches: empty %s: %w", r.name, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			_, err = qs.BackupDeleteCacheEntries(ctx, r.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("generic remote caches: drop the cache entries of %s: %w", r.name, err)
		}
	}
	return nil
}
