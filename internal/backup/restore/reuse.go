package restore

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/blob"
	storagekeys "github.com/guided-traffic/quader/internal/blob/keys"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/maintenance"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The restore onto existing blob stores (backup-and-restore.md R-BAK-025): with --existing-blobs reuse the restore takes the blob
// prefixes of this installation's stopped predecessor as they are. Check 5 accepts a location on evidence that it is this
// installation's; step 3 keeps every object that is the blob and copies or writes again the others; the adoption walk records the
// objects of live blobs on every other connection as copies, so that the reconciliation copies nothing again, and fails the restore
// when another installation still writes there; the finish leaves the deletion pause set, so that nothing the restored database
// does not reference is deleted before an administrator resumes deletions.

// DefaultWriterSkew is the clock-skew margin of the writer check: an object listed in a blob family whose time is later than the
// end of step 3 in this pod (or this pod's start) by more than this is evidence that another installation writes there (R-BAK-025).
const DefaultWriterSkew = 5 * time.Minute

// pauseReason is the reason of the deletion pause a restore onto existing blob stores leaves (R-BAK-025).
func pauseReason(id string) string {
	return fmt.Sprintf("restore of backup %s onto existing blob stores (R-BAK-025)", id)
}

// checkResumedMode refuses a resumed restore whose --existing-blobs differs from the one its marker records (R-BAK-025): a restore
// that began keeping the objects of a location must not end without its walk and its pause, and one that began on empty locations
// must not start adopting.
func checkResumedMode(st *state, opts backup.RestoreOptions) error {
	m := st.inspect.Marker
	if !st.anchored || m == nil {
		return nil
	}
	was := m.ExistingBlobs
	if was == "" {
		was = backup.ExistingBlobsRefuse
	}
	if was == opts.ExistingBlobsMode() {
		return nil
	}
	return backup.Failf(backup.ExitPrecondition, backup.CodePrecondition,
		"the interrupted restore of backup %s began with --existing-blobs %s, and this run gives --existing-blobs %s: resume it with %s (restore.existingBlobs: %s)",
		st.id, was, opts.ExistingBlobsMode(), was, was)
}

// checkReusedPrefix is check 5 with --existing-blobs reuse on one connection (R-BAK-025). reused is true when the location holds
// objects of this installation that the restore keeps; an empty location passes as without reuse, and so does the sink of an
// anchored restore whose own blobs lie in a location that had no marker.
func (r *Restorer) checkReusedPrefix(ctx context.Context, st *state, c Connection, anchoredSink bool) (reused bool, err error) {
	where := fmt.Sprintf("the prefix of connection '%s'", c.ID)
	first, err := c.Store.FirstForeign(ctx)
	if err != nil {
		return false, err
	}
	if first == "" {
		return false, r.checkMarker(ctx, st, c, where)
	}
	_, found, err := c.Store.Marker(ctx)
	switch {
	case errors.Is(err, blob.ErrNotMarker):
		return false, checkFailure(5, "blob prefix", backup.CodeBlobPrefixNotEmpty, fmt.Errorf("%s is not empty: %w", where, err))
	case err != nil:
		return false, err
	case !found && anchoredSink:
		return false, r.checkConnectionPrefix(ctx, st, c, true)
	case !found:
		return false, checkFailure(5, "blob prefix", backup.CodeBlobPrefixNotEmpty, fmt.Errorf(
			"%s holds %q and no marker %s: nothing shows that its objects are this installation's, so they are not reused (R-BAK-025); restore into an empty prefix",
			where, first, blob.MarkerKey(c.Prefix)))
	}
	if err := r.checkMarker(ctx, st, c, where); err != nil {
		return false, err
	}
	key, err := c.Store.FirstForeign(ctx, layoutFamilies()...)
	if err != nil {
		return false, err
	}
	if key != "" {
		return false, checkFailure(5, "blob prefix", backup.CodeBlobPrefixNotEmpty, fmt.Errorf(
			"%s holds %q, which is outside the layout of a connection (storage.md R-STOR-059): a location with foreign keys is not reused (R-BAK-025)", where, key))
	}
	return true, r.checkFixedProperties(st, c)
}

