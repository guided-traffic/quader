package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/huggingface"
	"github.com/guided-traffic/quader/internal/meta"
)

// The Hugging Face purger (R-BAK-008, formats/huggingface.md R-HF-002): after a restore from a backup that left the remote caches out,
// it empties every Hugging Face remote repository's cache through the storage delete path and drops the repository's cache entries.
// A remote keeps no side rows: the side tables of migration 00268 hold a local repository's commits.
func init() {
	RegisterPurger(CachePurger{
		Name: "huggingface-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the huggingface purger needs the storage delete path (Env.Items)")
			}
			return huggingface.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
