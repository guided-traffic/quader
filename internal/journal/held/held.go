// Package held answers whether a restored database already holds the act a journal entry records (docs/spec/architecture.md Q-ARCH-1524).
//
// A replay starts a margin before the restore point, so it reads entries of acts the backup contains. Repeating such an act on the state
// that came after it is wrong: a deletion takes a version that was restored since, and the dist-tags set since go with it. A handler
// whose event is recorded in the act's own transaction asks [Event] and leaves an entry the database holds as it is.
package held

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Event reports whether the database holds the audit event of the entry, by id and time. An event the audit retention dropped is not
// found, and the entry is replayed. An entry that takes the id of a genuine event is left alone itself and keeps no genuine entry from
// its replay.
func Event(ctx context.Context, qs *q.Queries, o journal.Object) (bool, error) {
	if !journal.IsUUID(o.ID) || o.At.IsZero() {
		return false, nil // an id that is no UUID, or no time, names no event
	}
	return qs.JournalEventHeld(ctx, q.JournalEventHeldParams{ID: o.ID, At: o.At.UTC().Format(time.RFC3339Nano)})
}
