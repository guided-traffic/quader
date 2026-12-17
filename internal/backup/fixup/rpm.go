package fixup

import (
	"context"

	"github.com/guided-traffic/quader/internal/formatdata/rpm"
	"github.com/guided-traffic/quader/internal/meta"
)

// The RPM fix-up of a restore (formats/rpm.md R-RPM-012, R-BAK-022): a restore enqueues a full build of every local rpm repository. The
// job rows of the snapshot may be gone or stale and the journal replay raised change_seq of what it withheld; the builds run when the
// workers start, and each published generation carries a revision later than every earlier one.
func init() {
	Register(Fixup{
		Name: "rpm-index", Order: OrderFormats,
		Apply: func(ctx context.Context, tx meta.Tx, _ Env) error { return rpm.EnqueueFullBuilds(ctx, tx) },
	})
}
