// Package postrestore is the clean-up of a platform (point-in-time) restore: `quader admin post-restore` (R-HA-025 step 4).
package postrestore

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// pitrOrders are the orders of the registered fix-ups a platform restore needs (R-HA-025 step 4, Q-ARCH-1543): the jobs that were
// running go back to the queue, the keyspace and the incarnation are new, the revision columns carry the offset of R-BAK-022, every
// stored index is built again, and one whose build was outstanding is withheld until that build (Q-ARCH-1535). The other core fix-ups
// repair what the export leaves out, which a platform restore brings back with the rest of the database: the counters of the blobs
// the class filter drops, the copy rows, and the pending names of a mirror's pass.
func pitrOrders() []int {
	return []int{fixup.OrderJobs, fixup.OrderSystemState, fixup.OrderRevisions, fixup.OrderFormats, fixup.OrderIndexHolds}
}

// Options configure [New].
type Options struct {
	// DB runs the one transaction of the database fix-ups and the transactions of the replay. It holds the owner credential
	// of the restored database.
	DB meta.Runner
	// Fixups are the registered fix-ups; nil means fixup.Fixups(). The subset of [pitrOrders] runs.
	Fixups []fixup.Fixup
	// OpenReplayer builds the replayer of the revocation journal with the credentials of the file the
	// operator passed, or the runtime credential when empty.
	OpenReplayer func(ctx context.Context, credentialsFile string) (journal.Replayer, error)
	// VerifyStorage checks that the object of every live blob is in the object store (`quader admin storage verify`, R-HA-025 step 4);
	// nil leaves the check out of the report. It checks every blob and not only those changed since t, because an object that
	// the old database's collector deleted after t belongs to a row of any age (Q-HA-213).
	VerifyStorage func(ctx context.Context) (StorageCheck, error)
	// LinksOff switches the delivery by signed links off and reports whether it was on (storage.md Q-STOR-9110): called when VerifyStorage
	// did not find every copy of the database in its store, before a replica serves. A link names the copy a row calls present, and the
	// store's 404 for a missing object is the client's, not Quader's 503. Nil switches nothing.
	LinksOff func(ctx context.Context) (bool, error)
	// ClaimMarkers writes the new incarnation into the marker of every configured connection that has one and returns the ids of the
	// connections whose marker it changed (blob.ClaimMarker, backup-and-restore.md Q-BAK-133): the replicas of the restored database
	// start with the new incarnation, and their start check refuses a marker of the old. Nil claims nothing.
	ClaimMarkers func(ctx context.Context, installation, incarnation string) ([]string, error)
	// Margin is backup.revocation_journal.replay_margin.
	Margin time.Duration
	// Recorder writes system.restored.
	Recorder audit.Recorder
	Log      *slog.Logger
	Now      func() time.Time
}

// StorageCheck is the result of [Options.VerifyStorage].
type StorageCheck struct {
	// Checked is the number of blobs whose object was asked for; Missing those without an object; SizeMismatch those of another
	// size; Unchecked those the store did not answer for; ItemsAffected the items that reference a damaged blob.
	Checked, Missing, SizeMismatch, Unchecked, ItemsAffected int64
	// DamagedCopies are the copies whose object is missing or not the stored one, those of a blob another copy still serves included.
	DamagedCopies int64
	// Unreachable names the connections whose store could not be reached, whose checks ended (R-STOR-058).
	Unreachable []string
}

// PostRestorer is the [backup.PostRestorer].
type PostRestorer struct{ o Options }

var _ backup.PostRestorer = (*PostRestorer)(nil)

// New builds the post-restore.
func New(o Options) *PostRestorer {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Fixups == nil {
		o.Fixups = fixup.Fixups()
	}
	return &PostRestorer{o: o}
}

// The keys of system_state that post-restore keeps.
const (
	// MarkerKey gates every replica while a post-restore runs: the schema check of the readiness (internal/meta/postgres,
	// checkRestoreMarker) fails with ErrRestoreInProgress while it exists, as it does for restore_in_progress. It is committed
	// in the first transaction of the command and deleted in the last, after the journal replay and system.restored
	// (R-HA-025 step 4, Q-HA-157).
	MarkerKey = postgres.PostRestoreMarkerKey
	// DoneKey records the restore point of the last post-restore that completed. A repeat with the same value changes nothing:
	// no session ends, no revision offset is added, the keyspace is not rotated (audit finding L3).
	DoneKey = "post_restore_done"
)

