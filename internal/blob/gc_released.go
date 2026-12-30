package blob

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/panics"
)

// The released copies (storage.md R-STOR-057, Q-STOR-543, Q-STOR-544). A copy whose delete collection never sent (its connection's
// circuit open while another connection was writable, or a connection this replica does not configure), or whose delete the store
// refused, loses its copy row and is recorded as (connection, key) in blob_released_copies, in the statement that deletes the row. Each run of collection then sends the delete of
// every record on each connection of the replica whose circuit is closed, once per record and run, before its candidates; a circuit's
// close enqueues a run when its connection has records (ReleasedSignal). The delete is claimed as the orphan sweep claims an orphan
// (a blob row in state deleting, R-STOR-026), so that an upload of the same content waits for it as for collection's own. The
// record ends when the delete succeeds; a store that refuses it keeps the record for the next run.

// ReleasedCopy is a released copy whose delete was never sent: what forget-connection lists for the operator (R-STOR-051).
type ReleasedCopy struct {
	Key        string    `json:"key"`
	SHA256     string    `json:"sha256"`
	ReleasedAt time.Time `json:"releasedAt"`
}

// releasedCopies sends the deletes of the released copies on every connection of the replica whose circuit is closed. A record is
// tried at most once per run: the connection's records are read once, in name order.
func (r *run) releasedCopies(ctx context.Context) error {
	for _, conn := range r.c.conns.List() {
		if _, rejecting := conn.Rejecting(); rejecting {
			continue // the connection's close enqueues a run
		}
		if err := r.releasedOn(ctx, conn); err != nil || r.res.Paused {
			return err
		}
	}
	return nil
}

// releasedOn works the records of one connection a page at a time. It ends early when the connection's circuit opens again.
func (r *run) releasedOn(ctx context.Context, conn *Connection) error {
	after := ""
	batch := int32(min(max(r.c.cfg.BatchSize, 1), 10_000)) //nolint:gosec // bounded by the min
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if p, err := r.paused(ctx); err != nil || p {
			r.res.Paused = p
			return err
		}
		var page []q.ReleasedCopyPageRow
		err := r.c.db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			page, err = qs.ReleasedCopyPage(ctx, q.ReleasedCopyPageParams{ConnectionID: conn.ID(), After: after, Batch: batch})
			return err
		})
		if err != nil {
			return fmt.Errorf("read the released copies of %s: %w", conn.ID(), err)
		}
		if len(page) == 0 {
			return nil
		}
		after = page[len(page)-1].ObjectKey
		claimed, err := r.claimReleased(ctx, conn, page)
		if err != nil {
			return err
		}
		stop, err := r.deleteReleased(ctx, conn, claimed)
		if err != nil || stop || len(page) < int(batch) {
			return err
		}
	}
}

// claimReleased claims the delete of each record of a page: the blob row in state deleting and the copy row of the object, as the orphan
// sweep claims an orphan. A record whose content is live again ends without a delete, since its object is the blob's now; one whose
// blob row is in state deleting waits for the next run, collection owns that row.
func (r *run) claimReleased(ctx context.Context, conn *Connection, page []q.ReleasedCopyPageRow) ([]claimedCopy, error) {
	var out []claimedCopy
	for _, rec := range page {
		var d Digest
		copy(d[:], rec.Sha256)
		start := r.c.now()
		var won bool
		err := r.c.db.InTx(ctx, func(tx meta.Tx) error {
			won = false
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			n, err := qs.SweepClaimOrphan(ctx, q.SweepClaimOrphanParams{
				Sha256: rec.Sha256, Size: rec.StoredSize, ConnectionID: conn.ID(), ObjectKey: rec.ObjectKey,
				WrittenUnix: float64(r.c.now().UnixNano()) / 1e9,
			})
			if err != nil || n > 0 {
				won = n > 0
				return err
			}
			rows, err := qs.BlobStateSize(ctx, rec.Sha256)
			if err != nil || len(rows) == 0 || rows[0].State != "live" {
				return err
			}
			return qs.EndReleasedCopy(ctx, q.EndReleasedCopyParams{ConnectionID: conn.ID(), ObjectKey: rec.ObjectKey})
		})
		if err != nil {
			return out, fmt.Errorf("claim the delete of a released copy: %w", err)
		}
		if won {
			r.claimed[d] = claim{start: start, size: rec.StoredSize}
			out = append(out, claimedCopy{d: d, conn: conn.ID(), key: rec.ObjectKey})
		}
	}
	return out, nil
}

