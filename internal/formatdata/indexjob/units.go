package indexjob

import (
	"context"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

var _ meta.Rewindable = (*pendingRaises[struct{}])(nil)

// The states of a unit (R-REPO-081, R-API-090): a unit with changes no build has published is pending, whatever its row says, unless
// its last build failed.
const (
	StatePending = "pending"
	StateCurrent = "current"
	StateFailed  = "failed"
)

// ReasonNoSigningKey is the reason of a unit whose build found no usable primary key (R-REPO-080).
const ReasonNoSigningKey = "no_signing_key"

// ReasonMemberWithheld is the reason of a virtual repository's unit whose local member's index is withheld after a restore: the member's
// next build publishes it and queues the virtual's (Q-ARCH-1534).
const ReasonMemberWithheld = "member_withheld"

// StateOf is the state a unit's row reads as: failed as stored, else pending while change exceeds built, else current.
func StateOf(stored string, change, built int64) string {
	switch {
	case stored == StateFailed:
		return StateFailed
	case change > built:
		return StatePending
	}
	return StateCurrent
}

// pollEvery is how often the wait of an index state read looks at the unit's row.
const pollEvery = 250 * time.Millisecond

// Wait reads a unit with read until its published number, the built of seqs, has reached seq, or after maxWait with the state it has
// reached: the waitFor of R-API-090. A seq above the unit's change number was given to nobody and no build publishes it, so it is
// answered at once (Q-API-628). Wait holds no transaction and reads at most every 250 ms. found is false for a unit read does not find.
func Wait[U any](ctx context.Context, read func(ctx context.Context) (U, bool, error), seqs func(U) (change, built int64), seq int64, maxWait time.Duration) (U, bool, error) {
	deadline := time.NewTimer(maxWait)
	defer deadline.Stop()
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	for {
		cur, found, err := read(ctx)
		if err != nil || !found {
			return cur, found, err
		}
		if change, built := seqs(cur); built >= seq || seq > change {
			return cur, true, nil
		}
		select {
		case <-ctx.Done():
			return cur, true, ctx.Err()
		case <-deadline.C:
			return cur, true, nil
		case <-tick.C:
		}
	}
}

var errForeignTx = errors.New("indexjob: the transaction is not one of internal/meta/postgres")

// Snapshot makes the transaction a REPEATABLE READ one, in which a build reads its units and their rows (R-REPO-081; architecture.md
// R-ARCH-019 names this file). It must run before the transaction's first query.
func Snapshot(ctx context.Context, tx meta.Tx) error {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return errForeignTx
	}
	_, err := ptx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ")
	return err
}

// MicrosTime reads a time the statements return as microseconds since the epoch; 0 is no time.
func MicrosTime(us int64) *time.Time {
	if us == 0 {
		return nil
	}
	v := time.UnixMicro(us).UTC()
	return &v
}
