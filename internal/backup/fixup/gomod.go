package fixup

import (
	"context"
	"errors"

	gomod "github.com/guided-traffic/quader/internal/formatdata/go"
	"github.com/guided-traffic/quader/internal/meta"
)

// The Go purger (R-BAK-008, formats/go.md R-GO-010): after a restore from a backup that left the remote caches out, it empties every Go
// remote repository's cache through the storage delete path and drops the repository's cache entries and its versions' rows.
func init() {
	RegisterPurger(CachePurger{
		Name: "go-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the go purger needs the storage delete path (Env.Items)")
			}
			return gomod.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
