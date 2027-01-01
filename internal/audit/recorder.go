package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// Metrics counts what the writer does (R-OPS-008): quader_audit_events_total by
// category and outcome for every event that was stored, and
// quader_audit_events_dropped_total by reason for access events that never
// reached the table. Nil in [Options] counts nothing.
type Metrics interface {
	Recorded(category string, outcome Outcome)
	Dropped(reason string)
}

// The reasons of quader_audit_events_dropped_total (R-OPS-008), which the alert QuaderAuditEventsDropped names.
const (
	// DropBufferFull: the buffer was full, because PostgreSQL did not take the batches fast enough or at all.
	DropBufferFull = "buffer_full"
	// DropRefused: the table refused the row, a data error that writing it again does not cure.
	DropRefused = "refused"
	// DropShutdown: the shutdown deadline ended before the event was written, or the event came after the writer closed.
	DropShutdown = "shutdown"
)

// DropReasons are the values of the label reason, so that every series exists from the first scrape.
var DropReasons = []string{DropBufferFull, DropRefused, DropShutdown}

type noMetrics struct{}

func (noMetrics) Recorded(string, Outcome) {}
func (noMetrics) Dropped(string)           {}

// sink stores rows and keeps the table's partitions. The PostgreSQL implementation is pgSink; tests inject their own.
type sink interface {
	write(ctx context.Context, rows []row) error
	// keepPartitions is [Store.KeepPartitions]: it creates the partitions when those of the current or the next month are
	// missing and reports whether it had to.
	keepPartitions(ctx context.Context) (created bool, err error)
}

// Options configure [New].
type Options struct {
	// DB is the main pool. Required.
	DB DB
	// Replica is the replica's name, stored in the replica column.
	Replica string
	// Log receives the log copy of every event (log: audit). Nil discards it.
	Log *slog.Logger
	// AppLog receives the writer's own messages (log: app). Nil discards them.
	AppLog *slog.Logger
	// Metrics counts events; nil counts nothing.
	Metrics Metrics
	// Config is the audit section: async_buffer, the longest line of the log copy, the two dedup windows and the
	// anonymous-denial and download switches.
	Config config.Audit
	// Now is the clock; nil means time.Now. Tests advance it.
	Now func() time.Time
}

// Batch writing, fixed by R-OPS-015: a batch every second or every 500 events.
const (
	flushEvery = time.Second
	batchMax   = 500
	// writeTimeout bounds one batch write, so a slow PostgreSQL never keeps the
	// writer from noticing the shutdown.
	writeTimeout = 15 * time.Second
	// retryMin and retryMax bound the backoff between attempts while PostgreSQL
	// is away.
	retryMin = 500 * time.Millisecond
	retryMax = 10 * time.Second
	// partitionsEvery is how often the writer makes sure that the partitions of the current and the next month exist, by
	// itself and whatever the scheduler does (R-OPS-015); partitionsRetry is the next try after a check that failed.
	partitionsEvery = time.Hour
	partitionsRetry = time.Minute
)

// Writer implements [Recorder] on PostgreSQL (R-OPS-015).
//
// Transactional events are inserted in the caller's transaction, in the last step
// before its commit. Asynchronous events are prepared on the request path (a lookup, a few string copies and a
// non-blocking channel send), then written in batches by one goroutine. While
// PostgreSQL does not answer, that goroutine keeps its batch and retries with a
// backoff; the channel fills behind it, and an event that finds it full is
// dropped from the table, written to the log and counted. Nothing on the request
// path ever waits for PostgreSQL.
//
// The same goroutine keeps the partitions of the current and the next month in
// place every hour, and at once when an insert met a missing one, so the writer
// never depends on the scheduler's audit-retention task to take an event.
type Writer struct {
	o       Options
	sink    sink
	log     *slog.Logger
	app     *slog.Logger
	metrics Metrics
	now     func() time.Time
	dedup   *deduper
	isData  func(error) bool
	// isNoPartition tells a row without its month's partition from the other data errors (postgres.IsMissingPartition).
	isNoPartition func(error) bool

	// partitionsDue is when the loop next checks the partitions; recheck asks it to check at once (a transactional insert
	// met a missing partition). Only the loop goroutine reads and writes partitionsDue and partitionsFailing.
	partitionsDue     time.Time
	partitionsFailing bool
	recheck           chan struct{}

	ch      chan row
	stop    chan struct{}
	done    chan struct{}
	started atomic.Bool
	closed  atomic.Bool

	stopCtx  context.Context //nolint:containedctx // handed to the loop through the stop channel
	finalErr error

	// lastDropWarn rate-limits the app log message of a full buffer.
	mu           sync.Mutex
	lastDropWarn time.Time
	droppedSince int
}

var _ Recorder = (*Writer)(nil)

