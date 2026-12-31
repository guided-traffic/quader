package queue

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// JobCanceller cancels the job of a running row; *jobs.Queue implements it.
type JobCanceller interface {
	Cancel(ctx context.Context, id string) (ok bool, err error)
}

// Options are what a [Service] is built with.
type Options struct {
	Store Store
	// Maintenance is what the dispatch task does besides starting rows; nil runs no dispatch.
	Maintenance Maintenance
	// Settings reads the bounds at every use; nil is [DefaultSettings].
	Settings func() Settings
	// Share is the background share B of a repository (repositories-and-proxy.md R-REPO-055): no more of its rows run at once than its
	// upstream may be asked in the background, because a run above B would hold a worker's slot only to wait for a fetch slot (Q-HA-586).
	// 0 bounds nothing, and so does a nil Share.
	Share func(ctx context.Context, repoID int64) int
	// Planner expands a bulk; nil fails every bulk with catalogue_unavailable.
	Planner Planner
	// Jobs cancels the job of a running row; nil cancels only waiting rows.
	Jobs JobCanceller
	// Metrics counts the ends of rows; nil counts nothing.
	Metrics *Metrics
	// Syncs reads what a sync reads of its repository (R-CUR-027); nil: a sync runs every hour, nothing holds it and its runs leave out
	// no stored version.
	Syncs SyncRepositories
	// Decider decides whether the rules deliver a version: a sync's run leaves out what they do not deliver (Q-CUR-243), and a step
	// whose rules cannot be read queues nothing and is repeated (Q-CUR-110); nil leaves out nothing.
	Decider remotecuration.Decider
	// OnSyncRun writes what a run the dispatch started records, in the run's transaction (the event remote.download.started with the
	// actor system:download-sync, R-CUR-019); nil writes nothing.
	OnSyncRun func(ctx context.Context, tx meta.Tx, run SyncRun) error
	// Bounds are the storage bounds of the background (storage.md R-STOR-029): the repository's project at its quota, or the
	// installation at its capacity guard's warning level, for an addition of the announced size (0: unknown); it answers
	// [BoundQuota], [BoundCapacity] or "" for none. A sync's look then ends bounded and a bulk's expansion queues nothing more. nil
	// bounds nothing.
	Bounds func(ctx context.Context, repoID, size int64) (string, error)
	// Now and Jitter are the clock and the spread of the waits (a number in [0, 1)); nil: the system's.
	Now    func() time.Time
	Jitter func() float64
	Log    *slog.Logger
}

// Service is the download queue of the remote repositories (R-CUR-011).
type Service struct {
	o       Options
	clients *clientThrottle
}

var _ remotecuration.Queue = (*Service)(nil)

