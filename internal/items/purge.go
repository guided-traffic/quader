package items

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// The purge of the trash can (storage.md R-STOR-022, R-STOR-023, Q-STOR-859): the collection run removes the deletions whose retention has
// passed, the job trash-purge every deletion. Both go through the deletions of every repository, so a deletion that cannot be removed is
// recorded at its row, logged and left, and the purge goes on with the next one.

// purgeBatch is the number of trashed items one transaction of the purge removes; purgeOperations the number of operations one step
// reads.
const (
	purgeBatch      = 1000
	purgeOperations = 100
)

// The pause before the collection run tries a deletion again: below the time between two runs after the first failure, so that the next
// run takes it, doubled by each further one, at most a day.
const (
	purgePauseFirst = 15 * time.Minute
	purgePauseMost  = 24 * time.Hour
)

// purgePause is the pause after a deletion's failure number n, from 1.
func purgePause(n int) time.Duration {
	d := purgePauseFirst
	for ; n > 1 && d < purgePauseMost; n-- {
		d *= 2
	}
	return min(d, purgePauseMost)
}

// PurgeResult is what a purge did, the result of the job trash-purge.
type PurgeResult struct {
	// Purged is the number of files removed, or in a dry run those it would remove.
	Purged int `json:"purged"`
	// Failed is the number of deletions the purge could not remove; the trash can shows each with its reason (Q-STOR-859).
	Failed int `json:"failed"`

	failures jobs.Failures
}

// Err names the deletions that could not be removed, nil for none.
func (r PurgeResult) Err() error { return r.failures.Err() }

// PurgeExpiredTrash is the purge of the collection run (R-STOR-022, R-STOR-025): it removes the trash operations whose retention has
// passed (trashed_at before now less retentionDays, the setting in force now), oldest first, each as one: its items in transactions of at
// most purgeBatch, with the reason "purge" for the storage hooks and the whole operation as their scope, and the operation with its last
// item (Q-STOR-760). Their blobs are queued for collection by the statement trigger. One that failed is tried again after its pause. A
// dry run counts what it would purge and changes nothing. The error is what ended the purge; a deletion that failed is in the result.
func (s *Store) PurgeExpiredTrash(ctx context.Context, dryRun bool) (PurgeResult, error) {
	st, err := s.StorageSettings(ctx)
	if err != nil {
		return PurgeResult{}, err
	}
	days := int32(st.Trash.RetentionDays) //nolint:gosec // 0 to 365
	if dryRun {
		var n int64
		err := s.read(ctx, func(qs *q.Queries) error {
			n, err = qs.CountExpiredTrash(ctx, days)
			return err
		})
		return PurgeResult{Purged: int(n)}, err
	}
	return s.purgeEach(ctx, q.TrashOperationsToPurgeParams{Days: days})
}

// EmptyTrash purges every trash operation of every repository, oldest first, each as the expiry's purge removes one, also one whose next
// attempt is not due (POST /api/v1/trash-can/purge): the system's removal, counted and not recorded per file.
func (s *Store) EmptyTrash(ctx context.Context) (PurgeResult, error) {
	return s.purgeEach(ctx, q.TrashOperationsToPurgeParams{Every: true})
}

// RunTrashPurgeJob is the handler of [TrashPurgeJobKind]: it empties the trash can and reports the files it purged and the deletions it
// could not. It tried each of those, and the collection run tries them again, so the job itself is done.
func (s *Store) RunTrashPurgeJob(ctx context.Context, run *jobs.Run) error {
	res, err := s.EmptyTrash(ctx)
	if err != nil {
		return err
	}
	return run.SetResult(res)
}

// purgeEach purges the operations next names, each once: the cursor passes one that stays.
func (s *Store) purgeEach(ctx context.Context, next q.TrashOperationsToPurgeParams) (PurgeResult, error) {
	var res PurgeResult
	next.RowLimit, next.AfterID = purgeOperations, "00000000-0000-0000-0000-000000000000"
	for {
		var ops []q.TrashOperationsToPurgeRow
		if err := s.read(ctx, func(qs *q.Queries) (err error) {
			ops, err = qs.TrashOperationsToPurge(ctx, next)
			return err
		}); err != nil {
			return res, err
		}
		for _, op := range ops {
			n, err := s.purgeOperation(ctx, op)
			res.Purged += n
			if err == nil {
				continue
			}
			if !res.failures.Add(ctx, fmt.Errorf("the deletion %s of %s/%s: %w", op.ID, op.ProjectKey, op.RepoKey, err)) {
				return res, err
			}
			res.Failed++
			if err := s.purgeFailed(ctx, op, err); err != nil {
				return res, err
			}
		}
		if len(ops) < purgeOperations {
			return res, nil
		}
		last := ops[len(ops)-1]
		next.After, next.AfterAt, next.AfterID = true, last.TrashedAt, last.ID
	}
}

// maxPurgeReason bounds the stored reason of a failed purge.
const maxPurgeReason = 1000

// purgeFailed logs a deletion the purge could not remove and records why at its row, with the time of the next attempt.
func (s *Store) purgeFailed(ctx context.Context, op q.TrashOperationsToPurgeRow, cause error) error {
	code, reason := errs.CodeInternal, cause.Error()
	if e, ok := errs.As(cause); ok {
		code = e.Code
		if e.Detail != "" {
			reason = e.Detail
		}
	}
	reason = strings.ReplaceAll(strings.ToValidUTF8(reason, "?"), "\x00", "")
	if r := []rune(reason); len(r) > maxPurgeReason {
		reason = string(r[:maxPurgeReason])
	}
	n := int(op.PurgeFailures) + 1
	pause := purgePause(n)
	s.log.Error("the purge of the trash can could not remove a deletion and went on with the others",
		"repository", op.ProjectKey+"/"+op.RepoKey, "operation", op.ID, "path", op.Path, "failures", n, "nextAttemptIn", pause.String(), "code", code, "error", cause)
	return s.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		return qs.TrashPurgeFailed(ctx, q.TrashPurgeFailedParams{ID: op.ID, PauseSeconds: pause.Seconds(), Code: code, Reason: reason})
	})
}

// purgeOperation purges one operation in transactions of at most purgeBatch items and removes it with its last item. It returns the items
// purged.
func (s *Store) purgeOperation(ctx context.Context, op q.TrashOperationsToPurgeRow) (int, error) {
	repo := RepoRef{ID: op.RepoID, Name: qname.Repo{Project: op.ProjectKey, Key: op.RepoKey}, Class: op.Class, Format: op.Format}
	purged := 0
	for {
		if err := ctx.Err(); err != nil {
			return purged, err
		}
		n, more := 0, false
		err := s.run.InTx(ctx, func(tx meta.Tx) error {
			n, more = 0, false
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			batch, err := qs.TrashedItemsOfOperation(ctx, q.TrashedItemsOfOperationParams{Operation: op.ID, RowLimit: purgeBatch})
			if err != nil {
				return err
			}
			if n, err = s.purgeRows(ctx, tx, qs, repo, op.ID, batch, nil); err != nil {
				return err
			}
			if more = len(batch) == purgeBatch && n > 0; more {
				return nil
			}
			_, err = qs.DeleteEmptiedTrashOperations(ctx, []string{op.ID})
			return err
		})
		if err != nil {
			return purged, err
		}
		if purged += n; !more {
			return purged, nil
		}
	}
}