// checkFixedProperties is the part of check 5 that compares a reused connection's fixed properties (storage.md R-STOR-075,
// R-STOR-086) with the backup's storage keys, which name the connection ids that were encrypted (a storage key) and had keyed names
// (a name key): an object written under one form is not readable under another, and an encrypted connection's objects are wrapped
// under keys only the backup holds (R-BAK-025).
func (r *Restorer) checkFixedProperties(st *state, c Connection) error {
	var storageKey, nameKey bool
	for _, row := range st.keys {
		if row.Connection != c.ID || row.Destroyed() {
			continue
		}
		switch row.Kind {
		case storagekeys.KindStorage:
			storageKey = true
		case storagekeys.KindName:
			nameKey = true
		}
	}
	fail := func(format string, a ...any) error {
		return checkFailure(5, "blob prefix", backup.CodeBlobPrefixNotEmpty, fmt.Errorf(format, a...))
	}
	switch {
	case c.Encrypted && !storageKey:
		return fail("connection '%s' is encrypted and holds objects, and the backup holds no storage key of it: they are wrapped under keys the restored installation would not hold; it is not reused (R-BAK-025)", c.ID)
	case !c.Encrypted && storageKey:
		return fail("connection '%s' is configured plain, and the backup holds storage keys of it: its objects are encrypted (storage.md R-STOR-075); configure it encrypted: true", c.ID)
	case c.KeyedNames && !nameKey:
		return fail("connection '%s' uses keyed names, and the backup holds no name key of it: its objects are named by their digests; configure keyed_names: false (storage.md R-STOR-086)", c.ID)
	case !c.KeyedNames && nameKey:
		return fail("connection '%s' does not use keyed names, and the backup holds a name key of it: its objects have keyed names; configure keyed_names: true (storage.md R-STOR-086)", c.ID)
	}
	return nil
}

// writes is what the writer check saw on one connection: the objects listed in a blob family later than the cutoff.
type writes struct {
	n       int
	first   string
	firstAt time.Time
}

// writerCheck collects the objects of the walk written after the cutoff, since plus the clock-skew margin (R-BAK-025).
type writerCheck struct {
	since, cutoff time.Time
	mu            sync.Mutex
	by            map[string]*writes
}

func newWriterCheck(since time.Time, skew time.Duration) *writerCheck {
	return &writerCheck{since: since, cutoff: since.Add(skew), by: map[string]*writes{}}
}

