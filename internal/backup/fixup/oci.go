package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/oci"
	"github.com/guided-traffic/quader/internal/meta"
)

// The OCI purger (R-BAK-008): after a restore from a backup that left the remote caches out, it empties every OCI remote repository's
// cache through the storage delete path and drops the repository's cache entries. Local and virtual repositories are not touched.
func init() {
	RegisterPurger(CachePurger{
		Name: "oci",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the oci purger needs the storage delete path (Env.Items)")
			}
			return oci.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
