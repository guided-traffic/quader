package indexjob

import (
	"context"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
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

// FailedSeq is the number a failed build of a unit is recorded under, from the unit's change and built as the build read them: the state is
// written while built is below it, so a full build says that it failed for a unit without changes too, and a newer build that published
// meanwhile keeps its state (R-REPO-081).
func FailedSeq(change, built int64) int64 { return max(change, built+1) }

// pollEvery is how often the wait of an index state read looks at the unit's row.
const pollEvery = 250 * time.Millisecond

// Due reports whether a build of a repository runs or is due within the given time.
type Due func(ctx context.Context, within time.Duration) (bool, error)

// BuildDue is the [Due] of a repository's index builds: whether a job of its key (DedupKey) runs or waits to run within the time, read in
// a short transaction of its own. A build is queued in the transaction of the change it publishes (Raiser), and a failed attempt stays the
// key's job until the last one, so without such a job nothing writes the units in that time but a build of a later change.
func BuildDue(db meta.Runner, repoID int64) Due {
	return func(ctx context.Context, within time.Duration) (due bool, err error) {
		err = db.InTx(ctx, func(tx meta.Tx) error {
			due, err = jobs.DueTx(ctx, tx, DedupKey(repoID), within)
			return err
		})
		return due, err
	}
}

// Wait reads a unit with read until one of four ends, and returns it with the state it has reached: the waitFor of R-API-090.
//
//   - Its published number, the built of facts, has reached seq.
//   - seq is above its change number: it was given to nobody and no build publishes it (Q-API-628).
//   - Its last build failed and due reports none that runs or starts before maxWait has passed (Q-API-28600). The state alone is no end: it
//     may be an earlier change's, and the queue runs a failed attempt again.
//   - maxWait has passed.
//
// Wait holds no transaction and reads at most every 250 ms. found is false for a unit read does not find.
func Wait[U any](ctx context.Context, read func(ctx context.Context) (U, bool, error), facts func(U) (change, built int64, state string), due Due, seq int64, maxWait time.Duration) (U, bool, error) {
	end := time.Now().Add(maxWait)
	deadline := time.NewTimer(maxWait)
	defer deadline.Stop()
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	for {
		cur, found, err := read(ctx)
		if err != nil || !found {
			return cur, found, err
		}
		change, built, state := facts(cur)
		if built >= seq || seq > change {
			return cur, true, nil
		}
		if state == StateFailed {
			again, err := due(ctx, time.Until(end))
			if err != nil {
				return cur, true, err
			}
			if !again {
				return read(ctx) // the last build may have published between the read and the question
			}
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