type markerValue struct {
	RestoredTo string `json:"restoredTo"`
	// Phase is "cleaned" once the database fix-ups of the first transaction committed.
	Phase     string `json:"phase"`
	StartedAt string `json:"startedAt,omitempty"`
	// Newest is the time of the newest audit event the database held before the clean-up, zero for none: every replay for the restore
	// point starts from it, whatever was written since (Q-HA-158).
	Newest time.Time `json:"newestAuditEvent,omitzero"`
}

type doneValue struct {
	RestoredTo string `json:"restoredTo"`
	Journal    string `json:"journal"`
	At         string `json:"at"`
	// Newest is the marker's, for a run with the journal after one that skipped it.
	Newest time.Time `json:"newestAuditEvent,omitzero"`
}

// PostRestore runs the steps of R-HA-025 step 4 and reports them one line each:
//
//  1. in one transaction, the first: the marker that gates the replicas is committed, the rows of replica go, the deletion
//     pause is set, every session ends, the fix-ups of [pitrOrders] run (a new keyspace and incarnation, the offset 2^32 on the
//     revision columns, a full build of every stored index) and system_state.restored_at is set;
//  2. the revocation journal is replayed (unless the operator skipped it) and its lines are listed;
//  3. in the last transaction system.restored is written, the restore point is recorded and the marker is deleted.
//
// The marker makes every replica, running or started later, not ready until step 3 has committed, so no pod serves the
// restored database's old access between the restore and the end of the replay (audit finding H1). The command is safe to run
// again: a failed run, one the key ring stopped included (Q-HA-589), is resumed at the replay (the first transaction is not repeated), and a run for a restore point that
// already completed changes nothing (audit finding L3). A run for another restore point while one is unfinished is refused.
func (p *PostRestorer) PostRestore(ctx context.Context, opts backup.PostRestoreOptions) (*backup.PostRestoreReport, error) {
	fx, err := p.pitrFixups()
	if err != nil {
		return nil, err
	}
	rep := &backup.PostRestoreReport{}
	step := func(s string) { rep.Steps = append(rep.Steps, s) }
	t := opts.RestoredTo.UTC().Format(time.RFC3339)

	st, err := p.readState(ctx)
	if err != nil {
		return nil, backup.Fail(backup.ExitFailed, backup.CodeInternal, err)
	}
	if st.marker != nil && st.marker.RestoredTo != t {
		return nil, backup.Failf(backup.ExitPrecondition, backup.CodeInternal,
			"a post-restore for the restore point %s did not finish: run it again with that --restored-to first", st.marker.RestoredTo)
	}
	if st.done != nil && st.done.RestoredTo == t && (st.done.Journal == "replayed" || opts.SkipJournal) {
		step(fmt.Sprintf("post-restore for %s completed at %s (journal %s): nothing changed", t, st.done.At, st.done.Journal))
		return rep, nil
	}
	cleaned := (st.marker != nil && st.marker.Phase == "cleaned") || (st.done != nil && st.done.RestoredTo == t)

	var newest time.Time
	if cleaned {
		step("resuming after the database clean-up of an earlier run; it is not repeated")
		if newest = st.done.newest(); st.marker != nil {
			newest = st.marker.Newest
		}
		err = p.inTx(ctx, func(qs *q.Queries) error { return p.setMarker(ctx, qs, t, newest) })
	} else {
		newest, err = p.cleanUp(ctx, fx, opts.RestoredTo, step)
	}
	if err != nil {
		return nil, backup.Fail(backup.ExitFailed, backup.CodeInternal, err)
	}
	if err := p.claimMarkers(ctx, step); err != nil {
		return nil, backup.Fail(backup.ExitFailed, backup.CodeInternal, err)
	}
	step("the replicas are held not ready until the replay and system.restored are done (" + MarkerKey + ")")
	if err := p.checkStorage(ctx, step); err != nil {
		return rep, backup.Fail(backup.ExitFailed, backup.CodeInternal, err)
	}
	p.reportQuarantine(ctx, step)

	journalState, warning := "skipped", ""
	if opts.SkipJournal {
		step("revocation journal skipped (--skip-revocation-journal): revocations newer than the restore point are undone, and NuGet version numbers published after it are not reserved (R-HA-054)")
	} else {
		sum, err := p.replay(ctx, opts, newest)
		if err != nil {
			return rep, err
		}
		journalState = "replayed"
		rep.Replay = mustJSON(sum)
		if sum.FromDatabase {
			step(fmt.Sprintf("the database's newest act (%s) is older than --restored-to (%s): the journal was replayed from it; check the restore point",
				sum.From.UTC().Format(time.RFC3339), t))
		}
		step(fmt.Sprintf("revocation journal replayed: %d applied, %d already in effect, %d subject unknown, %d skipped, %d suspended, %d unreadable or refused, %d warnings",
			sum.Counts[journal.Applied], sum.Counts[journal.AlreadyInEffect], sum.Counts[journal.SubjectUnknown], sum.Counts[journal.Skipped],
			sum.Counts[journal.Suspended], len(sum.Unreadable), len(sum.Warnings)))
		for _, r := range sum.Results {
			step("  " + r.Line())
		}
		for _, u := range sum.Unreadable {
			step("  " + u.Line())
		}
		warning = journal.ClosingWarning(sum.Unreadable)
		for _, w := range sum.Warnings {
			step("  warning: " + w)
		}
		if sum.NoAdminBinding {
			step("no enabled administrator is left (a service account that holds the role counts as one, though nobody can sign in as it): sign in with the local administrator (R-AUTH-014), then bind the admin role again or re-attach or fill the group that holds it")
		}
	}
	err = p.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("the transaction is not a PostgreSQL transaction")
		}
		qs := q.New(ptx)
		if p.o.Recorder != nil {
			if err := p.o.Recorder.RecordTx(ctx, tx, audit.Event{
				Type: audit.EventRestored, Outcome: audit.Success, Actor: audit.Actor{Kind: "system", Name: "post-restore"},
				Details: mustJSON(map[string]string{"source": "pitr", "journal": journalState, "snapshotAt": t}),
			}); err != nil {
				return fmt.Errorf("writing system.restored: %w", err)
			}
		}
		if err := qs.JournalSetState(ctx, q.JournalSetStateParams{Key: DoneKey, Value: string(mustJSON(doneValue{RestoredTo: t, Journal: journalState, At: p.o.Now().UTC().Format(time.RFC3339), Newest: newest}))}); err != nil {
			return err
		}
		_, err := qs.JournalDeleteState(ctx, MarkerKey)
		return err
	})
	if err != nil {
		return rep, backup.Fail(backup.ExitFailed, backup.CodeInternal, err)
	}
	step("system.restored written; the marker is gone and the replicas may become ready")
	step("reminder: a backup of Quader into the target it used before exits 4 until the target is adopted once: backup.adoptTarget: true (`quader backup create --adopt-target`)")
	step("reminder: access granted after the restore point is gone, and revocations newer than the last shipped journal entry are undone (H-37)")
	if warning != "" {
		step(warning)
	}
	return rep, nil
}

