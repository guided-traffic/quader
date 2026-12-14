package deb

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
)

// Jobs enqueues a job in the caller's transaction; *jobs.Queue implements it.
type Jobs interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
	// Running returns the job that runs under a dedup key.
	Running(ctx context.Context, tx meta.Tx, key string) (jobs.Job, bool, error)
}

// IndexJobArgs are the arguments of a job of kind [IndexJobKind] (R-DEB-010, R-DEB-014, Q-ARCH-384). The zero value is an automatic
// build of the suites whose change_seq exceeds their built_seq. The index builder reads them from the job; this file only writes them.
type IndexJobArgs struct {
	// Full asks for a build of every suite, also those nothing changed in (a restore's fix-up, a reindex).
	Full bool `json:"full,omitempty"`
	// Reindex says that the build was requested through the reindex endpoint (R-REPO-016). It implies Full, and it is what a second
	// request meets as 409 reindex_running while it waits or runs.
	Reindex bool `json:"reindex,omitempty"`
}

func (a IndexJobArgs) normalized() IndexJobArgs {
	a.Full = a.Full || a.Reindex
	return a
}

// EnqueueBuild enqueues an automatic build of the repository's changed suites in the caller's transaction, to run after delay
// (deb.index_delay for an upload, zero for a key change). A build that waits already is moved to the earlier run time and keeps its
// arguments, so a request for "now" never waits behind a delayed build (Q-ARCH-384); a running build is not touched and the new job
// waits behind it. It does nothing and returns nil when no queue is configured: a process that writes no rows needing a build (the
// restore's) has none.
func (s *Store) EnqueueBuild(ctx context.Context, tx meta.Tx, repoID int64, delay time.Duration) error {
	if s.o.Jobs == nil {
		return nil
	}
	_, err := s.o.Jobs.Enqueue(ctx, tx, buildSpec(repoID, delay, IndexJobArgs{}, nil, ""))
	return err
}

// EnqueueVirtualBuilds enqueues, in the transaction of a claims write, the build of every virtual Debian repository that lists the
// repository as a member, or of every virtual Debian repository for a change of a global claim (R-REPO-023, R-DEB-025): a claim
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

func buildSpec(repoID int64, delay time.Duration, args IndexJobArgs, merge func(json.RawMessage) (json.RawMessage, bool), by string) jobs.EnqueueSpec {
	id := strconv.FormatInt(repoID, 10)
	return jobs.EnqueueSpec{
		Kind: IndexJobKind, DedupKey: IndexDedupKey(id), Args: args.normalized(), Delay: delay, MergeArgs: merge,
		TargetKind: "repository", TargetKey: id, CreatedBy: by,
	}
}

// ReindexKind is the kind of the job of every build of a Debian repository's index, the automatic ones and the reindex (R-REPO-016, Q-NUGET-183). It implements api/v1.Reindexer.
func (s *Store) ReindexKind() string { return IndexJobKind }

// IndexesVirtual reports that a virtual Debian repository keeps a job-built index of its own, its merged and signed suites (R-DEB-026),
// which its reindex merges again (R-REPO-016, Q-REPO-603). It implements api/v1.VirtualIndexer.
func (s *Store) IndexesVirtual() bool { return true }

// Reindex enqueues the full build the reindex endpoint asks for (R-REPO-016, Q-ARCH-384), in the caller's transaction. A build that
// waits automatically is upgraded to a full reindex and moved to now; the job it returns is that one. A reindex that meets a reindex
// that waits or runs enqueues nothing and reports the conflict with that job. A build that runs automatically does not conflict: the
// reindex waits as the one job behind it.
func (s *Store) Reindex(ctx context.Context, tx meta.Tx, repoID int64, by string) (job jobs.Job, conflict bool, err error) {
	if s.o.Jobs == nil {
		return jobs.Job{}, false, errNotBuilt("the index build queue")
	}
	// A running reindex is the one a request meets as a conflict; the key's job is looked up first because the enqueue below would
	// queue a second one behind it.
	if running, ok, err := s.activeReindex(ctx, tx, repoID); err != nil {
		return jobs.Job{}, false, err
	} else if ok {
		return running, true, nil
	}
	waitingReindex := false
	merge := func(waiting json.RawMessage) (json.RawMessage, bool) {
		var a IndexJobArgs
		_ = json.Unmarshal(waiting, &a) //nolint:errcheck // arguments we wrote; a malformed one is upgraded like an automatic build
		if a.Reindex {
			waitingReindex = true
			return waiting, false
		}
		out, _ := json.Marshal(IndexJobArgs{Full: true, Reindex: true}) //nolint:errcheck // a struct of two booleans marshals
		return out, true
	}
	res, err := s.o.Jobs.Enqueue(ctx, tx, buildSpec(repoID, 0, IndexJobArgs{Reindex: true}, merge, by))
	if err != nil {
		return jobs.Job{}, false, err
	}
	return res.Job, !res.Created && waitingReindex, nil
}

// activeReindex returns the reindex that runs for the repository, if one does.
func (s *Store) activeReindex(ctx context.Context, tx meta.Tx, repoID int64) (jobs.Job, bool, error) {
	j, ok, err := s.o.Jobs.Running(ctx, tx, IndexDedupKey(strconv.FormatInt(repoID, 10)))
	if err != nil || !ok {
		return jobs.Job{}, false, err
	}
	var a IndexJobArgs
	_ = json.Unmarshal(j.Args, &a) //nolint:errcheck // arguments we wrote; a malformed one is no reindex
	return j, a.Reindex, nil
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
		if _, err := jobs.EnqueueTx(ctx, tx, indexSpec(), buildSpec(id, 0, IndexJobArgs{}, nil, "")); err != nil {
			return err
		}
	}
	return nil
}
