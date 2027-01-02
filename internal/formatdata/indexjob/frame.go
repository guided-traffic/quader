package indexjob

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
)

// Timeout bounds one attempt of a build. A build holds no transaction while it renders, compresses, signs or writes blobs, and a drain
// or a crash releases or expires the job; the bound only stops a run that hangs.
const Timeout = 30 * time.Minute

// DedupKey is the key of the index job of a repository, "index:<repository id>": the key R-REPO-016 uses for a reindex.
func DedupKey(repoID int64) string { return "index:" + strconv.FormatInt(repoID, 10) }

// Args are the arguments of a format's index job (Q-ARCH-384). The zero value is an automatic build of the units whose change_seq
// exceeds their built_seq.
type Args struct {
	// Full asks for a build of every unit, also those nothing changed in (a restore's fix-up, a reindex).
	Full bool `json:"full,omitempty"`
	// Reindex says that the build was requested through the reindex endpoint (R-REPO-016). It implies Full, and it is what a second
	// request meets as 409 reindex_running while it waits or runs.
	Reindex bool `json:"reindex,omitempty"`
	// Dates asks the run over a remote repository to judge again the dates of the upstream documents it holds as verified: Debian's releases
	// once deb.acceptExpiredReleases is switched off (formats/debian.md Q-DEB-91000). A run without it leaves them, so that a document whose
	// date passes while it is stored stays served.
	Dates bool `json:"dates,omitempty"`
}

// Normalized makes Reindex imply Full.
func (a Args) Normalized() Args {
	a.Full = a.Full || a.Reindex
	return a
}

// DeclareKind declares a format's index job: the queue index, coalesced on its key, five attempts of at most [Timeout], and a wait
// for the object store that spends none of them ([WaitsForStore]): a build is queued by a change alone, so none follows one that ended
// failed. Every format
// declares its index job, because a restore's replay and fix-ups queue only declared kinds (Q-ARCH-1513); the composition root registers
// it with its handler through jobs.Registry.Register (Q-ARCH-1392).
func DeclareKind(name string) jobs.Kind {
	return jobs.DeclareKind(name, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: 5, Timeout: Timeout, Waits: WaitsForStore})
}

// Spec is the enqueue of a build of kind for a repository: after delay, with args, merged into a waiting job by merge (nil keeps the
// waiting job's arguments), created by the principal by ("" for none).
func Spec(kind string, repoID int64, delay time.Duration, args Args, merge func(json.RawMessage) (json.RawMessage, bool), by string) jobs.EnqueueSpec {
	return jobs.EnqueueSpec{
		Kind: kind, DedupKey: DedupKey(repoID), Args: args.Normalized(), Delay: delay, MergeArgs: merge,
		TargetKind: "repository", TargetKey: strconv.FormatInt(repoID, 10), CreatedBy: by,
	}
}

// Queue enqueues a job in the caller's transaction; *jobs.Queue implements it.
type Queue interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
	// Running returns the job that runs under a dedup key.
	Running(ctx context.Context, tx meta.Tx, key string) (jobs.Job, bool, error)
}

// Enqueue enqueues an automatic build of the repository's changed units in tx, to run after delay (the format's index delay for an
// upload, zero for a key change). A build that waits already is moved to the earlier run time and keeps its arguments, so a request for
// "now" never waits behind a delayed build (Q-ARCH-384); a running build is not touched and the new job waits behind it. Without a
// queue it does nothing.
func Enqueue(ctx context.Context, tx meta.Tx, q Queue, kind string, repoID int64, delay time.Duration) error {
	if q == nil {
		return nil
	}
	_, err := q.Enqueue(ctx, tx, Spec(kind, repoID, delay, Args{}, nil, ""))
	return err
}

// EnqueueDates enqueues, in tx and due at once, the run that judges the dates of a remote's verified documents again ([Args].Dates). A job
// that waits already does it beside what it was asked for. Without a queue it does nothing.
func EnqueueDates(ctx context.Context, tx meta.Tx, q Queue, kind string, repoID int64) error {
	if q == nil {
		return nil
	}
	_, err := q.Enqueue(ctx, tx, Spec(kind, repoID, 0, Args{Dates: true}, func(waiting json.RawMessage) (json.RawMessage, bool) {
		return asked(waiting, func(a *Args) { a.Dates = true })
	}, ""))
	return err
}

