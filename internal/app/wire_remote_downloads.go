package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/catalogue"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
	"github.com/guided-traffic/quader/internal/repository"
)

// The download queue of the remote repositories (remote-curation.md R-CUR-010 to R-CUR-013, docs/developer/remote-curation.md R4): the
// queue's service over PostgreSQL, built at its first use in every role (a web replica inserts rows and answers the API, a worker
// runs them); the job remote-download, one attempt of one row on the queue downloads; the task remote-downloads-dispatch on the queue
// dispatch (Q-ARCH-1106); the format host's port for a probe's row (R-CUR-013) and the remote engine's for a client's failed fetch
// (Q-CUR-19).

const (
	// downloadRunTimeout bounds one attempt (R-REPO-065's bound of one download, R-CUR-011).
	downloadRunTimeout = 30 * time.Minute
	// defaultDownloadsDispatchSchedule is the schedule of the task remote-downloads-dispatch: every minute (R-CUR-020).
	defaultDownloadsDispatchSchedule = "* * * * *"
)

// downloadsState is the App's part of the queue: the service and its metrics, built once.
type downloadsState struct {
	downloadsOnce sync.Once
	downloadsSvc  *queue.Service
	downloadsErr  error
}

// syncIntervalHook lowers the next runs of a repository's syncs in the transaction of a settings write that lowers
// remote.syncs.intervalSeconds (R-CUR-027), so the new interval applies at once.
type syncIntervalHook struct{}

var _ repository.Hooks = syncIntervalHook{}

// OnUpdated implements [repository.Hooks].
func (syncIntervalHook) OnUpdated(ctx context.Context, tx meta.Tx, _ repository.Caller, before, after repository.Repository) error {
	b, okB := before.Remote()
	a, okA := after.Remote()
	if !okB || !okA || a.Syncs.IntervalSeconds <= 0 || a.Syncs.IntervalSeconds >= b.Syncs.IntervalSeconds {
		return nil
	}
	return queue.LowerSyncInterval(ctx, tx, after.NumericID(), time.Duration(a.Syncs.IntervalSeconds)*time.Second)
}

// OnDelete implements [repository.Hooks]: the syncs go with the repository's row.
func (syncIntervalHook) OnDelete(context.Context, meta.Tx, repository.Caller, repository.Repository) error {
	return nil
}

// downloads returns the queue's service of the process.
func (a *App) downloads() (*queue.Service, error) {
	a.downloadsOnce.Do(func() { a.downloadsSvc, a.downloadsErr = a.buildDownloads() })
	return a.downloadsSvc, a.downloadsErr
}

func (a *App) buildDownloads() (*queue.Service, error) {
	db := a.database()
	if db == nil {
		return nil, errors.New("app: the download queue needs the database")
	}
	store := queue.NewPGStore(db, jobEnqueuer{a})
	o := queue.Options{
		Store: store, Maintenance: store, Settings: a.downloadSettings, Planner: downloadPlanner{a}, Jobs: jobCanceller{a},
		Share: a.backgroundShareOf,
		Syncs: syncRepositories{a: a, store: store}, Decider: part[deliveryRulesArea](a.parts).decider, OnSyncRun: a.syncRunEvent,
		Log: a.log.With("component", "remote-downloads"),
	}
	if svc := a.quotaService(); svc != nil { // the project's quota and the capacity guard's warning level (R-STOR-029)
		o.Bounds = func(ctx context.Context, repoID, size int64) (string, error) {
			r := a.Repositories()
			if r == nil {
				return "", nil
			}
			repo, err := r.ByID(ctx, repoID)
			if err != nil {
				return "", err
			}
			kind, _, _, err := backgroundBounds{svc}.Bound(ctx, repo, size)
			return kind, err
		}
	}
	if a.tele != nil {
		names := func(id int64) string {
			r := a.Repositories()
			if r == nil {
				return ""
			}
			repo, err := r.ByID(context.Background(), id)
			if err != nil {
				return ""
			}
			return repo.Name.String()
		}
		m, err := queue.NewMetrics(a.tele.metrics.Registry(), a.tele.metrics.Repos().Value, names)
		if err != nil {
			return nil, err
		}
		a.tele.metrics.Repos().OnForget(m.Forget)
		o.Metrics = m
	}
	return queue.New(o)
}

