package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/cran"
	"github.com/guided-traffic/quader/internal/meta"
)

// The CRAN purger (R-BAK-008, formats/cran.md R-CRAN-015): after a restore from a backup that left the remote caches out, it empties
// every CRAN remote repository's cache through the storage delete path, whose hook drops the files' records, and drops the
// repository's cache entries.
func init() {
	RegisterPurger(CachePurger{
		Name: "cran-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the cran purger needs the storage delete path (Env.Items)")
			}
			return cran.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
