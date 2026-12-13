package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/maven"
	"github.com/guided-traffic/quader/internal/meta"
)

// The Maven purger (R-BAK-008, formats/maven.md R-MVN-014): after a restore from a backup that left the remote caches out, it empties
// every Maven remote repository's cache through the storage delete path and drops the repository's cache entries and the rows of its
// files and builds.
func init() {
	RegisterPurger(CachePurger{
		Name: "maven-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the maven purger needs the storage delete path (Env.Items)")
			}
			return maven.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