// backgroundShareOf is the background share B of a remote repository from the replica's snapshot (R-REPO-055), 0 for one the snapshot
// does not hold as a remote: the row's run answers that itself.
func (a *App) backgroundShareOf(ctx context.Context, repoID int64) int {
	r := a.Repositories()
	if r == nil {
		return 0
	}
	repo, err := r.ByID(ctx, repoID)
	if err != nil {
		return 0
	}
	st, ok := repo.Remote()
	if !ok {
		return 0
	}
	return proxy.BackgroundShare(st.Limits.MaxConcurrentFetches, st.Mirror.Concurrency)
}

// downloadSettings are the bounds of proxy.downloads (R-CUR-020).
func (a *App) downloadSettings() queue.Settings {
	d := a.cfg.Proxy.Downloads
	return queue.Settings{
		PerRepository: d.PerRepository, MaxWaiting: d.MaxWaitingPerRepository, MaxAttempts: d.MaxAttempts,
		DoneRetention: d.DoneRetention, FailedRetention: d.FailedRetention, ClientFailures: d.ClientFailuresPerRepository,
		MaxSyncs: d.MaxSyncsPerRepository,
	}
}

// syncRunEvent writes remote.download.started for a run of a sync the dispatch started, with the actor system:download-sync, in the
// run's transaction (R-CUR-019, R-CUR-027).
func (a *App) syncRunEvent(ctx context.Context, tx meta.Tx, run queue.SyncRun) error {
	rec := a.auditRecorder()
	name, project := "", ""
	if r := a.Repositories(); r != nil {
		if repo, err := r.ByID(ctx, run.Sync.RepoID); err == nil {
			name, project = repo.Name.String(), repo.Name.Project
		}
	}
	details, err := json.Marshal(map[string]any{
		"level": run.Sync.Level, "subject": run.Sync.Subject, "bulk": run.Bulk.ID, "sync": run.Sync.ID, "count": 0,
		"bounds": v1.SyncBounds(run.Sync),
	})
	if err != nil {
		return err
	}
	id := strconv.FormatInt(run.Sync.RepoID, 10)
	return rec.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventRemoteDownloadStarted, Actor: queue.SyncActor, Outcome: audit.Success,
		Subject: audit.Subject{Kind: "repository", ID: id, Name: name}, Repository: name, Project: project, Details: details,
	})
}

// syncRepositories is what the syncs read of their repositories (queue.SyncRepositories, R-CUR-027): remote.syncs and whether the
// repository may run from the replica's snapshot, the offline state from the remote engine where the process has one, and the
// version rows a run leaves out.
type syncRepositories struct {
	a     *App
	store *queue.PGStore
}

func (s syncRepositories) SyncState(ctx context.Context, repoID int64) (queue.SyncState, error) {
	r := s.a.Repositories()
	if r == nil {
		return queue.SyncState{}, errors.New("app: this process has no repository snapshot")
	}
	repo, err := r.ByID(ctx, repoID)
	if errs.KindOf(err) == errs.NotFound {
		return queue.SyncState{}, nil
	}
	if err != nil {
		return queue.SyncState{}, err
	}
	st, ok := repo.Remote()
	out := queue.SyncState{Found: true, Runnable: ok && !repo.Disabled, Interval: queue.DefaultSyncInterval}
	if !ok {
		return out, nil
	}
	out.Interval, out.Paused = time.Duration(st.Syncs.IntervalSeconds)*time.Second, st.Syncs.Paused
	if st.Syncs.MaxBytes != nil {
		out.MaxBytes = *st.Syncs.MaxBytes
	}
	if mh, err := (downloadPlanner{s.a}).host(); err == nil && mh.Offline(repo) {
		out.Runnable = false
	}
	return out, nil
}