// New creates the service.
func New(o Options) (*Service, error) {
	if o.Store == nil {
		return nil, errors.New("queue: no store")
	}
	if o.Settings == nil {
		o.Settings = DefaultSettings
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Jitter == nil {
		o.Jitter = rand.Float64 //nolint:gosec // G404: the spread of a wait, no secret
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Service{o: o, clients: newClientThrottle()}, nil
}

// Reader is the queue's reads (the API's list, one row, one bulk).
func (s *Service) Reader() Reader { return s.o.Store }

// Metrics are the queue's counters; nil without them.
func (s *Service) Metrics() *Metrics { return s.o.Metrics }

// Queued reports whether a version has a waiting or running row, and whether the repository's waiting rows reach their bound: the
// decision on a probe asks before it charges the probe's caller (R-CUR-013).
func (s *Service) Queued(ctx context.Context, repoID int64, name, version string) (active, full bool, err error) {
	rows, err := s.o.Store.Active(ctx, repoID, name, []string{version})
	if err != nil || len(rows) > 0 {
		return len(rows) > 0, false, err
	}
	n, err := s.o.Store.Waiting(ctx, repoID)
	return false, n >= max(s.o.Settings().MaxWaiting, 1), err
}

// Settings are the bounds in force.
func (s *Service) Settings() Settings { return s.o.Settings() }

// Add queues one version (R-CUR-010, R-CUR-013) and starts it at once when its repository has a free place. A version that has a
// waiting or running row is answered by a *[QueuedError] with that row; a read of an index whose level failed within
// [IndexFailureHold] by an *[IndexFailedError] with the failed row, unless the start is the person's try again; a repository whose
// waiting rows reach the bound by a *[FullError]. tx is the caller's transaction (the audit event of the act commits with the row); nil runs one of its own.
func (s *Service) Add(ctx context.Context, tx meta.Tx, n NewRow) (Row, error) {
	var out Row
	err := s.within(ctx, tx, func(t Tx) error {
		r, err := s.add(ctx, t, n)
		out = r
		return err
	})
	return out, err
}

func (s *Service) within(ctx context.Context, tx meta.Tx, fn func(Tx) error) error {
	if tx == nil {
		return s.o.Store.InTx(ctx, fn)
	}
	return s.o.Store.Within(ctx, tx, fn)
}

func (s *Service) add(ctx context.Context, t Tx, n NewRow) (Row, error) {
	st := s.o.Settings()
	if found, err := t.LockRepository(ctx, n.RepoID); err != nil || !found {
		return Row{}, firstErr(err, ErrNotFound)
	}
	if active, err := t.Active(ctx, n.RepoID, n.Name, []string{n.Version}); err != nil {
		return Row{}, err
	} else if len(active) > 0 {
		return active[0], &QueuedError{Row: active[0]}
	}
	if n.Probe != nil && n.Probe.Index && !n.Again {
		// A read of the level that failed within the hold answers as a waiting one does: the screen shows that failure, and a lookup
		// asked again starts no other row (Q-CUR-301).
		if failed, ok, err := t.LastFailed(ctx, n.RepoID, n.Name, n.Version, s.o.Now().Add(-IndexFailureHold)); err != nil {
			return Row{}, err
		} else if ok && failed.FinishedAt != nil && failed.Probe != nil && failed.Probe.Index {
			return failed, &IndexFailedError{Row: failed, Until: failed.FinishedAt.Add(IndexFailureHold)}
		}
	}
	waiting, _, err := t.Counts(ctx, n.RepoID)
	if err != nil {
		return Row{}, err
	}
	if waiting >= max(st.MaxWaiting, 1) {
		return Row{}, &FullError{Waiting: waiting}
	}
	row, created, err := t.Insert(ctx, Row{
		RepoID: n.RepoID, Name: n.Name, Version: n.Version, Probe: n.Probe, Origin: n.Origin, BulkID: n.BulkID, RequestID: n.RequestID,
		StartedBy: n.StartedBy, Ticket: n.Ticket, MaxAttempts: st.MaxAttempts,
	})
	if err != nil {
		return Row{}, err
	}
	if !created {
		return row, &QueuedError{Row: row}
	}
	started, err := s.fill(ctx, t, n.RepoID)
	if err != nil {
		return Row{}, err
	}
	if j, ok := started[row.ID]; ok {
		row.State, row.JobID, row.Attempts = remotecuration.StateRunning, j, row.Attempts+1
	}
	return row, nil
}

func firstErr(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}

// fill starts the waiting rows of a repository whose next attempt came, as many as it has free places, in the order of R-CUR-011:
// none while an upstream's rate limit holds the repository, one at a time after it until an attempt ends it (Q-CUR-170). The caller
// holds the repository's lock. It answers the started rows' jobs by row.
func (s *Service) fill(ctx context.Context, t Tx, repoID int64) (map[string]string, error) {
	_, running, err := t.Counts(ctx, repoID)
	if err != nil {
		return nil, err
	}
	l, limited, err := t.Limit(ctx, repoID)
	if err != nil {
		return nil, err
	}
	now := s.o.Now()
	due, err := t.Due(ctx, repoID, now, limitPlaces(s.perRepository(ctx, repoID), running, l, limited, now))
	if err != nil {
		return nil, err
	}
	started := make(map[string]string, len(due))
	for _, r := range due {
		job, err := t.Start(ctx, r, now)
		if err != nil {
			return nil, err
		}
		started[r.ID] = job
	}
	return started, nil
}

// perRepository is the bound of a repository's running rows: proxy.downloads.per_repository, at most the repository's background share.
func (s *Service) perRepository(ctx context.Context, repoID int64) int {
	per := s.o.Settings().PerRepository
	if s.o.Share != nil {
		if b := s.o.Share(ctx, repoID); b > 0 {
			per = min(per, b)
		}
	}
	return per
}

// Start starts the waiting rows of a repository that may run now; the dispatch task and a retry call it.
func (s *Service) Start(ctx context.Context, repoID int64) (int, error) {
	n := 0
	err := s.o.Store.InTx(ctx, func(t Tx) error {
		if found, err := t.LockRepository(ctx, repoID); err != nil || !found {
			return err
		}
		started, err := s.fill(ctx, t, repoID)
		n = len(started)
		return err
	})
	return n, err
}

// Claim reads the row a job runs: ok is false when the row is gone or no longer runs with this job (cancelled, found orphaned and
// started again), and the job then ends without work.
func (s *Service) Claim(ctx context.Context, rowID, jobID string) (Row, bool, error) {
	r, found, err := s.o.Store.GetRow(ctx, rowID, 0)
	if err != nil || !found {
		return Row{}, false, err
	}
	return r, r.State == remotecuration.StateRunning && r.JobID == jobID, nil
}

// Finish writes the end of an attempt of a row (R-CUR-011) and, in the same transaction, starts the repository's next waiting rows
// in the place it frees; where the row ended because the upstream has the package under another name, the package's waiting rows end with
// it (skipRenamed). repo is the repository's qualified name for the metrics.
func (s *Service) Finish(ctx context.Context, row Row, jobID, repo string, res Result) (settlement, error) {
	now := s.o.Now()
	set := settle(row, res, now, s.o.Jitter())
	var skipped []remotecuration.Origin
	err := s.o.Store.InTx(ctx, func(t Tx) error {
		if found, err := t.LockRepository(ctx, row.RepoID); err != nil || !found {
			return err
		}
		if err := s.limitAfter(ctx, t, row, &set, now); err != nil {
			return err
		}
		set.Failure.Fit() // what a row keeps is bounded (R-CUR-035)
		ok, err := t.Settle(ctx, row.ID, jobID, set, res, now)
		if err != nil || !ok {
			return err
		}
		if skipped, err = skipRenamed(ctx, t, row, set, now); err != nil {
			return err
		}
		_, err = s.fill(ctx, t, row.RepoID)
		return err
	})
	if err != nil {
		return set, err
	}
	if res.Failed && res.Failure != nil {
		s.o.Metrics.failed(repo, res.Failure.Class)
	}
	switch set.State {
	case remotecuration.StateDone:
		s.o.Metrics.ended(repo, row.Origin, string(set.Outcome))
	case remotecuration.StateFailed, remotecuration.StateCancelled:
		s.o.Metrics.ended(repo, row.Origin, string(set.State))
	}
	for _, o := range skipped {
		s.o.Metrics.ended(repo, o, string(remotecuration.OutcomeSkipped))
	}
	return set, nil
}

// skipRenamed ends the waiting rows of row's package where row failed because the upstream has the package under another name now
// (R-CUR-011): each would be told the same. They end skipped with that failure, without the attempt that learned it; the open bulks of the
// package keep it whole, so that one row and the bulk say it. The current name is another choice, which the queue does not make. It
// answers the origins of the rows it ended; the caller holds the repository's lock.
func skipRenamed(ctx context.Context, t Tx, row Row, set settlement, now time.Time) ([]remotecuration.Origin, error) {
	if set.State != remotecuration.StateFailed || set.Failure.Code != errs.CodeUpstreamPackageRenamed {
		return nil, nil
	}
	f := set.Failure.Brief("")
	f.File, f.Attempt, f.At = "", 0, now
	return t.SkipWaiting(ctx, row.RepoID, row.Name, &f, set.Failure, now)
}

// limitAfter writes what the end of an attempt tells of the repository's rate limit (Q-CUR-170): a limited attempt holds the
// repository and waits for the limit's time; an attempt that the upstream answered without a limit, begun after the limit's last
// answer, ends it. The caller holds the repository's lock.
func (s *Service) limitAfter(ctx context.Context, t Tx, row Row, set *settlement, now time.Time) error {
	l, found, err := t.Limit(ctx, row.RepoID)
	if err != nil {
		return err
	}
	switch {
	case set.Limited:
		next := nextLimit(l, found, row.RepoID, *set.Failure, now, s.o.Jitter())
		set.NotBefore = next.Until
		if set.Failure.Retry != nil {
			until := next.Until
			set.Failure.Retry.At = &until // the limit holds the queue until then (R-CUR-034 held)
		}
		return t.PutLimit(ctx, next)
	case found && endsLimit(row, *set, l):
		return t.ClearLimit(ctx, row.RepoID)
	}
	return nil
}

// Limit is the upstream's rate limit that holds a repository's queue or held it last; found is false for none (R-CUR-012).
func (s *Service) Limit(ctx context.Context, repoID int64) (Limit, bool, error) {
	return s.o.Store.Limit(ctx, repoID)
}

// holdLimit records an upstream's rate limit that a step of a bulk's expansion met (Q-CUR-170): the repository's rows wait for it as
// for a row's.
func (s *Service) holdLimit(ctx context.Context, repoID int64, f remotecuration.Failure) error {
	return s.o.Store.InTx(ctx, func(t Tx) error {
		if found, err := t.LockRepository(ctx, repoID); err != nil || !found {
			return err
		}
		l, found, err := t.Limit(ctx, repoID)
		if err != nil {
			return err
		}
		return t.PutLimit(ctx, nextLimit(l, found, repoID, f, s.o.Now(), s.o.Jitter()))
	})
}

// Active implements [remotecuration.Queue].
func (s *Service) Active(ctx context.Context, repoID, name string, versions []string) (map[string]remotecuration.QueuedDownload, error) {
	id, err := parseRepoID(repoID)
	if err != nil {
		return map[string]remotecuration.QueuedDownload{}, nil //nolint:nilerr // an id of another form names no repository
	}
	rows, err := s.o.Store.Active(ctx, id, name, versions)
	if err != nil {
		return nil, err
	}
	out := make(map[string]remotecuration.QueuedDownload, len(rows))
	for _, r := range rows {
		qd := remotecuration.QueuedDownload{
			ID: r.ID, Version: r.Version, State: r.State, Origin: r.Origin, Attempts: r.Attempts, MaxAttempts: r.MaxAttempts,
		}
		if r.NotBefore != nil {
			qd.NextAttemptAt = *r.NotBefore
		}
		out[r.Version] = qd
	}
	return out, nil
}

// failedShown is how long the list of a package's versions says that a download failed (Q-CUR-306): a failed row is kept for longer, and
// a version stored after it and evicted since would otherwise read as failed.
const failedShown = 24 * time.Hour

// Failed implements [remotecuration.Queue].
func (s *Service) Failed(ctx context.Context, repoID, name string, versions []string) (map[string]remotecuration.FailedDownload, error) {
	id, err := parseRepoID(repoID)
	if err != nil {
		return map[string]remotecuration.FailedDownload{}, nil //nolint:nilerr // an id of another form names no repository
	}
	rows, err := s.o.Store.Failed(ctx, id, name, versions, s.o.Now().Add(-failedShown))
	if err != nil {
		return nil, err
	}
	out := make(map[string]remotecuration.FailedDownload, len(rows))
	for _, r := range rows {
		if r.Failure != nil && r.FinishedAt != nil {
			out[r.Version] = failedDownload(r)
		}
	}
	return out, nil
}

// failedDownload is what a failed row tells beside a version or a level.
func failedDownload(r Row) remotecuration.FailedDownload {
	out := remotecuration.FailedDownload{ID: r.ID, Origin: r.Origin, StartedBy: r.StartedBy, At: *r.FinishedAt}
	if r.Failure != nil {
		out.Failure = r.Failure.Brief("")
	}
	return out
}

// FailedIndexes answers, of the levels, those whose read of the index a start answers with [IndexFailedError] now, each with its failure
// and the time a start reads it again (remote-curation.md Q-CUR-9860).
func (s *Service) FailedIndexes(ctx context.Context, repoID int64, levels []string) (map[string]remotecuration.FailedIndex, error) {
	if len(levels) == 0 {
		return map[string]remotecuration.FailedIndex{}, nil
	}
	rows, err := s.o.Store.FailedIndexes(ctx, repoID, levels, s.o.Now().Add(-IndexFailureHold))
	if err != nil {
		return nil, err
	}
	out := make(map[string]remotecuration.FailedIndex, len(rows))
	for _, r := range rows {
		if r.FinishedAt != nil {
			out[r.Name] = remotecuration.FailedIndex{Level: r.Name, RetryAt: r.FinishedAt.Add(IndexFailureHold), FailedDownload: failedDownload(r)}
		}
	}
	return out, nil
}

// Retry makes a failed or cancelled row wait again with its attempts reset (R-CUR-012) and starts it when a place is free. A row
// of origin client becomes a download ahead of its version by the caller, charged with ticket.
func (s *Service) Retry(ctx context.Context, tx meta.Tx, repoID int64, id, caller string, ticket []byte) (Row, error) {
	var out Row
	err := s.within(ctx, tx, func(t Tx) error {
		if found, err := t.LockRepository(ctx, repoID); err != nil || !found {
			return firstErr(err, ErrNotFound)
		}
		cur, found, err := t.Get(ctx, id, repoID)
		if err != nil || !found {
			return firstErr(err, ErrNotFound)
		}
		if cur.State != remotecuration.StateFailed && cur.State != remotecuration.StateCancelled {
			return ErrNotRetryable
		}
		if active, err := t.Active(ctx, repoID, cur.Name, []string{cur.Version}); err != nil {
			return err
		} else if len(active) > 0 {
			return &QueuedError{Row: active[0]}
		}
		r, ok, err := t.Retry(ctx, id, repoID, s.o.Settings().MaxAttempts, caller, ticket)
		if err != nil || !ok {
			return firstErr(err, ErrNotRetryable)
		}
		out = r
		started, err := s.fill(ctx, t, repoID)
		if j, ok := started[r.ID]; ok {
			out.State, out.JobID, out.Attempts = remotecuration.StateRunning, j, 1
		}
		return err
	})
	return out, err
}

// RetryMatching makes every failed row of f's repository that matches its class, its bulk and the names it shows (Shown) wait again, at
// most 10,000 (R-CUR-012).
func (s *Service) RetryMatching(ctx context.Context, tx meta.Tx, f Filter) (int, error) {
	n := 0
	err := s.within(ctx, tx, func(t Tx) error {
		if found, err := t.LockRepository(ctx, f.RepoID); err != nil || !found {
			return firstErr(err, ErrNotFound)
		}
		ids, err := t.RetryMatching(ctx, f, s.o.Settings().MaxAttempts, maxRetryMatching)
		if err != nil {
			return err
		}
		n = len(ids)
		_, err = s.fill(ctx, t, f.RepoID)
		return err
	})
	return n, err
}

// maxRetryMatching bounds one POST downloads/retry (R-CUR-012).
const maxRetryMatching = 10000

// Cancel cancels a row (R-CUR-012): a waiting row at once; a running row by its job, which stops after the file it stores and ends
// the row cancelled. It answers the row as it is after the call.
func (s *Service) Cancel(ctx context.Context, tx meta.Tx, repoID int64, id string) (Row, error) {
	var out Row
	err := s.within(ctx, tx, func(t Tx) error {
		r, found, err := t.Get(ctx, id, repoID)
		if err != nil || !found {
			return firstErr(err, ErrNotFound)
		}
		out = r
		switch r.State {
		case remotecuration.StateWaiting:
			c, ok, err := t.CancelWaiting(ctx, id, repoID)
			if err != nil {
				return err
			}
			if ok {
				out = c
			}
		case remotecuration.StateRunning:
			if s.o.Jobs != nil && r.JobID != "" {
				_, err := s.o.Jobs.Cancel(ctx, r.JobID)
				return err
			}
		}
		return nil
	})
	return out, err
}

// parseRepoID reads a repository's ID as the repository model spells it.
func parseRepoID(s string) (int64, error) {
	var n int64
	if s == "" {
		return 0, errors.New("queue: empty repository id")
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errors.New("queue: repository id is not a number")
		}
		n = n*10 + int64(c-'0')
		if n < 0 {
			return 0, errors.New("queue: repository id overflows")
		}
	}
	return n, nil
}