func (w *writerCheck) observe(conn string, o object.Info) {
	if o.LastModified.IsZero() || !o.LastModified.After(w.cutoff) {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	cw := w.by[conn]
	if cw == nil {
		cw = &writes{}
		w.by[conn] = cw
	}
	cw.n++
	if cw.first == "" || o.LastModified.Before(cw.firstAt) {
		cw.first, cw.firstAt = o.Key, o.LastModified
	}
}

// failure is the exit 6 of a live writer, naming every connection it was seen on.
func (w *writerCheck) failure() error {
	since := w.since
	if len(w.by) == 0 {
		return nil
	}
	ids := make([]string, 0, len(w.by))
	for id := range w.by {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		cw := w.by[id]
		parts = append(parts, fmt.Sprintf("connection '%s': %d objects since %s, first %s at %s", id, cw.n, since.UTC().Format(time.RFC3339),
			cw.first, cw.firstAt.UTC().Format(time.RFC3339)))
	}
	return backup.Failf(backup.ExitPrecondition, backup.CodeForeignWriter,
		"an installation writes into the reused blob store (%s): stop it, then the Job's next pod resumes the restore (R-BAK-025)", strings.Join(parts, "; "))
}

// writerSince is the time after which, plus the clock-skew margin, an object in a blob family is another installation's writing:
// the end of step 3 when this pod ran it, else this pod's start.
func (r *Restorer) writerSince() time.Time {
	if !r.step3Done.IsZero() {
		return r.step3Done
	}
	return r.started
}

// stepAdopt is the adoption walk of a restore onto existing blob stores (R-BAK-025), after the remote caches and before the journal:
// the orphan sweep over every configured connection with deletions forced off, on the restore's session after the fix-ups. It adopts
// the objects of live blobs on the other connections, counts per connection what the restored database does not reference, and
// fails the restore with exit 6 when an object in a blob family was written after this pod's own writing (a live writer). A resumed
// restore walks again; the walk is idempotent.
func (r *Restorer) stepAdopt(ctx context.Context, st *state, opts backup.RestoreOptions, rep *backup.RestoreReport) error {
	if !opts.Reuse() {
		return nil
	}
	r.hook("adopt")
	if r.d.Adopt == nil {
		return backup.Failf(backup.ExitFailed, backup.CodeInternal, "this binary cannot walk the blob stores of a restore onto existing blob stores")
	}
	wc := newWriterCheck(r.writerSince(), r.skew())
	res, err := r.d.Adopt(ctx, AdoptEnv{
		DB: r.d.Session, Installation: st.m.InstallationID, Incarnation: r.incarnation(),
		Observe: func(conn string, o object.Info) {
			r.progress()
			wc.observe(conn, o)
		},
	})
	if err != nil {
		return fmt.Errorf("the adoption walk: %w", err)
	}
	if err := wc.failure(); err != nil {
		return err
	}
	if len(res.Skipped) > 0 {
		sk := res.Skipped[0]
		if sk.Reason == "foreign_marker" {
			return backup.Failf(backup.ExitPrecondition, backup.CodeBlobPrefixNotEmpty, "the marker of connection '%s' names another connection or installation since check 5; the restore does not adopt there (R-BAK-025)", sk.Connection)
		}
		return backup.Failf(backup.ExitTemporary, backup.CodeTemporary, "the adoption walk could not finish connection '%s' (%s); the Job's next pod walks again (R-BAK-025)", sk.Connection, sk.Reason)
	}
	byID := map[string]blob.SweepConnectionResult{}
	for _, c := range res.Connections {
		byID[c.Connection] = c
	}
	for i := range rep.Connections {
		c, ok := byID[rep.Connections[i].ID]
		if !ok {
			continue
		}
		rc := &rep.Connections[i]
		rc.Adopted, rc.Marked, rc.Orphans, rc.OrphanBytes, rc.ForeignKeys = c.Adopted, c.CopiesMarked, c.OrphansFound, c.OrphanBytes, c.ForeignKeys
		r.d.Log.Info("adoption walk", "connection", rc.ID, "adopted", rc.Adopted, "marked", rc.Marked, "orphans", rc.Orphans, "orphan_bytes", rc.OrphanBytes,
			"foreign_keys", rc.ForeignKeys)
	}
	return nil
}

func (r *Restorer) skew() time.Duration {
	if r.d.WriterSkew > 0 {
		return r.d.WriterSkew
	}
	return DefaultWriterSkew
}

// setPause sets the deletion pause in the finishing transaction of a restore onto existing blob stores (R-BAK-025), and records
// beside it what the walk left for the orphan sweep, which Settings › Storage shows with the pause (D-R1). A pause that is already
// set keeps its time, its reason and what was recorded with it.
func setPause(ctx context.Context, tx meta.Tx, id string, conns []backup.RestoreConnection) error {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return errors.New("restore: not a PostgreSQL transaction")
	}
	n, err := q.New(ptx).MaintenancePauseDeletions(ctx, pauseReason(id))
	if err != nil {
		return fmt.Errorf("setting the deletion pause: %w", err)
	}
	if n == 0 {
		return nil
	}
	left := maintenance.Restore{BackupID: id}
	for _, c := range conns {
		left.Orphans += int64(c.Orphans)
		left.OrphanBytes += c.OrphanBytes
	}
	return maintenance.SetRestore(ctx, tx, left)
}

// reportConnections is the report's line per configured connection after the checks.
func (r *Restorer) reportConnections(st *state) []backup.RestoreConnection {
	out := make([]backup.RestoreConnection, 0, len(r.d.Connections))
	for _, c := range r.d.Connections {
		loc := st.locations[c.ID]
		if loc == "" {
			loc = backup.LocationEmpty
		}
		out = append(out, backup.RestoreConnection{ID: c.ID, Location: loc})
	}
	return out
}

// incarnation is the restored installation's incarnation, which the restore drew at step 2 (Q-BAK-133); empty before step 3.
func (r *Restorer) incarnation() string {
	if r.marker == nil {
		return ""
	}
	return r.marker.Incarnation
}
