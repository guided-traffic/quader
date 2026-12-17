package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/conda"
	"github.com/guided-traffic/quader/internal/meta"
)

// The Conda purger (R-BAK-008, formats/conda.md R-CONDA-012): after a restore from a backup that left the remote caches out, it empties
// every Conda remote repository's cache through the storage delete path, whose hook drops the files' records, and drops the
// repository's cache entries.
func init() {
	RegisterPurger(CachePurger{
		Name: "conda-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the conda purger needs the storage delete path (Env.Items)")
			}
			return conda.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