// Fixed compares the package's live version rows with versions in the format's canonical form (Q-CUR-244).
func (s syncRepositories) Fixed(ctx context.Context, repoID int64, name string, versions []string) (map[string]bool, error) {
	format := ""
	if r := s.a.Repositories(); r != nil {
		if repo, err := r.ByID(ctx, repoID); err == nil {
			format = repo.Format
		}
	}
	cat := catalog.Default()
	names := []string{name}
	if n, ok := cat.NormalizeName(format, name); ok && n != name {
		names = append(names, n)
	}
	stored, err := s.store.FixedVersions(ctx, repoID, names)
	if err != nil {
		return nil, err
	}
	canon := func(v string) string {
		if c, ok := cat.CanonicalVersion(format, v); ok {
			return c
		}
		return v
	}
	held := make(map[string]bool, len(stored))
	for _, v := range stored {
		held[canon(v)] = true
	}
	out := map[string]bool{}
	for _, v := range versions {
		if held[canon(v)] {
			out[v] = true
		}
	}
	return out, nil
}

// probeMetrics are the queue's counters, which the format host counts the decisions on probes with; nil without them.
func (a *App) probeMetrics() formathost.ProbeCounter {
	svc, err := a.downloads()
	if err != nil || svc == nil {
		return nil
	}
	m := svc.Metrics()
	if m == nil {
		return nil // a nil *queue.Metrics in the interface would not be nil
	}
	return m
}

// jobEnqueuer enqueues the attempt of a row (queue.Enqueuer) on the process's job queue, read at the call.
type jobEnqueuer struct{ a *App }

func (e jobEnqueuer) Enqueue(ctx context.Context, tx meta.Tx, spec jobs.EnqueueSpec) (jobs.Result, error) {
	qu := e.a.Queue()
	if qu == nil {
		return jobs.Result{}, errors.New("app: this replica has no job queue")
	}
	return qu.Enqueue(ctx, tx, spec)
}

// jobCanceller cancels the job of a running row (queue.JobCanceller) through the process's job queue.
type jobCanceller struct{ a *App }

func (c jobCanceller) Cancel(ctx context.Context, id string) (bool, error) {
	qu := c.a.Queue()
	if qu == nil {
		return false, errors.New("app: this replica has no job queue")
	}
	_, ok, err := qu.Cancel(ctx, id)
	return ok, err
}

// downloadPlanner is the queue's planner (queue.Planner) on the mirror host of the process, which only a worker builds.
type downloadPlanner struct{ a *App }

func (p downloadPlanner) host() (*formathost.MirrorHost, error) {
	area := part[mirrorEngineArea](p.a.parts)
	if area.b == nil {
		return nil, errors.New("app: this process has no remote engine for background fetches")
	}
	return area.b.get()
}

func (p downloadPlanner) Versions(ctx context.Context, repoID int64, name string, sel queue.Selection) ([]queue.PlannedVersion, bool, error) {
	h, err := p.host()
	if err != nil {
		return nil, false, err
	}
	return h.Versions(ctx, repoID, name, sel)
}

func (p downloadPlanner) Packages(ctx context.Context, repoID int64, section, cursor string) ([]string, string, bool, error) {
	h, err := p.host()
	if err != nil {
		return nil, "", false, err
	}
	return h.Packages(ctx, repoID, section, cursor)
}

// probeDownloads is the format host's port of the queue (formathost.Downloads): a probe's row (R-CUR-013).
type probeDownloads struct{ a *App }

var _ formathost.Downloads = probeDownloads{}

func (p probeDownloads) Queued(ctx context.Context, repoID int64, name, version string) (bool, bool, error) {
	svc, err := p.a.downloads()
	if err != nil {
		return false, false, err
	}
	return svc.Queued(ctx, repoID, name, version)
}

