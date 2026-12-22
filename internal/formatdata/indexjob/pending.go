package indexjob

import (
	"context"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
)

// PendingUnit is a unit whose published index lags behind the rows in the database a restore brought back: its build was outstanding when
// the backup or the restore point was taken (Q-ARCH-1535).
type PendingUnit struct {
	RepoID int64
	Unit   string
	// Merge is a virtual repository's unit whose stored merge was built from an earlier index of a local member than the one published now.
	Merge bool
}

// HoldPending withholds the units in tx, a local repository's with those of the virtual repositories above it, and enqueues the builds that
// publish them: a file deleted before the restored moment is gone from the rows and still in the index, and the journal's replay names no
// file for it. A format's fix-up calls it after a restore (fixup.OrderIndexHolds). It cannot tell a deletion from an upload, so a unit that
// only gained a file waits for its build too. above is the format's [Raiser.RaiseAbove].
func HoldPending(ctx context.Context, tx meta.Tx, kind jobs.Kind, pending []PendingUnit, above func(ctx context.Context, tx meta.Tx, virtuals []int64, units []string) error) error {
	local, merged := map[int64][]string{}, map[int64][]string{}
	repos := map[int64]bool{}
	for _, p := range pending {
		repos[p.RepoID] = true
		if p.Merge {
			merged[p.RepoID] = append(merged[p.RepoID], p.Unit)
		} else {
			local[p.RepoID] = append(local[p.RepoID], p.Unit)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(repos)) {
		if units := local[id]; len(units) > 0 {
			if err := putHolds(ctx, tx, id, units, above); err != nil {
				return err
			}
		}
		if units := merged[id]; len(units) > 0 {
			if err := above(ctx, tx, []int64{id}, units); err != nil {
				return err
			}
			if err := putHolds(ctx, tx, id, units, nil); err != nil {
				return err
			}
		}
		// The build's own job may have failed for good before the backup, or not have been queued yet. A job that waits keeps its arguments;
		// the kind of the row is the declared one.
		if _, err := jobs.EnqueueTx(ctx, tx, kind, Spec("", id, 0, Args{}, nil, "")); err != nil {
			return err
		}
	}
	return nil
}
