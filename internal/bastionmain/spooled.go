package bastionmain

import (
	"context"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// SpooledIDs keeps the IDs of spooled download events once (R-BAS-039, Q-BAS-546): a spool line can be delivered twice, and its
// events carry the IDs the replica gave them when it spooled them.
type SpooledIDs interface {
	// Fresh keeps ids[i] until keepUntil[i] and returns the IDs it did not hold before; only their events are recorded. The IDs are
	// distinct UUIDs.
	Fresh(ctx context.Context, ids []string, keepUntil []time.Time) (map[string]bool, error)
}

// spooledPruneInterval is how often a replica deletes the IDs past their keep_until.
const spooledPruneInterval = 10 * time.Minute

// SpooledLedger is [SpooledIDs] on the table bastion_spooled_event (00184), shared by every replica of the main installation: the
// insert of an ID decides which replica records its event, so two replicas that receive the same line at once record it once.
type SpooledLedger struct {
	db  meta.Runner
	now func() time.Time

	mu       sync.Mutex
	prunedAt time.Time
}

// NewSpooledLedger returns the ledger on db.
func NewSpooledLedger(db meta.Runner) *SpooledLedger { return &SpooledLedger{db: db, now: time.Now} }

// Fresh implements [SpooledIDs] with one statement, and now and then deletes the IDs past their time in the same transaction.
func (l *SpooledLedger) Fresh(ctx context.Context, ids []string, keepUntil []time.Time) (map[string]bool, error) {
	until := make([]string, len(keepUntil))
	for i, t := range keepUntil {
		until[i] = t.UTC().Format(time.RFC3339Nano)
	}
	prune := false
	l.mu.Lock()
	if now := l.now(); now.Sub(l.prunedAt) >= spooledPruneInterval {
		l.prunedAt, prune = now, true
	}
	l.mu.Unlock()
	fresh := map[string]bool{}
	err := l.db.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errNotPostgres
		}
		qs := q.New(ptx)
		got, err := qs.BastionSpooledEventsInsert(ctx, q.BastionSpooledEventsInsertParams{Ids: ids, KeepUntil: until})
		if err != nil {
			return err
		}
		clear(fresh)
		for _, id := range got {
			fresh[id] = true
		}
		if prune {
			_, err = qs.BastionSpooledEventsPrune(ctx)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return fresh, nil
}