func (p probeDownloads) AddProbe(ctx context.Context, d formathost.ProbeDownload) (bool, bool, error) {
	svc, err := p.a.downloads()
	if err != nil {
		return false, false, err
	}
	// A probe's download is the system's work, its exchanges and bytes recorded under the system as the worker reads them; the
	// ticket, when the remote has a ceiling of the probe caller's class, makes them count in that ceiling and in no budget key
	// (usage-and-limits.md R-LIM-037, Q-LIM-315).
	var ticket json.RawMessage
	if d.Ticket.CeilingOnly() {
		if ticket, err = json.Marshal(d.Ticket); err != nil {
			return false, false, err
		}
	}
	_, err = svc.Add(ctx, nil, queue.NewRow{
		RepoID: d.RepoID, Name: d.RowName(), Version: d.Version, Origin: remotecuration.OriginProbe,
		Probe: &queue.Probe{Files: d.Files, Document: d.Document, Digest: d.Digest, Download: d.Download}, Ticket: ticket,
	})
	var qe *queue.QueuedError
	var fe *queue.FullError
	switch {
	case errors.As(err, &qe):
		return false, false, nil
	case errors.As(err, &fe):
		return false, true, nil
	case err != nil:
		return false, false, err
	}
	return true, false, nil
}

// clientFailures is the remote engine's recorder of clients' failed fetches (proxy.ClientFailures, Q-CUR-19).
type clientFailures struct{ a *App }

var _ proxy.ClientFailures = clientFailures{}

func (c clientFailures) ClientFailure(ctx context.Context, repoID int64, name, version, file string, f remotecuration.Failure) {
	svc, err := c.a.downloads()
	if err != nil {
		return
	}
	svc.ClientFailure(ctx, repoID, name, version, file, f)
}

// registerDownloadJobs registers the kind remote-download (queue downloads, exclusive per row, one attempt, 30 minutes) and the task
// remote-downloads-dispatch with its kind (queue dispatch, exclusive, Q-ARCH-1106). The handlers find the queue's service and the mirror host at
// run time; only a worker and the role all claim their jobs.
func (a *App) registerDownloadJobs(r *jobs.Registry) {
	r.RegisterKind(remotecuration.KindDownload, jobs.KindSpec{
		Queue: remotecuration.QueueDownloads, DedupMode: jobs.Exclusive, MaxAttempts: 1, Timeout: downloadRunTimeout,
		Handler: a.downloadHandler(),
	})
	r.RegisterKind(remotecuration.TaskDispatch, jobs.KindSpec{
		Queue: "dispatch", DedupMode: jobs.Exclusive, MaxAttempts: 1, Handler: a.downloadsDispatchHandler(),
	})
	spec := jobs.TaskSpec{Schedule: defaultDownloadsDispatchSchedule}
	if c, ok := a.cfg.Maintenance.Tasks[remotecuration.TaskDispatch]; ok && c.Schedule != "" {
		spec.Schedule, spec.Disabled = c.Schedule, !c.Enabled
	}
	r.RegisterTask(remotecuration.TaskDispatch, spec)
}

// downloadsDispatchHandler runs the task remote-downloads-dispatch (R-CUR-011).
func (a *App) downloadsDispatchHandler() jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		svc, err := a.downloads()
		if err != nil {
			return err
		}
		res, err := svc.Dispatch(ctx, proxy.Attempts{})
		if err != nil {
			return err
		}
		return run.SetResult(res)
	}
}

// downloadHandler runs one attempt of a row (R-CUR-011) on the mirror host of the process and hands its end to the queue. A run the
// job framework releases at shutdown leaves its row running with its job, which another worker runs again; a run whose lease was
// lost leaves it to the dispatch task's orphan rule (R-CUR-021); a cancelled run ends its row cancelled; a run that reached the
// job's timeout ends its attempt with the failure class bound (downloadTimeout).
func (a *App) downloadHandler() jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var args queue.RunArgs
		if err := json.Unmarshal(run.Args, &args); err != nil {
			return jobs.Permanent(fmt.Errorf("remote download: the arguments do not parse: %w", err))
		}
		svc, err := a.downloads()
		if err != nil {
			return err
		}
		row, ok, err := svc.Claim(ctx, args.Row, run.ID)
		if err != nil || !ok {
			return err
		}
		mh, err := downloadPlanner{a}.host()
		if err != nil {
			return err
		}
		res, runErr := mh.RunDownload(ctx, row, run.ID, formathost.DownloadOptions{
			Limits: part[downloadLimitsArea](a.parts).engine, MaxBytes: int64(a.cfg.Proxy.MaxArtifactBytes),
		})
		if errors.Is(runErr, mirror.ErrShuttingDown) && ctx.Err() == nil {
			// The engine ended the fill at a part boundary because the replica drains: the job is released, not failed, and another
			// worker's run goes on from what this one staged (storage.md R-STOR-118). The worker drains in the same step as the engine.
			select {
			case <-run.Draining():
				return fmt.Errorf("%w: %w", jobs.ErrReleased, runErr)
			case <-ctx.Done():
			}
		}
		if runErr != nil {
			switch cause := context.Cause(ctx); {
			case errors.Is(cause, jobs.ErrCancelRequested):
				res.Cancelled = true
			case errors.Is(cause, jobs.ErrTimeout):
				res = downloadTimeout(ctx, row, run.ID, res)
			default:
				return runErr // released for shutdown or lease lost: the row keeps its job
			}
		}
		repo := ""
		if r := a.Repositories(); r != nil {
			if rp, err := r.ByID(context.WithoutCancel(ctx), row.RepoID); err == nil {
				repo = rp.Name.String()
			}
		}
		if _, err := svc.Finish(context.WithoutCancel(ctx), row, run.ID, repo, res); err != nil {
			return err
		}
		return run.SetResult(res)
	}
}