// releasedOutcome is what the deletes of one page came to.
type releasedOutcome struct {
	done    []copyGone // deleted, or gone already
	back    []Digest   // never sent or refused: the claim is taken back, the record stays
	refused int
	stop    error // the circuit opened again, or the context ended
}

// deleteReleased sends the deletes of claimed released copies, delete_concurrency at a time, under collection's hand-over deadline. A
// delete that succeeded (a key that is gone counts) ends its record; a delete the store refused (Object Lock, a bucket policy) is
// named in a warning with the key and the store's answer, its claim is taken back and its record stays for the next run; a delete
// whose outcome is unknown keeps its claim, which collection's hand-over rules finish. stop reports that the connection's circuit
// opened again: the rest of its records wait for its next close.
func (r *run) deleteReleased(ctx context.Context, conn *Connection, claimed []claimedCopy) (stop bool, err error) {
	if len(claimed) == 0 {
		return false, nil
	}
	earliest := r.claimed[claimed[0].d].start
	for _, cp := range claimed {
		if s := r.claimed[cp.d].start; s.Before(earliest) {
			earliest = s
		}
	}
	deadline := earliest.Add(r.c.cfg.HandoverDelay - r.c.cfg.DeleteSettle)
	var out releasedOutcome
	if r.c.now().Before(deadline) {
		dctx, cancel := context.WithDeadline(ctx, deadline)
		out = r.c.sendReleased(dctx, conn, claimed)
		cancel()
	} else {
		for _, cp := range claimed {
			out.back = append(out.back, cp.d)
		}
	}
	if err := r.c.unclaimReleased(ctx, conn, out.back); err != nil {
		return false, err
	}
	for _, d := range out.back {
		delete(r.claimed, d)
	}
	r.res.ReleasedRefused += out.refused
	for _, g := range out.done {
		r.pending = append(r.pending, g)
		r.attempted = append(r.attempted, g.d)
	}
	for _, cp := range claimed {
		if !slices.Contains(out.back, cp.d) && !slices.ContainsFunc(out.done, func(g copyGone) bool { return g.d == cp.d }) {
			r.attempted = append(r.attempted, cp.d) // unknown outcome: step (5) waits for the copy row
		}
	}
	// the deletes of released copies are no blobs this run collected: they are counted apart
	deleted, reclaimed := r.res.Deleted, r.res.BytesReclaimed
	if err := r.record(ctx); err != nil {
		return false, err
	}
	n := r.res.Deleted - deleted
	r.res.Deleted, r.res.BytesReclaimed = deleted, reclaimed
	r.res.ReleasedDeleted += n
	if n > 0 {
		r.c.log.Info("collection deleted released copies on a connection that answers again", "connection", conn.ID(), "copies", n)
	}
	if out.stop != nil && ctx.Err() != nil {
		return true, ctx.Err()
	}
	return out.stop != nil, nil
}

// sendReleased deletes the objects of claimed released copies on conn.
func (c *Collector) sendReleased(ctx context.Context, conn *Connection, claimed []claimedCopy) releasedOutcome {
	var (
		out releasedOutcome
		mu  sync.Mutex
		wg  sync.WaitGroup
	)
	sem := make(chan struct{}, max(1, c.cfg.DeleteConcurrency))
	for _, cp := range claimed {
		mu.Lock()
		stopped := out.stop != nil || ctx.Err() != nil
		if stopped {
			out.back = append(out.back, cp.d) // never sent
			if out.stop == nil {
				out.stop = ctx.Err()
			}
		}
		mu.Unlock()
		if stopped {
			continue
		}
		sem <- struct{}{}
		wg.Add(1)
		var derr error
		panics.Go(c.log, "the delete of a released copy", func() { derr = conn.Objects().Delete(ctx, cp.key) }, func(p error) {
			defer func() { <-sem; wg.Done() }()
			if p != nil {
				derr = p
			}
			mu.Lock()
			defer mu.Unlock()
			switch {
			case derr == nil || errors.Is(derr, object.ErrNotFound):
				out.done = append(out.done, copyGone{d: cp.d, conn: cp.conn})
			case errors.Is(derr, object.ErrCircuitOpen):
				out.back = append(out.back, cp.d) // the guard refused it before a request left
				if out.stop == nil {
					out.stop = derr
				}
			case refusedDelete(derr):
				out.back = append(out.back, cp.d)
				out.refused++
				c.log.Warn("the store refused the delete of a released copy; its record stays for the next collection run",
					"connection", conn.ID(), "key", cp.key, "sha256", cp.d.Hex(), "error", derr)
			default:
				if ctx.Err() != nil && out.stop == nil {
					out.stop = ctx.Err()
				}
				c.log.Warn("the delete of a released copy has no known outcome; collection repeats it", "connection", conn.ID(),
					"key", cp.key, "sha256", cp.d.Hex(), "error", derr)
			}
		})
	}
	wg.Wait()
	return out
}

