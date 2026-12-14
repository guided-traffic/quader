package restore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// The claim of the locations (backup-and-restore.md R-BAK-025, Q-BAK-133): before step 3 writes anything, the restore writes the
// incarnation it drew at step 2 into the marker of every connection that has one. The restored installation keeps the installation
// id (R-BAK-022), so the incarnation is what tells it from the installation that wrote the locations before: that one's start check
// refuses a marker of another incarnation, and a replica of it that still runs reads the marker within a minute and deletes nothing
// more (Q-BAK-134).

// DefaultClaimSettle is how long a restore waits after it claimed a location that holds objects before step 3 looks at them: one
// interval of the marker watch and a margin for a delete that was in flight, so that no predecessor deletes an object step 3 kept.
const DefaultClaimSettle = blob.MarkerWatchInterval + 30*time.Second

// stepClaim writes the restore's incarnation into every connection's marker. A resumed restore claims again, which changes nothing
// where the marker names the incarnation already; the wait applies only when this pod changed a marker of a reused location.
func (r *Restorer) stepClaim(ctx context.Context, st *state, marker *postgres.RestoreMarker) error {
	if marker.Incarnation == "" {
		return backup.Failf(backup.ExitPrecondition, backup.CodePrecondition,
			"restore_in_progress names no incarnation: it was written by another release; restore into an empty database again")
	}
	settle := false
	for _, c := range r.d.Connections {
		claimed, err := c.Store.ClaimMarker(ctx, st.m.InstallationID, c.ID, marker.Incarnation, r.d.Now())
		switch {
		case errors.Is(err, blob.ErrNotMarker):
			return checkFailure(5, "blob prefix", backup.CodeBlobPrefixNotEmpty, fmt.Errorf("the prefix of connection '%s' is not empty: %w", c.ID, err))
		case err != nil:
			return fmt.Errorf("connection '%s': %w", c.ID, err)
		case !claimed:
			continue
		}
		r.d.Log.Info("location claimed for the restored incarnation", "connection", c.ID, "incarnation", marker.Incarnation)
		if st.locations[c.ID] == backup.LocationReused {
			settle = true
		}
	}
	if !settle {
		return nil
	}
	wait := r.d.ClaimSettle
	if wait <= 0 {
		wait = DefaultClaimSettle
	}
	r.d.Log.Info("waiting for a still running predecessor to read its marker", "wait", wait.String())
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
	}
	return nil
}
