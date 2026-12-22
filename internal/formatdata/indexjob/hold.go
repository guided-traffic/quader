package indexjob

import (
	"context"

	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The withheld indexes (Q-ARCH-1534; internal/meta/postgres/queries/index_holds.sql, migration 00343). A restore's replay writes a hold
// for each unit a file left ([Raiser.Left]), its fix-up one for each unit whose build was outstanding ([HoldPending]); the item lookup of a download reads it (indexhold.Key); the build that publishes the
// unit deletes the one it read in its snapshot ([ReadHolds], [Publish]). Nothing else writes the table.

// A backup of a repository whose index is withheld brings the hold back with the index.
func init() { tables.Register("index_holds", tables.Data, tables.Options{}) }

// Holds reads the hold of a unit for the answer that refuses it; a data port embeds it (indexhold.Port).
type Holds struct{ DB meta.Runner }

// IndexHold reports whether the index of a unit is withheld, and why its last build failed, "" when none has since.
func (h Holds) IndexHold(ctx context.Context, repoID int64, unit string) (held bool, reason string, err error) {
	err = h.DB.InTx(ctx, func(tx meta.Tx) error {
		held, reason = false, ""
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		reasons, err := qs.IndexHold(ctx, q.IndexHoldParams{RepoID: repoID, Unit: unit})
		if err == nil && len(reasons) > 0 {
			held, reason = true, reasons[0]
		}
		return err
	})
	return held, reason, err
}

// ReadHolds reads the withheld units of a repository with their tokens, in the snapshot of a build that reads the units' rows. A build
// treats a withheld unit as changed and hands its [Hold] to [Publish].
func ReadHolds(ctx context.Context, tx meta.Tx, repoID int64) (map[string]string, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	rs, err := qs.IndexHolds(ctx, repoID)
	if err != nil || len(rs) == 0 {
		return nil, err
	}
	out := make(map[string]string, len(rs))
	for _, r := range rs {
		out[r.Unit] = r.Token
	}
	return out, nil
}

// Hold is the hold of a unit as a build read it: the token of [ReadHolds], "" for a unit that was not withheld.
type Hold struct{ Unit, Token string }

// Lift deletes the hold in the transaction of the unit's publication, when it is still the one the build read: a file that left after the
// build's snapshot wrote another token, and the unit waits for the next build.
func (h Hold) Lift(ctx context.Context, tx meta.Tx, repoID int64) error {
	if h.Token == "" {
		return nil
	}
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	return qs.IndexHoldLift(ctx, q.IndexHoldLiftParams{RepoID: repoID, Unit: h.Unit, Token: h.Token})
}

// Failed records on the hold of a unit, when it has one, why its build failed; a format calls it where it records the failure on the
// unit's row.
func Failed(ctx context.Context, tx meta.Tx, repoID int64, unit, reason string) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	return qs.IndexHoldFailed(ctx, q.IndexHoldFailedParams{RepoID: repoID, Unit: unit, Reason: reason})
}

// putHolds withholds units of a repository and, where above is not nil, of the virtual repositories above it, whose stored merge names
// the same files; above raises the change sequences of the units those have.
func putHolds(ctx context.Context, tx meta.Tx, repoID int64, units []string, above func(context.Context, meta.Tx, []int64, []string) error) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	repos := []int64{repoID}
	if above != nil {
		virtuals, err := qs.IndexHoldVirtuals(ctx, repoID)
		if err != nil {
			return err
		}
		if len(virtuals) > 0 {
			if err := above(ctx, tx, virtuals, units); err != nil {
				return err
			}
			repos = append(repos, virtuals...)
		}
	}
	return qs.IndexHoldPut(ctx, q.IndexHoldPutParams{RepoIds: repos, Units: units})
}

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}
