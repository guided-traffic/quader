package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/hex"
	"github.com/guided-traffic/quader/internal/meta"
)

// The Hex purger (R-BAK-008, formats/hex.md R-HEX-016): after a restore from a backup that left the remote caches out, it empties every
// Hex remote repository's cache through the storage delete path and drops the repository's cache entries and the rows its upstream's
// Packages wrote; the upstream's key lists stay.
func init() {
	RegisterPurger(CachePurger{
		Name: "hex-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the Hex purger needs the storage delete path (Env.Items)")
			}
			return hex.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