// New returns a writer. Start must run before asynchronous events are written;
// transactional events need no start.
func New(o Options) (*Writer, error) {
	if o.DB == nil {
		return nil, errors.New("audit: the writer needs a database")
	}
	return newWriter(o, pgSink{db: o.DB}), nil
}

func newWriter(o Options, s sink) *Writer {
	if o.Config.AsyncBuffer <= 0 {
		o.Config.AsyncBuffer = 10000
	}
	if o.Config.LogLineMaxBytes <= 0 {
		o.Config.LogLineMaxBytes = 64 * config.KiB
	}
	w := &Writer{
		o: o, sink: s, log: o.Log, app: o.AppLog, metrics: o.Metrics, now: o.Now,
		ch: make(chan row, o.Config.AsyncBuffer), stop: make(chan struct{}), done: make(chan struct{}), recheck: make(chan struct{}, 1),
	}
	if w.log == nil {
		w.log = slog.New(slog.DiscardHandler)
	}
	if w.app == nil {
		w.app = slog.New(slog.DiscardHandler)
	}
	if w.metrics == nil {
		w.metrics = noMetrics{}
	}
	if w.now == nil {
		w.now = time.Now
	}
	w.isData, w.isNoPartition = postgres.IsDataError, postgres.IsMissingPartition
	w.dedup = newDeduper(o.Config, w.now)
	return w
}

// RecordTx records the event with tx, and its revocation_outbox row when its type
// is journal-flagged and the producer passed the entry. The event is checked here;
// its rows are written in the last step before the commit (meta.StageAudit). Any
// failure fails the caller's transaction: no change exists without its audit record
// (R-OPS-015). The log copy and the counter follow the commit.
func (w *Writer) RecordTx(ctx context.Context, tx meta.Tx, ev Event) error {
	return w.RecordAllTx(ctx, tx, []Event{ev})
}

var _ BatchRecorder = (*Writer)(nil)

// outboxRow is one revocation_outbox row as InsertRevocationOutbox reads it.
type outboxRow struct {
	ID    string          `json:"id"`
	At    string          `json:"at"`
	Event string          `json:"event"`
	Entry json.RawMessage `json:"entry"`
}

// RecordAllTx is RecordTx for many events of one transaction. Every event is
// checked before anything is registered, so one invalid event records none of them.
// The audit rows go in with one statement per batchMax events and the journal
// rows of the flagged ones with one statement per batch as well, so the cost of
// a change that records thousands of events (the tokens a disable revokes) is a
// handful of round trips, not one or two per event (R-OPS-015, R-HA-054).
//
// The rows are written at meta.StageAudit, after every other step before the
// commit, so an event carries the time its change took effect and a reader that
// follows the trail by time waits for the commit alone (Q-BAS-52670). Work that is
// rolled back to a savepoint takes its events with it (meta.TxState.Discard).
func (w *Writer) RecordAllTx(ctx context.Context, tx meta.Tx, evs []Event) error {
	rows, entries, err := w.checked(ctx, evs)
	if err != nil || len(rows) == 0 {
		return err
	}
	if _, ok := postgres.Unwrap(tx); !ok {
		return errNotPostgres
	}
	tx.BeforeAt(meta.StageAudit, func(ctx context.Context, tx meta.Tx) error { return w.writeTx(ctx, tx, rows, entries) })
	tx.After(func() { w.storedAll(rows) })
	return nil
}

var errNotPostgres = errors.New("audit: the transaction is not a PostgreSQL transaction")

// checked converts the events a transaction stores to rows without an ID and a time, each with its journal entry (nil for none), and
// refuses the first invalid one.
func (w *Writer) checked(ctx context.Context, evs []Event) ([]row, []json.RawMessage, error) {
	rows := make([]row, 0, len(evs))
	entries := make([]json.RawMessage, 0, len(evs))
	for _, ev := range evs {
		ev = withRun(ctx, ev)
		t, ok := Lookup(ev.Type)
		if !ok {
			return nil, nil, fmt.Errorf("%w: %q", ErrUnknownType, ev.Type)
		}
		switch t.Mode {
		case None:
			continue
		case Async:
			return nil, nil, fmt.Errorf("%w: %s is asynchronous", ErrWrongMode, t.Name)
		}
		journal, err := journalEntry(t, ev)
		if err != nil {
			return nil, nil, err
		}
		r, err := toRow(t, ev, "", time.Time{}, w.o.Replica)
		if err != nil {
			return nil, nil, err
		}
		rows = append(rows, r)
		entries = append(entries, journal)
	}
	return rows, entries, nil
}

// eventTime is the key of a transaction's slot that holds the time of its events once the first of them is written: the events of one
// transaction carry one time and sort by ID (Q-OPS-62).
type eventTime struct{}

