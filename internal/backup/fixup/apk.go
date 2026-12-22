package fixup

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formatdata/apk"
	"github.com/guided-traffic/quader/internal/meta"
)

// The apk fix-up of a restore (formats/alpine.md R-APK-009, R-BAK-022): a restore of a backup and quader admin post-restore enqueue a full build of every local apk repository.
// The job rows of the snapshot may be gone or stale and the journal replay raised change_seq of what it withheld; the builds run when the
// workers start, and each published pair carries a modified_at later than every earlier one.
//
// The apk purger (R-BAK-008, R-APK-015): after a restore from a backup that left the remote caches out, it empties every apk remote
// repository's cache through the storage delete path and drops the repository's cache entries and the records of its upstream indexes.
func init() {
	Register(Fixup{
		Name: "apk-index", Order: OrderFormats,
		Apply: func(ctx context.Context, tx meta.Tx, _ Env) error { return apk.EnqueueFullBuilds(ctx, tx) },
	})
	Register(Fixup{
		Name: "apk-index-holds", Order: OrderIndexHolds,
		Apply: func(ctx context.Context, tx meta.Tx, _ Env) error { return apk.HoldPendingIndexes(ctx, tx) },
	})
	RegisterPurger(CachePurger{
		Name: "apk-remote",
		Purge: func(ctx context.Context, db meta.Runner, env Env) error {
			if env.Items == nil {
				return errors.New("fixup: the apk purger needs the storage delete path (Env.Items)")
			}
			return apk.PurgeRemoteCaches(ctx, db, env.Items.EraseCache)
		},
	})
}
