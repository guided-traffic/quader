package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/rpm"
	"github.com/guided-traffic/quader/internal/meta"
)

// The RPM fix-up of a restore (formats/rpm.md R-RPM-012, R-BAK-022): a restore of a backup and quader admin post-restore enqueue a full build of every local and virtual rpm repository. The
// job rows of the snapshot may be gone or stale and the journal replay raised change_seq of what it withheld; the builds run when the
// workers start, and each published generation carries a revision later than every earlier one.
//
// The rpm purger (R-BAK-008, R-RPM-016): after a restore from a backup that left the remote caches out, it empties every rpm remote
// repository's cache through the storage delete path and drops the repository's cache entries and the snapshots of its roots with their
// rows.
func init() {
	Register(Fixup{
		Name: "rpm-index", Order: OrderFormats,
		Apply: func(ctx context.Context, tx meta.Tx, _ Env) error { return rpm.EnqueueFullBuilds(ctx, tx) },
	})
	Register(Fixup{
		Name: "rpm-index-holds", Order: OrderIndexHolds,
		Apply: func(ctx context.Context, tx meta.Tx, _ Env) error { return rpm.HoldPendingIndexes(ctx, tx) },
	})
	RegisterPurger(CachePurger{
		Name: "rpm-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the rpm purger needs the storage delete path (Env.Items)")
			}
			return rpm.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
