package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/helm"
	"github.com/guided-traffic/quader/internal/meta"
)

// The Helm purger (R-BAK-008, formats/helm.md R-HELM-013): after a restore from a backup that left the remote caches out, it empties
// every Helm remote repository's cache through the storage delete path and drops the repository's cache entries, the rows of its
// upstream index and its versions' rows.
func init() {
	RegisterPurger(CachePurger{
		Name: "helm-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the helm purger needs the storage delete path (Env.Items)")
			}
			return helm.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
