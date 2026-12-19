package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/rubygems"
	"github.com/guided-traffic/quader/internal/meta"
)

// The RubyGems purger (R-BAK-008, formats/rubygems.md R-GEMS-015): after a restore from a backup that left the remote caches out, it
// empties every RubyGems remote repository's cache through the storage delete path and drops the repository's cache entries and its gems'
// and files' rows.
func init() {
	RegisterPurger(CachePurger{
		Name: "rubygems-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the rubygems purger needs the storage delete path (Env.Items)")
			}
			return rubygems.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