type priorState struct {
	marker *markerValue
	done   *doneValue
}

// newest is the newest audit event a run without the journal recorded.
func (d *doneValue) newest() time.Time {
	if d == nil {
		return time.Time{}
	}
	return d.Newest
}

func (p *PostRestorer) readState(ctx context.Context) (priorState, error) {
	var st priorState
	err := p.inTx(ctx, func(qs *q.Queries) error {
		for key, dst := range map[string]any{MarkerKey: &st.marker, DoneKey: &st.done} {
			rows, err := qs.JournalGetState(ctx, key)
			if err != nil {
				return err
			}
			if len(rows) > 0 {
				if err := json.Unmarshal([]byte(rows[0]), dst); err != nil {
					return fmt.Errorf("system_state %s is not readable: %w", key, err)
				}
			}
		}
		return nil
	})
	return st, err
}

func (p *PostRestorer) inTx(ctx context.Context, fn func(qs *q.Queries) error) error {
	return p.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("the transaction is not a PostgreSQL transaction")
		}
		return fn(q.New(ptx))
	})
}

func (p *PostRestorer) setMarker(ctx context.Context, qs *q.Queries, t string, newest time.Time) error {
	return qs.JournalSetPostRestoreMarker(ctx, string(mustJSON(markerValue{RestoredTo: t, Phase: "cleaned", StartedAt: p.o.Now().UTC().Format(time.RFC3339), Newest: newest})))
}

// newestAuditEvent is the time of the newest audit event from before the restore, zero for none.
func newestAuditEvent(ctx context.Context, qs *q.Queries) (time.Time, error) {
	us, err := qs.JournalNewestAuditEvent(ctx)
	if err != nil || us <= 0 {
		return time.Time{}, err
	}
	return time.UnixMicro(us).UTC(), nil
}

