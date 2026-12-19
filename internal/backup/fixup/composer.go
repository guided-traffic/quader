package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/composer"
	"github.com/guided-traffic/quader/internal/meta"
)

// The Composer purger (R-BAK-008, formats/composer.md R-COMPOSER-014): after a restore from a backup that left the remote caches out, it
// empties every Composer remote repository's cache through the storage delete path and drops the repository's cache entries, version rows
// and abandoned marks.
func init() {
	RegisterPurger(CachePurger{
		Name: "composer-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the composer purger needs the storage delete path (Env.Items)")
			}
			return composer.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
