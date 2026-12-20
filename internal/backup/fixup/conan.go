package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/conan"
	"github.com/guided-traffic/quader/internal/meta"
)

// The Conan purger (R-BAK-008, formats/conan.md R-CONAN-017): after a restore from a backup that left the remote caches out, it empties
// every Conan remote repository's cache through the storage delete path and drops the repository's cache entries and its revisions' rows.
func init() {
	RegisterPurger(CachePurger{
		Name: "conan-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the Conan purger needs the storage delete path (Env.Items)")
			}
			return conan.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
