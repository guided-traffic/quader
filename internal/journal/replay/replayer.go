package replay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
)

// AdminBindingCheck reports whether any admin role binding exists. The replay prints a warning when none is left
// (R-HA-054): the break-glass account is the way back in.
type AdminBindingCheck func(ctx context.Context, tx meta.Tx) (bool, error)

// Options configure [New].
type Options struct {
	// DB runs one transaction per entry and the one that records the summary.
	DB     meta.Runner
	Reader journal.Reader
	// Recorder writes system.restore.journal_replayed. Nil writes none (a test of the handlers alone).
	Recorder audit.Recorder
	// Notifier is handed to the handlers (journal.Env.Notifier); nil is the restore without Valkey and change log.
	Notifier journal.Notifier
	// StorageConnections are the ids of the restoring configuration's storage.connections (journal.Env.StorageConnections): the
	// replay of a destruction of storage keys skips a connection they name, and every such entry when they are empty (Q-HA-417).
	StorageConnections []string
	// LocalAdministrator is the restoring configuration's auth.break_glass.username (journal.Env.LocalAdministrator).
	LocalAdministrator string
	// Content is the item store the platform's handlers of a removal and a restore act through (journal.Env.Content, Q-STOR-792).
	Content journal.Content
	// AdminBinding fills Summary.NoAdminBinding; nil leaves it false.
	AdminBinding AdminBindingCheck
	// Newest returns the time of the newest audit event of the restored database; ok is false when there is none or the
	// database cannot say. The replay starts at the earlier of that time and the restore point given by the operator, so a
	// restore point that lies later than the database does not skip the revocations in between (audit finding L2). Nil
	// reads audit_event without what the migration, the clean-up and the restore itself wrote (Q-HA-158).
	Newest func(ctx context.Context) (t time.Time, ok bool, err error)
	Log    *slog.Logger
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Replayer is the [journal.Replayer] over the registry of [journal.Handler]s.
type Replayer struct{ o Options }

var _ journal.Replayer = (*Replayer)(nil)

// New builds a replayer.
func New(o Options) *Replayer {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Replayer{o: o}
}

// Replay lists the entries with at > RestoredTo - Margin, sorts them by at and id and applies each to the state its
// predecessors left, every entry in a transaction of its own (R-HA-054 "Replay run"). It fails closed:
//
//   - an entry whose event has no handler, an object that cannot be read or does not authenticate, and a handler that panics are
//     reported [journal.Skipped] and change nothing;
//   - an entry the key ring cannot authenticate, because it lacks the key or holds another under its ID, ends the replay before the
//     first entry with a [*journal.KeysError], unless opts.WithoutKeys names the key (Q-HA-589);
//   - an entry whose value the database refuses (SQLSTATE class 22 or 54, or not_null or check_violation) is rolled back and reported [journal.Skipped]
//     with its subject, and the replay goes on;
//   - a handler that returns an error (the database failed) ends the replay with that error; the entries applied so far
//     stay, and running the replay again reports them as already in effect;
//   - a journal that cannot be listed ends the replay with an error, because an incomplete journal is not a journal.
//
// It prints one line per entry to opts.Out, none for the entry of a handler that only records, and writes system.restore.journal_replayed with the
// counts of the outcomes and of the warnings.
func (r *Replayer) Replay(ctx context.Context, opts journal.ReplayOptions) (*journal.Summary, error) {
	from, database := opts.RestoredTo, false
	if newest, ok, err := r.newest(ctx, opts); err != nil {
		return nil, err
	} else if ok && newest.Before(from) {
		from, database = newest, true
		line(opts, fmt.Sprintf("the newest audit event of the database (%s) is older than the restore point (%s): replaying from it",
			newest.UTC().Format(time.RFC3339), opts.RestoredTo.UTC().Format(time.RFC3339)))
	}
	entries, unreadable, err := r.entries(ctx, from, opts)
	if err != nil {
		return nil, err
	}
	entries, _ = splitRecords(entries)
	sum := &journal.Summary{From: from.UTC(), FromDatabase: database, Counts: map[journal.Outcome]int{}}
	for _, u := range unreadable {
		u.Key, u.Reason = observability.Scrub(u.Key), observability.Scrub(u.Reason)
		sum.Unreadable = append(sum.Unreadable, u)
		sum.Counts[journal.Skipped]++
		line(opts, u.Line())
	}
	env := journal.Env{
		Now: r.o.Now(), RestoredTo: opts.RestoredTo, Notifier: r.o.Notifier, StorageConnections: r.o.StorageConnections,
		LocalAdministrator: r.o.LocalAdministrator, Content: r.o.Content,
	}
	surveys := r.survey(entries)
	var held groups
	for _, o := range entries {
		if w := observability.Scrub(o.Warning); w != "" {
			sum.Warnings = append(sum.Warnings, o.ID+": "+w)
			line(opts, "warning: "+strconv.Quote(o.Event)+" "+o.ID+": "+w)
		}
		o, ready := held.add(o)
		if !ready {
			continue
		}
		env.Survey = surveys[o.Event]
		res, err := r.apply(ctx, env, o)
		if err != nil {
			return sum, fmt.Errorf("journal: replaying %s %s: %w", strconv.Quote(o.Event), o.ID, err)
		}
		emit(opts, sum, withParts(o, res))
	}
	for _, res := range held.incomplete() {
		emit(opts, sum, res)
	}
	if err := r.finish(ctx, sum); err != nil {
		return sum, err
	}
	if w := journal.ClosingWarning(sum.Unreadable); w != "" {
		r.o.Log.Error("journal: the replay left objects out", "refused", journal.Refusals(sum.Unreadable), "objects", len(sum.Unreadable))
		line(opts, w)
	}
	if sum.NoAdminBinding {
		line(opts, "no enabled administrator is left (a service account that holds the role counts as one, though nobody can sign in as it): sign in with the local administrator (R-AUTH-014), then bind the admin role again or re-attach or fill the group that holds it")
	}
	return sum, nil
}

// Check reads the journal as a replay of a database restored to opts.RestoredTo would and applies nothing: it returns the objects the
// replay would leave out and the entries that are records, or the error that would stop the replay, a [*journal.KeysError] among them.
func (r *Replayer) Check(ctx context.Context, opts journal.ReplayOptions) (journal.CheckResult, error) {
	entries, bad, err := r.entries(ctx, opts.RestoredTo, opts)
	_, records := splitRecords(entries)
	return journal.CheckResult{LeftOut: bad, Records: records}, err
}

// splitRecords takes the entries of the handlers that only record out of the ones a replay applies; both keep their order.
func splitRecords(entries []journal.Object) (apply, records []journal.Object) {
	for _, o := range entries {
		if h, ok := journal.HandlerFor(o.Event); ok && h.Record {
			records = append(records, o)
		} else {
			apply = append(apply, o)
		}
	}
	return apply, records
}

// survey asks every handler that has one for its look over its entries and returns the results by event. A survey that panics is logged and
// leaves nil, which its handler takes for the careful side.
func (r *Replayer) survey(entries []journal.Object) map[string]any {
	own := map[string][]journal.Object{} // by the handler's first event, which no other handler has
	for _, o := range entries {
		if h, ok := journal.HandlerFor(o.Event); ok && h.Survey != nil {
			own[h.Events[0]] = append(own[h.Events[0]], o)
		}
	}
	out := map[string]any{}
	for first, list := range own {
		h, _ := journal.HandlerFor(first)
		res := r.surveyed(h, list)
		for _, event := range h.Events {
			out[event] = res
		}
	}
	return out
}

func (r *Replayer) surveyed(h journal.Handler, entries []journal.Object) (res any) {
	defer func() {
		if p := recover(); p != nil {
			r.o.Log.Error("journal survey panicked", "domain", h.Domain, "panic", fmt.Sprint(p))
			res = nil
		}
	}()
	return h.Survey(entries)
}

// entries reads the replay window that starts opts.Margin before from, and fails when the key ring cannot authenticate all of it.
func (r *Replayer) entries(ctx context.Context, from time.Time, opts journal.ReplayOptions) ([]journal.Object, []journal.Unreadable, error) {
	entries, bad, err := r.o.Reader.Entries(ctx, from.Add(-opts.Margin))
	if err == nil {
		err = journal.NeedKeys(bad, opts.WithoutKeys)
	}
	return entries, bad, err
}

// emit records the result of an entry and prints its lines. An entry holds what its producer wrote, and a handler names its subject by
// it or by the restored database: what leaves here, for the output and for the stored report, passes the scrubber (Q-OPS-5530).
func emit(opts journal.ReplayOptions, sum *journal.Summary, res journal.Result) {
	for _, r := range res.Flat() {
		r = scrubbed(r)
		sum.Add(r)
		line(opts, r.Line())
		if r.Note != "" {
			sum.Warnings = append(sum.Warnings, r.ID+": "+r.Note)
			line(opts, "  warning: "+r.Note)
		}
		if r.PrintsDetail() {
			line(opts, "  "+string(r.Detail))
		}
	}
}

// scrubbed returns r with its subject, its note and every string of its detail past the scrubber (R-OPS-013). A detail that is no JSON
// document is left out: it could not be scrubbed, and the report could not hold it.
func scrubbed(r journal.Result) journal.Result {
	r.Subject, r.Note = observability.Scrub(r.Subject), observability.Scrub(r.Note)
	detail, err := observability.ScrubJSON(r.Detail)
	if err != nil {
		detail = json.RawMessage(`{"detail":"left out: not a JSON document"}`)
	}
	r.Detail = detail
	return r
}

// newest returns the time of the newest audit event of the restored database: the caller's where it read it (ReplayOptions.Newest).
func (r *Replayer) newest(ctx context.Context, opts journal.ReplayOptions) (time.Time, bool, error) {
	if opts.Newest != nil {
		return *opts.Newest, !opts.Newest.IsZero(), nil
	}
	if r.o.Newest != nil {
		return r.o.Newest(ctx)
	}
	var us int64
	err := r.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return nil // not a PostgreSQL transaction (a test of the handlers): nothing to read
		}
		var err error
		us, err = q.New(ptx).JournalNewestAuditEvent(ctx)
		return err
	})
	if err != nil || us <= 0 {
		return time.Time{}, false, err
	}
	return time.UnixMicro(us).UTC(), true, nil
}

