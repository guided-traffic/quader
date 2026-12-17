package fixup

import (
	"context"

	"github.com/guided-traffic/quader/internal/formatdata/apk"
	"github.com/guided-traffic/quader/internal/meta"
)

// The apk fix-up of a restore (formats/alpine.md R-APK-009, R-BAK-022): a restore enqueues a full build of every local apk repository.
// The job rows of the snapshot may be gone or stale and the journal replay raised change_seq of what it withheld; the builds run when the
// workers start, and each published pair carries a modified_at later than every earlier one.
func init() {
	Register(Fixup{
		Name: "apk-index", Order: OrderFormats,
		Apply: func(ctx context.Context, tx meta.Tx, _ Env) error { return apk.EnqueueFullBuilds(ctx, tx) },
	})
}
