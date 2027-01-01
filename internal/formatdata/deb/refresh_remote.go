package deb

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Refresh is the remote part of the periodic task deb-index-refresh (R-DEB-021, Q-DEB-33): it enqueues the deb-index job of every
// remote repository that has replaced releases past deb.by_hash_keep, or index generations whose rows no parse deleted (Q-DEB-176), under
// the key index:<repository id> that a reindex and a key change use, and so coalesces with them. It deletes nothing itself. The
// composition root hands it to [RegisterJobs] in [Handlers].
//
// It asks again for the run that judges the dates of a remote's stored releases when the last one that was asked to ended without having
// done so, whatever ended it: its attempts, a job that replaced it, a cancellation (Q-DEB-105950).
//
// The re-verification after a change of the keys is not periodic: the update that removes the fingerprints enqueues the job in its own
// transaction (R-DEB-020), and the queue retries it.
func (j *RemoteJobs) Refresh(ctx context.Context, _ *jobs.Run) error {
	var due, dates []int64
	if err := j.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if due, err = qs.DebRemoteHousekeepingDue(ctx, stamp(j.now().Add(-j.ByHashKeep))); err != nil {
			return err
		}
		if dates, err = qs.DebRemoteDatesUnjudged(ctx, q.DebRemoteDatesUnjudgedParams{Task: RefreshTaskName, Kind: IndexJobKind}); err != nil {
			return err
		}
		left, err := qs.DebRemoteGenerationsDue(ctx, q.DebRemoteGenerationsDueParams{
			StaleSeconds: parseStalled.Seconds(), KeepSeconds: parseKept.Seconds(),
		})
		for _, id := range left {
			if !slices.Contains(due, id) {
				due = append(due, id)
			}
		}
		return err
	}); err != nil {
		return err
	}
	for _, id := range due {
		if err := j.Store.o.DB.InTx(ctx, func(tx meta.Tx) error { return j.Store.EnqueueBuild(ctx, tx, id, 0) }); err != nil {
			return err
		}
	}
	for _, id := range dates {
		if err := j.Store.o.DB.InTx(ctx, func(tx meta.Tx) error { return j.Store.EnqueueReleaseDates(ctx, tx, id) }); err != nil {
			return err
		}
	}
	return nil
}