// apply runs the handler of one entry in its own transaction. A panic in a handler is an entry that cannot be replayed,
// not a restore that cannot finish: it becomes a skipped result and its transaction is rolled back.
func (r *Replayer) apply(ctx context.Context, env journal.Env, o journal.Object) (res journal.Result, err error) {
	h, ok := journal.HandlerFor(o.Event)
	if !ok {
		out := o.Result(journal.Skipped, "")
		out.Detail, _ = json.Marshal(map[string]string{"reason": "no replay handler for this event"})
		return out, nil
	}
	err = r.o.DB.InTx(ctx, func(tx meta.Tx) (txErr error) {
		defer func() {
			if p := recover(); p != nil {
				r.o.Log.Error("journal handler panicked", "event", o.Event, "id", o.ID, "domain", h.Domain, "panic", fmt.Sprint(p))
				res = o.Malformed(fmt.Sprintf("handler failed: %v", p))
				txErr = errRollback
			}
		}()
		res, txErr = h.Apply(ctx, tx, env, o)
		return txErr
	})
	if errors.Is(err, errRollback) {
		return res, nil
	}
	if code, bad := postgres.EntryValueErrorCode(err); bad {
		// The entry holds a value the database refuses (a NUL byte, a text too long, a constraint): an entry that does not fit this
		// database, not a database that failed. It rolled back with its transaction and must not stop the entries after it.
		r.o.Log.Error("journal entry refused by the database", "event", o.Event, "id", o.ID, "domain", h.Domain, "sqlstate", code)
		out := o.Malformed("the database refused a value of the entry (SQLSTATE " + code + ")")
		out.Subject = entrySubject(o)
		return out, nil
	}
	if err != nil {
		return journal.Result{}, err
	}
	res.ID, res.Event = o.ID, o.Event
	return res, nil
}