// cleanUp is the first transaction: the marker first, with the newest audit event as the database holds it before anything is written,
// then the clean-up of R-HA-025 step 4.
func (p *PostRestorer) cleanUp(ctx context.Context, fx []fixup.Fixup, restoredTo time.Time, step func(string)) (newest time.Time, err error) {
	env := fixup.Env{Now: p.o.Now(), RestoredTo: restoredTo, NewKeyspaceID: newUUID(), NewIncarnation: newUUID()}
	t := restoredTo.UTC().Format(time.RFC3339)
	err = p.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("the transaction is not a PostgreSQL transaction")
		}
		qs := q.New(ptx)
		var err error
		if newest, err = newestAuditEvent(ctx, qs); err != nil {
			return fmt.Errorf("reading the newest audit event: %w", err)
		}
		if err := p.setMarker(ctx, qs, t, newest); err != nil {
			return fmt.Errorf("setting the post-restore marker: %w", err)
		}
		replicas, err := qs.JournalDeleteReplicaRows(ctx)
		if err != nil {
			return fmt.Errorf("deleting the replica rows: %w", err)
		}
		step(fmt.Sprintf("deleted %d replica rows", replicas))
		if err := qs.JournalPauseDeletions(ctx, "post-restore"); err != nil {
			return fmt.Errorf("setting the deletion pause: %w", err)
		}
		step("deletion pause set: garbage collection, the orphan sweep, retention and cap enforcement delete nothing until `quader admin maintenance resume-deletions`")
		sessions := 0
		for {
			ended, err := qs.EndAllSessions(ctx)
			if err != nil {
				return fmt.Errorf("ending sessions: %w", err)
			}
			if len(ended) == 0 {
				break
			}
			sessions += len(ended)
		}
		// The sessions that had ended before are withdrawn as well, so that no delete job one of them queued goes on (Q-AUTHZ-262).
		for {
			n, err := qs.WithdrawEndedSessions(ctx)
			if err != nil {
				return fmt.Errorf("withdrawing ended sessions: %w", err)
			}
			if n == 0 {
				break
			}
		}
		step(fmt.Sprintf("ended %d sessions", sessions))
		for _, f := range fx {
			if err := f.Apply(ctx, tx, env); err != nil {
				return fmt.Errorf("fix-up %s: %w", f.Name, err)
			}
			step("fix-up " + f.Name)
		}
		if err := qs.JournalSetRestoredAt(ctx); err != nil {
			return fmt.Errorf("setting restored_at: %w", err)
		}
		step("restored_at set: single-use CI issuers refuse subject tokens issued before the restore")
		return nil
	})
	return newest, err
}

