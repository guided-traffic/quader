package deb

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// Jobs enqueues a job in the caller's transaction; *jobs.Queue implements it.
type Jobs interface{ indexjob.Queue }

// EnqueueBuild enqueues an automatic build of the repository's changed suites in the caller's transaction, to run after delay
// (deb.index_delay for an upload, zero for a key change), on the shared frame (indexjob.Enqueue). Without a queue it does nothing.
func (s *Store) EnqueueBuild(ctx context.Context, tx meta.Tx, repoID int64, delay time.Duration) error {
	if s.o.Jobs == nil {
		return nil
	}
	return indexjob.Enqueue(ctx, tx, s.o.Jobs, IndexJobKind, repoID, delay)
}

// EnqueueReleaseDates enqueues, in the transaction of the update that switches deb.acceptExpiredReleases off, the run of the remote's job that
// judges the dates of its verified releases again (RemoteJobs.RunIndex, Q-DEB-91000), and in the periodic task's when that run ended without
// having done so (RemoteJobs.Refresh, Q-DEB-105950). Without a queue it does nothing.
func (s *Store) EnqueueReleaseDates(ctx context.Context, tx meta.Tx, repoID int64) error {
	if s.o.Jobs == nil {
		return nil
	}
	return indexjob.EnqueueDates(ctx, tx, s.o.Jobs, IndexJobKind, repoID)
}

// EnqueueVirtualBuilds enqueues, in the transaction of an update of the repository or of a claims write, the build of every virtual Debian
// repository that lists the repository as a member, or of every virtual Debian repository for a change of a global claim (R-REPO-023, R-DEB-025): a claim
// changes which member may serve a name, so the merged index changes now, not at the next periodic check. The builds coalesce on
// their key.
func (s *Store) EnqueueVirtualBuilds(ctx context.Context, tx meta.Tx, memberID int64, all bool) error {
	if s.o.Jobs == nil {
		return nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	var ids []int64
	if all {
		ids, err = qs.DebVirtualRepositories(ctx)
	} else {
		ids, err = qs.DebVirtualsOfMember(ctx, memberID)
	}
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.EnqueueBuild(ctx, tx, id, 0); err != nil {
			return err
		}
	}
	return nil
}

// EnqueueMemberVirtuals enqueues, in the transaction that commits a local repository's new generation, the build of every virtual
// Debian repository that lists it, with the delay that keeps interval (deb.virtual_index_interval) since the virtual repository's last
// build or check (R-DEB-026, Q-DEB-68, Q-DEB-174). The trigger commits with the generation or not at all: no replica that stops after the
// commit loses it, and a failure to enqueue fails the publication, which the build's job retries.
func (s *Store) EnqueueMemberVirtuals(ctx context.Context, tx meta.Tx, memberID int64, interval time.Duration) error {
	if s.o.Jobs == nil {
		return nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	ids, err := qs.DebVirtualsOfMember(ctx, memberID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		var delay time.Duration
		if interval > 0 {
			us, err := qs.DebVirtualLastBuild(ctx, id)
			if err != nil {
				return err
			}
			if us > 0 {
				delay = max(0, interval-time.Since(time.UnixMicro(us)))
			}
		}
		if err := s.EnqueueBuild(ctx, tx, id, delay); err != nil {
			return err
		}
	}
	return nil
}

// ReindexKind is the kind of the job of every build of a Debian repository's index, the automatic ones and the reindex (R-REPO-016, Q-NUGET-183). It implements api/v1.Reindexer.
func (s *Store) ReindexKind() string { return IndexJobKind }

// KeepsIndex reports that a local and a virtual Debian repository keep a job-built index of their own, the virtual one its merged and
// signed suites (R-DEB-026), which their reindex builds again; a remote serves the upstream's (R-REPO-016, Q-REPO-603, Q-REPO-681). It
// implements api/v1.OwnIndexer.
func (s *Store) KeepsIndex(r *repository.Repository) bool {
	return r.Class == repository.Local || r.Class == repository.Virtual
}

// Reindex enqueues the full build the reindex endpoint asks for on the shared frame (indexjob.Reindex, R-REPO-016, Q-ARCH-384), in the
// caller's transaction.
func (s *Store) Reindex(ctx context.Context, tx meta.Tx, repoID int64, by string) (job jobs.Job, conflict bool, err error) {
	if s.o.Jobs == nil {
		return jobs.Job{}, false, errNotBuilt("the index build queue")
	}
	return indexjob.Reindex(ctx, tx, s.o.Jobs, IndexJobKind, repoID, by)
}

// EnqueueVirtualBuilds enqueues, in the caller's transaction, a build of every virtual Debian repository that lists the remote
// repository as a member: a change of the remote's delivery rules changes what their merge keeps (R-DEB-036, Q-CUR-9). The rules'
// fingerprint is part of each suite's merge fingerprint, so the build merges again even where no member's release changed.
func EnqueueVirtualBuilds(ctx context.Context, tx meta.Tx, memberID int64) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	ids, err := qs.DebVirtualsOfMember(ctx, memberID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := jobs.EnqueueTx(ctx, tx, indexKind, indexjob.Spec(IndexJobKind, id, 0, indexjob.Args{}, nil, "")); err != nil {
			return err
		}
	}
	return nil
}
