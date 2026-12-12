package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/pypi"
	"github.com/guided-traffic/quader/internal/meta"
)

// The PyPI purger (R-BAK-008, formats/pypi.md R-PYPI-013): after a restore from a backup that left the remote caches out, it empties
// every PyPI remote repository's cache through the storage delete path and drops the repository's cache entries and file rows.
func init() {
	RegisterPurger(CachePurger{
		Name: "pypi-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the pypi purger needs the storage delete path (Env.Items)")
			}
			return pypi.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