// claimMarkers writes the incarnation the clean-up gave the database into the connections' markers (Q-BAK-133). A resumed run claims
// again, which changes nothing where a marker names it already; a failure fails the run, which is resumed here.
func (p *PostRestorer) claimMarkers(ctx context.Context, step func(string)) error {
	if p.o.ClaimMarkers == nil {
		return nil
	}
	var installation, incarnation string
	err := p.inTx(ctx, func(qs *q.Queries) error {
		for key, dst := range map[string]*string{"installation_id": &installation, "incarnation": &incarnation} {
			row, err := qs.GetSystemState(ctx, key)
			if err != nil {
				return fmt.Errorf("system_state %s: %w", key, err)
			}
			if err := json.Unmarshal(row.Value, dst); err != nil {
				return fmt.Errorf("system_state %s is not a JSON string: %w", key, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	claimed, err := p.o.ClaimMarkers(ctx, installation, incarnation)
	if err != nil {
		return fmt.Errorf("writing the new incarnation into the connections' markers: %w", err)
	}
	if len(claimed) > 0 {
		step(fmt.Sprintf("the markers of %d connections name the new incarnation: a replica of the database before the restore point is refused at its start", len(claimed)))
	}
	return nil
}

// verifyStorage reports the referenced blobs whose objects are missing (R-HA-025 step 4) and whether every copy was found in its store. A
// check that cannot run is a line, not an error: the restore is done, and the operator repeats `quader admin storage verify` after step 5.
func (p *PostRestorer) verifyStorage(ctx context.Context, step func(string)) (allThere bool) {
	if p.o.VerifyStorage == nil {
		return false
	}
	c, err := p.o.VerifyStorage(ctx)
	if err != nil {
		step(fmt.Sprintf("storage verify failed: %v; run `quader admin storage verify` before step 6", err))
		return false
	}
	step(fmt.Sprintf("storage verify: %d blobs checked, %d without object, %d of another size, %d not checked, %d items affected",
		c.Checked, c.Missing, c.SizeMismatch, c.Unchecked, c.ItemsAffected))
	for _, id := range c.Unreachable {
		step(fmt.Sprintf("storage verify: the object store of connection %s is unreachable, its copies are not checked; run `quader admin storage verify --connection %s` once it answers", id, id))
	}
	if c.Missing > 0 || c.SizeMismatch > 0 {
		step("referenced blobs without their object: repair them (step 5, `quader admin storage restore-versions` on a versioned bucket) and run `quader admin storage verify` before step 6")
	}
	return c.DamagedCopies == 0 && c.Unchecked == 0
}

// checkStorage runs the check and switches the links off unless it found every copy (storage.md Q-STOR-9110).
func (p *PostRestorer) checkStorage(ctx context.Context, step func(string)) error {
	if p.verifyStorage(ctx, step) {
		return nil
	}
	return p.linksOff(ctx, step)
}

// linksOff switches the delivery by signed links off where it was on. A failure fails the run, which is resumed here: with the links on, a
// replica would send clients to objects that are not there.
func (p *PostRestorer) linksOff(ctx context.Context, step func(string)) error {
	if p.o.LinksOff == nil {
		return nil
	}
	off, err := p.o.LinksOff(ctx)
	if err != nil {
		return fmt.Errorf("switching the delivery by signed links off: %w", err)
	}
	if off {
		step("download links switched off: not every copy was found in its object store, and a link to a missing object would answer the store's 404; downloads go through Quader. Switch them on again (Settings › Storage) once `quader admin storage verify` lists no missing copy and none not checked")
	}
	return nil
}

// reportQuarantine says when the journal has rows that could never be shipped (audit finding L4): the revocations they
// recorded cannot be replayed.
func (p *PostRestorer) reportQuarantine(ctx context.Context, step func(string)) {
	var n int64
	if err := p.inTx(ctx, func(qs *q.Queries) (err error) { n, err = qs.JournalQuarantined(ctx); return err }); err == nil && n > 0 {
		step(fmt.Sprintf("warning: %d outbox rows could not be encoded and were set aside (system_state journal_quarantined): the changes they recorded are not in the journal", n))
	}
}

func (p *PostRestorer) replay(ctx context.Context, opts backup.PostRestoreOptions, newest time.Time) (*journal.Summary, error) {
	r, err := p.o.OpenReplayer(ctx, opts.CredentialsFile)
	if err != nil {
		return nil, backup.Fail(backup.ExitPrecondition, backup.CodeJournalUnavailable, fmt.Errorf("the revocation journal cannot be opened: %w", err))
	}
	sum, err := r.Replay(ctx, journal.ReplayOptions{RestoredTo: opts.RestoredTo, Margin: p.o.Margin, Newest: &newest, WithoutKeys: opts.WithoutJournalKeys})
	var ke *journal.KeysError
	if errors.As(err, &ke) {
		return nil, backup.Fail(backup.ExitPrecondition, backup.CodeKeyRingMismatch, fmt.Errorf(
			"replaying the revocation journal: %w. The replicas stay not ready until a run of this command ends", err))
	}
	if err != nil {
		return nil, backup.Fail(backup.ExitPrecondition, backup.CodeJournalUnavailable, fmt.Errorf("replaying the revocation journal: %w", err))
	}
	return sum, nil
}

// pitrFixups selects the fix-ups of [pitrOrders]. A platform restore with none registered for an order would leave a stale
// keyspace or stale revision counters, which is worse than refusing, so it refuses.
func (p *PostRestorer) pitrFixups() ([]fixup.Fixup, error) {
	var out []fixup.Fixup
	for _, order := range pitrOrders() {
		n := 0
		for _, f := range p.o.Fixups {
			if f.Order == order {
				out = append(out, f)
				n++
			}
		}
		if n == 0 {
			return nil, backup.Failf(backup.ExitFailed, backup.CodeInternal,
				"no restore fix-up is registered for order %d: this build cannot clean up a platform restore (R-BAK-022)", order)
		}
	}
	return out, nil
}

func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
