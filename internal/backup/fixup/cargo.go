package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/cargo"
	"github.com/guided-traffic/quader/internal/meta"
)

// The Cargo purger (R-BAK-008, formats/cargo.md R-CARGO-015): after a restore from a backup that left the remote caches out, it empties
// every Cargo remote repository's cache through the storage delete path and drops the repository's cache entries and version rows.
func init() {
	RegisterPurger(CachePurger{
		Name: "cargo-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the cargo purger needs the storage delete path (Env.Items)")
			}
			return cargo.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
