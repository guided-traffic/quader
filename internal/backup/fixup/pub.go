package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/pub"
	"github.com/guided-traffic/quader/internal/meta"
)

// The pub purger (R-BAK-008, formats/pub.md R-PUB-015): after a restore from a backup that left the remote caches out, it empties every
// pub remote repository's cache through the storage delete path and drops the repository's cache entries and its packages' and versions'
// rows.
func init() {
	RegisterPurger(CachePurger{
		Name: "pub-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the pub purger needs the storage delete path (Env.Items)")
			}
			return pub.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
