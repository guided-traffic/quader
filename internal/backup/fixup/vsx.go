package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/vsx"
	"github.com/guided-traffic/quader/internal/meta"
)

// The VS Code extension purger (R-BAK-008, formats/vsx.md R-VSX-013): after a restore from a backup that left the remote caches out, it
// empties every VS Code extension remote's cache through the storage delete path and drops the repository's cache entries and its
// extensions' rows.
func init() {
	RegisterPurger(CachePurger{
		Name: "vsx-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the VS Code extension purger needs the storage delete path (Env.Items)")
			}
			return vsx.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
