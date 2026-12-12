package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/ollama"
	"github.com/guided-traffic/quader/internal/meta"
)

// The Ollama purger (R-BAK-008, formats/ollama.md R-OLL-011): after a restore from a backup that left the remote caches out, it empties
// every Ollama remote repository's cache through the storage delete path and drops the repository's cache entries, the tag documents
// among them, and the manifest rows its fills recorded. The remote's own key is data and stays. Local repositories are not touched.
func init() {
	RegisterPurger(CachePurger{
		Name: "ollama-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the ollama purger needs the storage delete path (Env.Items)")
			}
			return ollama.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