// writeTx writes the rows and the journal rows of the flagged ones. It runs in the last step before the commit, where the IDs are made
// too, so that the time an ID carries stays close to the event's own ([Store.Get]).
func (w *Writer) writeTx(ctx context.Context, tx meta.Tx, rows []row, entries []json.RawMessage) error {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return errNotPostgres
	}
	qs := q.New(ptx)
	at, _ := tx.Value(eventTime{}).(string)
	var outbox []outboxRow
	for start := 0; start < len(rows); start += batchMax {
		batch := rows[start:min(start+batchMax, len(rows))]
		for i := range batch {
			batch[i].ID, batch[i].At = newID(w.now()), at
		}
		if err := insertBatch(ctx, qs, batch); err != nil {
			if w.isNoPartition(err) {
				w.checkPartitionsNow()
			}
			return err
		}
		if at == "" {
			at = batch[0].At
			tx.SetValue(eventTime{}, at)
		}
		for i := range batch {
			if e := entries[start+i]; e != nil {
				outbox = append(outbox, outboxRow{ID: batch[i].ID, At: batch[i].At, Event: batch[i].Action, Entry: e})
			}
		}
	}
	return insertOutbox(ctx, qs, outbox)
}

// insertOutbox inserts the journal rows, one statement per batchMax of them.
func insertOutbox(ctx context.Context, qs *q.Queries, outbox []outboxRow) error {
	for start := 0; start < len(outbox); start += batchMax {
		batch := outbox[start:min(start+batchMax, len(outbox))]
		payload, err := json.Marshal(batch)
		if err != nil {
			return fmt.Errorf("audit: %w", err)
		}
		n, err := qs.InsertRevocationOutbox(ctx, string(payload))
		if err != nil {
			return fmt.Errorf("audit: journal %s: %w", batch[0].Event, err)
		}
		if int(n) != len(batch) {
			return fmt.Errorf("audit: journal %s stored %d of %d rows", batch[0].Event, n, len(batch))
		}
	}
	return nil
}

// insertBatch inserts the rows with one statement and sets the time of each
// from what the database stored (its clock at the statement for a row without a
// time), which the journal row repeats.
func insertBatch(ctx context.Context, qs *q.Queries, batch []row) error {
	payload, err := json.Marshal(batch)
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	got, err := qs.InsertAuditEvents(ctx, string(payload))
	if err != nil {
		return fmt.Errorf("audit: insert %s: %w", batch[0].Action, err)
	}
	if len(got) != len(batch) {
		return fmt.Errorf("audit: insert %s stored %d of %d rows", batch[0].Action, len(got), len(batch))
	}
	at := make(map[string]string, len(got))
	for _, g := range got {
		at[g.ID] = g.OccurredAt.UTC().Format(time.RFC3339Nano)
	}
	for i := range batch {
		t, ok := at[batch[i].ID]
		if !ok {
			return fmt.Errorf("audit: insert %s did not return the event %s", batch[i].Action, batch[i].ID)
		}
		batch[i].At = t
	}
	return nil
}

// journalEntry applies the journal rules of R-OPS-014 and R-OPS-015: it returns
// the entry to write, nil for none, and an error for a missing required entry
// or an entry on an unflagged type. The entry is stored as its producer wrote
// it or its change is refused, never cleaned and never scrubbed: a replay acts
// on the names in it (Q-ARCH-1596, Q-OPS-5530).
func journalEntry(t EventType, ev Event) (json.RawMessage, error) {
	if len(ev.Journal) == 0 {
		if t.Journal == JournalRevocation && t.Entry == EntryRequired {
			return nil, fmt.Errorf("%w: %s", ErrJournalEntryRequired, t.Name)
		}
		return nil, nil
	}
	if t.Journal != JournalRevocation {
		return nil, fmt.Errorf("%w: %s", ErrJournalNotAllowed, t.Name)
	}
	e, err := object(ev.Journal)
	if err != nil {
		return nil, fmt.Errorf("%w: %s journal entry: %w", ErrInvalidEvent, t.Name, err)
	}
	if !storedtext.Storable(e) {
		return nil, fmt.Errorf("%w: %s journal entry: the database cannot store it", ErrInvalidEvent, t.Name)
	}
	return e, nil
}

// pgSink writes a batch with one statement in one transaction.
type pgSink struct{ db DB }

func (s pgSink) keepPartitions(ctx context.Context) (bool, error) {
	return NewStore(s.db).KeepPartitions(ctx)
}

func (s pgSink) write(ctx context.Context, rows []row) error {
	payload, err := json.Marshal(rows)
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	return s.db.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errNotPostgres
		}
		_, err := q.New(ptx).InsertAuditEvents(ctx, string(payload))
		return err
	})
}