// entrySubject names what an entry is about for the line a skipped entry prints: the display member `key` or `name` of the
// entry, which the producers write. It is the entry's own claim and is printed quoted.
func entrySubject(o journal.Object) string {
	var e struct {
		Key  string `json:"key"`
		Name string `json:"name"`
	}
	if !o.Into(&e) {
		return ""
	}
	if e.Key != "" {
		return e.Key
	}
	return e.Name
}

var errRollback = fmt.Errorf("journal: entry rolled back")

// finish checks the admin binding and writes the summary event in one transaction.
func (r *Replayer) finish(ctx context.Context, sum *journal.Summary) error {
	if r.o.AdminBinding == nil && r.o.Recorder == nil {
		return nil
	}
	return r.o.DB.InTx(ctx, func(tx meta.Tx) error {
		if r.o.AdminBinding != nil {
			has, err := r.o.AdminBinding(ctx, tx)
			if err != nil {
				return err
			}
			sum.NoAdminBinding = !has
		}
		if r.o.Recorder == nil {
			return nil
		}
		c, refused := sum.Counts, journal.Refusals(sum.Unreadable)
		unreadable := len(sum.Unreadable)
		for _, n := range refused {
			unreadable -= n
		}
		details := map[string]any{
			"applied": c[journal.Applied], "alreadyInEffect": c[journal.AlreadyInEffect], "subjectUnknown": c[journal.SubjectUnknown],
			"skipped": c[journal.Skipped], "suspended": c[journal.Suspended], "unreadable": unreadable, "warnings": len(sum.Warnings),
		}
		if refused != nil {
			details["refused"] = refused
		}
		return r.o.Recorder.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventJournalReplayed, Outcome: audit.Success,
			Actor:   audit.Actor{Kind: "system", Name: "restore"},
			Details: mustJSON(details),
		})
	})
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func line(opts journal.ReplayOptions, s string) {
	if opts.Out != nil {
		_, _ = fmt.Fprintln(opts.Out, s)
	}
}