// downloadTimeout is the end of an attempt that reached the job's time (R-CUR-034), with its failure: Quader's bound, retried while each
// attempt stores something, the next one going on from what this one stored (the files stored are present to it). It names the run's trace
// and job (R-CUR-035). A run that waited for its turn when its time was over says that instead, and is an attempt only where it stored
// and staged nothing (R-CUR-011, queue.Result.TimedOut).
func downloadTimeout(ctx context.Context, row queue.Row, jobID string, res queue.Result) queue.Result {
	res.Failed, res.TimedOut = true, true
	if res.AwaitedTurn != nil {
		res.Failure = res.AwaitedTurn
		return res
	}
	detail := "Quader ended the download after " + downloadRunTimeout.String() + "; what it stored stays and the next attempt goes on from it."
	if !res.Progressed() {
		detail = "Quader ended the download after " + downloadRunTimeout.String() + " and it stored nothing in that time; another attempt ends the same."
	}
	res.Failure = &remotecuration.Failure{
		Class: remotecuration.ClassBound, Side: remotecuration.SideQuader, Step: remotecuration.StepBody, Code: remotecuration.CodeDownloadTimeout,
		Attempt: row.Attempts, Detail: detail, At: time.Now(), Trace: observability.RequestID(ctx), Job: jobID,
	}
	return res
}

// versionNames asks a format's formats.VersionNamer with the format's bound data port, for the lists of downloads (R-UI-283).
type versionNames struct{ a *App }

func (n versionNames) VersionNames(ctx context.Context, repo formats.RepoRef, of []formats.NameVersion) (map[formats.NameVersion]formats.VersionName, error) {
	namer, ports := formats.CapabilitiesFor(repo.Format).VersionNamer, part[formatPortsArea](n.a.parts).bindings
	if namer == nil || ports == nil {
		return nil, nil
	}
	return namer.VersionNames(ctx, ports, repo, of)
}

// remoteDownloadsAPI are the services of the download queue's operations (R-CUR-010, R-CUR-012). The decider is the delivery rules'
// over the replica's snapshot (wire_delivery_rules.go): a download ahead does not depend on the rules (R-CUR-014), only who may start
// one and each row's delivery do.
func (a *App) remoteDownloadsAPI() v1.RemoteDownloadsServices {
	svc, err := a.downloads()
	if err != nil {
		a.log.Warn("the download queue is not available; its operations answer 503", "error", err)
		return v1.RemoteDownloadsServices{}
	}
	out := v1.RemoteDownloadsServices{
		Queue: svc, Limits: part[downloadLimitsArea](a.parts).engine, Settings: a.cfg.Proxy.Downloads,
		Decider: part[deliveryRulesArea](a.parts).decider, Stored: catalogue.Stored{Runner: a.database()}, Describer: proxy.Attempts{},
		Names: versionNames{a: a},
	}
	if eng, err := a.upstreamCatalogue(); err == nil {
		out.Catalogue = eng
	}
	if p := part[identityArea](a.parts).principals; p != nil {
		out.Principals = p
	}
	return out
}
