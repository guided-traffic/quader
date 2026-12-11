package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/terraform"
	"github.com/guided-traffic/quader/internal/meta"
)

// The Terraform purger (R-BAK-008, R-TF-016): after a restore from a backup that left the remote caches out, it empties every Terraform
// remote repository's cache through the storage delete path and drops the repository's cache entries and the rows of the versions it
// had checked. Local repositories are not touched.
func init() {
	RegisterPurger(CachePurger{
		Name: "terraform-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the terraform purger needs the storage delete path (Env.Items)")
			}
			return terraform.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
