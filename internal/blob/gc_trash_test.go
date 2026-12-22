package blob

import (
	"context"
	"errors"
	"testing"
)

// TestR_STOR_022_TheCollectionRunCountsWhatItsPurgeRemoved: the run calls the installed purge of the trash can with its dry-run flag
// and counts what it removed as trashPurged and the deletions it could not remove as trashFailed; a collector without one purges nothing.
func TestR_STOR_022_TheCollectionRunCountsWhatItsPurgeRemoved(t *testing.T) {
	c := &Collector{}
	r := &run{c: c, opts: RunOptions{DryRun: true}}
	if err := r.purgeTrash(t.Context()); err != nil || r.res.TrashPurged != 0 {
		t.Fatalf("a collector without a purge: %v, %d", err, r.res.TrashPurged)
	}
	var dry []bool
	c.SetTrashPurge(func(_ context.Context, dryRun bool) (int, int, error) {
		dry = append(dry, dryRun)
		return 3, 1, nil
	})
	if err := r.purgeTrash(t.Context()); err != nil || r.res.TrashPurged != 3 || r.res.TrashFailed != 1 || r.res.Errors != 1 || len(dry) != 1 || !dry[0] {
		t.Fatalf("purge: %v, %+v, dry runs %v", err, r.res, dry)
	}
	failed := errors.New("the store is gone")
	c.SetTrashPurge(func(context.Context, bool) (int, int, error) { return 2, 0, failed })
	if err := r.purgeTrash(t.Context()); !errors.Is(err, failed) || r.res.TrashPurged != 5 {
		t.Errorf("a purge that failed half way: %v, trashPurged %d", err, r.res.TrashPurged)
	}
}