// refusedDelete reports a delete the store answered with a refusal (any answer that is not transient: AccessDenied of an Object Lock or
// a bucket policy, another 4xx). No such request can be applied later, so its claim can be taken back at once.
func refusedDelete(err error) bool {
	var se *object.StoreError
	return errors.As(err, &se) && se.Kind != object.KindTransient && se.Status != 0
}

// unclaimReleased takes back the claims of released copies whose delete was never sent or was refused: their blob rows and copy rows
// go, their records stay.
func (c *Collector) unclaimReleased(ctx context.Context, conn *Connection, digests []Digest) error {
	if len(digests) == 0 {
		return nil
	}
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second) // the run's context may be what ended
	defer cancel()
	err := c.db.InTx(fctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		return qs.UnclaimReleasedCopies(fctx, q.UnclaimReleasedCopiesParams{Digests: digestBytes(digests), ConnectionID: conn.ID()})
	})
	if err != nil {
		return fmt.Errorf("take back the claims of released copies: %w", err)
	}
	return nil
}

// HasReleasedCopies reports whether a connection has a released copy whose delete is still to be sent (Q-STOR-543).
func HasReleasedCopies(ctx context.Context, db DB, conn string) (bool, error) {
	var has bool
	err := db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		has, err = qs.HasReleasedCopies(ctx, conn)
		return err
	})
	return has, err
}

// ReleasedSignal enqueues a run of collection when a connection's circuit closes while the connection has released copies
// (Q-STOR-543), so that their deletes are sent when the store answers again rather than at the next scheduled run. Circuit is the
// guard's transition hook and never blocks; one goroutine looks the records up and enqueues, at most once per ReleasedSpacing.
type ReleasedSignal struct {
	db      DB
	enqueue func(ctx context.Context) error
	log     *slog.Logger
	ch      chan struct{}
	stop    context.CancelFunc
	done    sync.WaitGroup

	mu     sync.Mutex
	closed map[string]bool // the connections whose circuit closed since the last look
}

// ReleasedSpacing is the least time between two looks of one replica.
const ReleasedSpacing = time.Second

// NewReleasedSignal returns a signal that calls enqueue; Start starts it.
func NewReleasedSignal(db DB, enqueue func(ctx context.Context) error, log *slog.Logger) *ReleasedSignal {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &ReleasedSignal{db: db, enqueue: enqueue, log: log, ch: make(chan struct{}, 1), closed: map[string]bool{}}
}

// Name implements the composition root's component.
func (s *ReleasedSignal) Name() string { return "storage-released-signal" }

// Circuit is the transition hook of a connection's circuit breaker (WithGuardTransitions): a close asks for a look.
func (s *ReleasedSignal) Circuit(conn string, open bool, _ error) {
	if open {
		return
	}
	s.mu.Lock()
	s.closed[conn] = true
	s.mu.Unlock()
	select {
	case s.ch <- struct{}{}:
	default:
	}
}

// Start starts the goroutine that looks and enqueues.
func (s *ReleasedSignal) Start(ctx context.Context) error {
	ctx, s.stop = context.WithCancel(context.WithoutCancel(ctx))
	s.done.Add(1)
	go func() {
		defer s.done.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.ch:
			}
			s.look(ctx)
			t := time.NewTimer(ReleasedSpacing)
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
		}
	}()
	return nil
}

func (s *ReleasedSignal) look(ctx context.Context) {
	s.mu.Lock()
	conns := make([]string, 0, len(s.closed))
	for c := range s.closed {
		conns = append(conns, c)
	}
	clear(s.closed)
	s.mu.Unlock()
	lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for _, conn := range conns {
		has, err := HasReleasedCopies(lctx, s.db, conn)
		if err != nil {
			s.log.Warn("could not look for released copies after a circuit closed; the next scheduled collection run deletes them",
				"connection", conn, "error", err)
			continue
		}
		if !has {
			continue
		}
		if err := s.enqueue(lctx); err != nil && ctx.Err() == nil {
			s.log.Warn("could not enqueue a collection run for the released copies of a connection that answers again", "connection", conn,
				"error", err)
		}
		return // one run works every connection
	}
}

// Stop ends the goroutine; a pending look is left to the scheduled run.
func (s *ReleasedSignal) Stop(context.Context) error {
	if s.stop != nil {
		s.stop()
	}
	s.done.Wait()
	return nil
}