// asked is the arguments of a waiting job with what change asks beside them, and whether they differ. Arguments that do not decode are read
// as an automatic build's.
func asked(waiting json.RawMessage, change func(*Args)) (json.RawMessage, bool) {
	var a Args
	_ = json.Unmarshal(waiting, &a) //nolint:errcheck // arguments we wrote; a malformed one is upgraded like an automatic build
	was := a
	if change(&a); a == was {
		return waiting, false
	}
	out, _ := json.Marshal(a) //nolint:errcheck // a struct of booleans marshals
	return out, true
}

// EnqueueFull leaves each repository with one waiting full build that is due at once, in tx: a restore's fix-up, which holds no queue
// (R-BAK-022). A build of the changed units that waits already, from the backup's own jobs, is upgraded; a waiting reindex stays one.
func EnqueueFull(ctx context.Context, tx meta.Tx, kind jobs.Kind, repos []int64) error {
	upgrade := func(waiting json.RawMessage) (json.RawMessage, bool) {
		return asked(waiting, func(a *Args) { a.Full = true })
	}
	for _, id := range repos {
		// The kind of the row is the declared one.
		if _, err := jobs.EnqueueTx(ctx, tx, kind, Spec("", id, 0, Args{Full: true}, upgrade, "")); err != nil {
			return err
		}
	}
	return nil
}

// Reindex enqueues the full build the reindex endpoint asks for (R-REPO-016, Q-ARCH-384), in the caller's transaction. A build that
// waits automatically is upgraded to a full reindex and moved to now; the job it returns is that one. A reindex that meets a reindex
// that waits or runs enqueues nothing and reports the conflict with that job. A build that runs automatically does not conflict: the
// reindex waits as the one job behind it.
func Reindex(ctx context.Context, tx meta.Tx, q Queue, kind string, repoID int64, by string) (job jobs.Job, conflict bool, err error) {
	if q == nil {
		return jobs.Job{}, false, fmt.Errorf("indexjob: the %s queue is not available on this replica", kind)
	}
	// A running reindex is the one a request meets as a conflict; the key's job is looked up first because the enqueue below would
	// queue a second one behind it.
	if running, ok, err := activeReindex(ctx, tx, q, repoID); err != nil {
		return jobs.Job{}, false, err
	} else if ok {
		return running, true, nil
	}
	waitingReindex := false
	merge := func(waiting json.RawMessage) (json.RawMessage, bool) {
		return asked(waiting, func(a *Args) {
			waitingReindex = a.Reindex
			a.Full, a.Reindex = true, true
		})
	}
	res, err := q.Enqueue(ctx, tx, Spec(kind, repoID, 0, Args{Reindex: true}, merge, by))
	if err != nil {
		return jobs.Job{}, false, err
	}
	return res.Job, !res.Created && waitingReindex, nil
}

// activeReindex returns the reindex that runs for the repository, if one does.
func activeReindex(ctx context.Context, tx meta.Tx, q Queue, repoID int64) (jobs.Job, bool, error) {
	j, ok, err := q.Running(ctx, tx, DedupKey(repoID))
	if err != nil || !ok {
		return jobs.Job{}, false, err
	}
	var a Args
	_ = json.Unmarshal(j.Args, &a) //nolint:errcheck // arguments we wrote; a malformed one is no reindex
	return j, a.Reindex, nil
}

// Target reads the repository and the arguments of a run of an index job. A job that names no repository or carries arguments that
// do not decode fails permanently.
func Target(run *jobs.Run) (repoID int64, args Args, err error) {
	if len(run.Args) > 0 {
		if err := json.Unmarshal(run.Args, &args); err != nil {
			return 0, Args{}, jobs.Permanent(err)
		}
	}
	repoID, err = strconv.ParseInt(run.TargetKey, 10, 64)
	if err != nil {
		return 0, Args{}, jobs.Permanent(fmt.Errorf("indexjob: the job names no repository: %w", err))
	}
	return repoID, args.Normalized(), nil
}
