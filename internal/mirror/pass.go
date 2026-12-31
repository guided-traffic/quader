package mirror

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/repository"
)

// A pass attempt: the claim, the discovery and the fill, the stops and the end (R-REPO-053). One pass runs in one goroutine
// that discovers and, while it fills, in as many workers as its ceiling; every write of it is conditional on the fence.

// halt says why a pass attempt stops taking new work; the first reason wins.
type halt int

const (
	haltNone     halt = iota
	haltPause         // paused, or the repository is disabled: the pass stays for the resume
	haltMode          // the mode changed, or the repository is gone: the pass is cleared
	haltOffline       // offline mode or the global switch: the pass stays, no failure
	haltBound         // the byte bound was reached: the pending names stay
	haltDeferred      // a rate-limit wait longer than LongWait: the job ends, the dispatch continues the pass
	haltFatal         // an error of the pass itself or a lost fence
	haltShutdown      // the host says the process is shutting down: the job is released, nothing is written
	haltChanged       // the version of the repository that is read stays refused: the pass stays and is due at once
	haltMoved         // the repository has another remote.url: the pass is cleared, and the next one begins from nothing
)

// counters are the counters of the pass in progress as the row holds them; skipped, the versions the plans left out, is the
// attempt's own and is not stored.
type counters struct {
	names, done, failed, items, bytes, skipped int64
}

type pass struct {
	e   *Engine
	log *slog.Logger
	res ResultSetter
	m   *repoMetrics

	id    int64
	fence Fence
	args  PassArgs
	// address is the remote.url the attempt began with: a request of the pass goes to no other one.
	address string

	// What the pass uses, set up by prepare.
	lister      discover.Lister
	admits      func(string) bool
	fingerprint []byte
	th          *throttle
	ceiling     int
	bound       *byteBound
	cancel      context.CancelFunc

	mu         sync.Mutex
	repo       repository.Repository
	settings   repository.RemoteSettings
	up         discover.Upstream // the upstream of repo, rebuilt with the admission
	state      State
	c          counters
	kind       discover.PassKind
	method     discover.Method
	done       bool // discovery has ended
	halted     halt
	err        error
	deferUntil time.Time
	deferred   map[string]time.Time
	rlEvent    bool
	usedBytes  int64
	reached    verdict // the bound that stopped the attempt
	// admitVersion is the config version of the repository document the admission and the upstream were built from; a newer snapshot
	// rebuilds both.
	admitVersion int64
	// incomplete says that discovery stopped before its end, with the reason in the state's discovery note.
	incomplete bool
	// indexNotes are the notes of the index step (readIndexes), which the first page of names carries.
	indexNotes []string
	// stored says that this attempt stored an artifact (firstStored).
	stored bool
}

// RunPass is the handler of the job mirror-pass: one attempt of the pass of the repository the arguments name. A pass
// outlives its jobs (Q-REPO-135); this attempt claims it, continues it and ends it, or stops where it was told to.
func (e *Engine) RunPass(ctx context.Context, jobID string, args json.RawMessage, res ResultSetter) error {
	var a PassArgs
	if len(args) > 0 {
		if err := json.Unmarshal(args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("mirror: the arguments of the pass: %w", err))
		}
	}
	p, skipped, err := e.begin(ctx, jobID, a, res)
	if err != nil || p == nil {
		if err == nil {
			err = res.SetResult(map[string]string{"skipped": skipped})
		}
		return err
	}
	return p.run(ctx)
}

// begin reads the repository, checks that a pass may start and claims it. skipped names why no pass started.
func (e *Engine) begin(ctx context.Context, jobID string, a PassArgs, res ResultSetter) (p *pass, skipped string, err error) {
	if err := e.o.Host.Ready(ctx); err != nil {
		// The host cannot serve passes: the job fails with the cause and the dispatch tries again (Q-ARCH-312).
		return nil, "", fmt.Errorf("mirror: the host is not ready: %w", err)
	}
	// The pass holds the repository by its id: a move changes the name (R-REPO-060), the arguments carry the name of the
	// enqueue only for the logs.
	repo, err := e.o.Repos.ByID(ctx, a.RepositoryID)
	switch {
	case err != nil && notFound(err):
		return nil, "repository_gone", nil
	case err != nil:
		return nil, "", err
	}
	rs, ok := mirrored(repo)
	switch {
	case !ok:
		if _, loaded := repo.Remote(); !loaded {
			// The stored document does not load (the snapshot disabled the repository): a pause, not a mode change (Q-REPO-191).
			return nil, "invalid_document", nil
		}
		return nil, "not_mirror", nil
	case repo.Disabled || rs.Mirror.Paused:
		return nil, "paused", nil
	}
	if _, unbounded := repository.UnboundedMirror(e.o.Catalog, repo); unbounded {
		// The bound of R-REPO-052 is checked when a pass starts, not only when the mirror is saved: a document stored under an
		// earlier rule can lack it, and such a pass would store everything the upstream offers (Q-CUR-43). The pass, if one is in
		// progress, keeps its pending names for the moment the mirror has a bound.
		return nil, "unbounded", nil
	}
	if _, ok := e.o.Host.Lister(repo.Format); !ok {
		return nil, "", fmt.Errorf("mirror: the %s format has no discovery", repo.Format)
	}
	include, exclude, err := patterns(repo)
	if err != nil {
		return nil, "", err
	}
	fence := Fence{RepoID: a.RepositoryID, JobID: jobID, Holder: e.o.Holder}
	now := e.o.Clock.Now()
	if err := e.o.Store.EnsureStates(ctx, []int64{fence.RepoID}); err != nil {
		return nil, "", err
	}
	st, ok, err := e.o.Store.State(ctx, fence.RepoID)
	if err != nil || !ok {
		return nil, "", errors.Join(err, errors.New("mirror: the repository has no state row"))
	}
	if st.RateLimitedUntil.After(now) {
		// A wait of an earlier attempt still lies ahead: nothing is sent before it is over; the dispatch continues the pass then
		// (R-REPO-054, Q-REPO-187).
		return nil, "rate_limited", nil
	}
	fp := Fingerprint(include, exclude, repo.Delivery().Fingerprint())
	kind := DecideKind(st, fp, time.Duration(rs.Mirror.FullPassIntervalSeconds)*time.Second, now, a.Full)
	if claimed, err := e.o.Store.Claim(ctx, Claim{Fence: fence, Full: a.Full, KindIfNew: kind, Now: now}); err != nil {
		return nil, "", err
	} else if !claimed {
		return nil, "repository_gone", nil
	}
	st, ok, err = e.o.Store.State(ctx, fence.RepoID)
	if err != nil || !ok {
		return nil, "", errors.Join(err, errors.New("mirror: the state row is gone after the claim"))
	}
	p = &pass{
		e: e, res: res, id: fence.RepoID, fence: fence, args: a, address: rs.URL, repo: repo, settings: rs, state: st,
		fingerprint: fp, kind: st.PassKind, method: st.PassMethod, done: st.PassDiscoveryDone, deferred: map[string]time.Time{},
		c: counters{names: st.PassNames, done: st.PassPackagesDone, failed: st.PassPackagesFailed, items: st.PassItemsStored, bytes: st.PassBytesStored},
		m: e.o.Metrics.of(repo.Name.String()),
	}
	p.log = e.o.Log.With("component", "mirror", "repository", repo.Name, "job", jobID)
	p.m.touch()
	return p, "", nil
}

// patterns returns the mirror's scope of a repository (remote.mirror.include, remote-curation.md R-CUR-017) as the include patterns of a
// pass; a remote has no exclude patterns (R-CUR-002), its delivery rules filter what the scope admits (Host.Admits).
func patterns(r repository.Repository) (include, exclude []string, err error) {
	rs, ok := r.Remote()
	if !ok {
		return nil, nil, fmt.Errorf("mirror: the remote section of %s does not read", r.Name)
	}
	return rs.Mirror.Include, nil, nil
}

// run executes the attempt and ends it.
func (p *pass) run(parent context.Context) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	p.cancel = cancel
	defer p.m.close()
	defer p.m.window(0)
	execErr := p.execute(ctx)
	if parent.Err() != nil {
		// A release at shutdown or a lost lease: nothing is written, the next job continues from the pending names.
		return context.Cause(parent)
	}
	return p.finish(parent, execErr)
}

// prepare builds what the attempt works with.
func (p *pass) prepare(ctx context.Context) error {
	var ok bool
	p.lister, ok = p.e.o.Host.Lister(p.repo.Format)
	if !ok {
		return &passError{code: CodeNotApplicable, err: fmt.Errorf("the %s format has no discovery", p.repo.Format)}
	}
	p.ceiling = p.e.background(p.settings)
	var err error
	if p.admits, p.up, err = p.build(ctx, p.repo); err != nil {
		return err
	}
	p.th = newThrottle(p.e.o.Clock, p.e.o.Jitter, p.ceiling, p.m.window)
	p.bound = newByteBound(p.e.o.Store, p.id, maxBytesOf(p.settings), p.e.o.Bounds, p.repo)
	p.admitVersion = p.repo.Version
	return nil
}

// facts names the attempt to the host.
func (p *pass) facts() Pass { return Pass{JobID: p.fence.JobID, Ceiling: p.ceiling} }

// upstream returns the upstream of the repository as the pass read it last. A request takes it when it is sent, so that one that is
// repeated goes to the stored version's (call).
func (p *pass) upstream() discover.Upstream {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.up
}

// admitFn returns the current admission check (patterns, claims, name rule).
func (p *pass) admitFn() func(string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.admits
}

// admitNow reports whether the current admission lets a name through (R-REPO-051: a name that is refused is never asked for).
func (p *pass) admitNow(name string) bool { return p.admitFn()(name) }

// isShutdown reports whether the host said the process is shutting down.
func (p *pass) isShutdown() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.halted == haltShutdown
}

// build builds what the pass takes from one version of the repository: the admission and the upstream.
func (p *pass) build(ctx context.Context, repo repository.Repository) (func(string) bool, discover.Upstream, error) {
	admits, err := p.e.o.Host.Admits(ctx, repo)
	if err != nil {
		return nil, nil, &passError{code: CodeInternal, err: err}
	}
	up, err := p.e.o.Host.Upstream(repo, p.facts())
	if err != nil {
		return nil, nil, &passError{code: CodeUpstream, err: err}
	}
	return admits, up, nil
}

// dropRefused deletes the pending rows that the current admission refuses, so that a name discovered under earlier patterns is
// never asked for (R-REPO-051, Q-REPO-188).
func (p *pass) dropRefused(ctx context.Context) error {
	admits, after := p.admitFn(), ""
	for {
		rows, err := p.e.o.Store.NextPending(ctx, p.id, p.e.o.Clock.Now(), after, pageSize)
		if err != nil {
			return &passError{code: CodeInternal, err: err}
		}
		if len(rows) == 0 {
			return nil
		}
		var refused []string
		for _, r := range rows {
			after = r.Name
			if !admits(r.Name) {
				refused = append(refused, r.Name)
			}
		}
		if err := p.e.o.Store.DropPending(ctx, p.fence, refused); err != nil {
			if errors.Is(err, ErrFenceLost) {
				return err
			}
			return &passError{code: CodeInternal, err: err}
		}
	}
}

// execute runs the steps after the claim: the offline and bound checks, then discovery and fill until the pass is done or
// halted. It returns an error of the pass itself.
func (p *pass) execute(ctx context.Context) error {
	if err := p.prepare(ctx); err != nil {
		return err
	}
	if p.state.RepoVersion != p.repo.Version && !p.confirm(ctx) {
		return nil
	}
	if p.offline() {
		p.setHalt(haltOffline, nil)
		return nil
	}
	if err := p.dropRefused(ctx); err != nil {
		return err
	}
	if p.state.BoundReached != "" {
		holds, err := p.boundHolds(ctx)
		if err != nil {
			return &passError{code: CodeInternal, err: err}
		}
		if holds {
			p.setHalt(haltBound, nil)
			return nil
		}
	}
	if !p.done {
		if err := p.beginDiscovery(ctx); err != nil {
			return err
		}
	}
	for !p.isHalted() {
		if !p.done {
			if err := p.discover(ctx); err != nil {
				return err
			}
		}
		if p.isHalted() {
			break
		}
		handled, err := p.fill(ctx)
		if err != nil {
			return err
		}
		if p.done || p.isHalted() {
			break
		}
		if handled == 0 && p.pendingFull(ctx) {
			break
		}
	}
	return nil
}

// pendingFull reports whether the pending table is at its bound with nothing a pass can take from it: names that failed three
// times stay and count, so discovery cannot go on. The attempt ends partial, with the reason in the discovery note.
func (p *pass) pendingFull(ctx context.Context) bool {
	n, err := p.e.o.Store.PendingCount(ctx, p.id)
	if err != nil || n < MaxPending {
		return false
	}
	p.mu.Lock()
	p.incomplete = true
	p.state.PassDiscoveryComplete = false
	p.state.PassDiscoveryNote = "discovery stopped: the pending names are at their bound of 10,000 and none can be taken"
	p.mu.Unlock()
	return true
}

// offline reports whether the repository or the installation is offline (R-REPO-030, R-REPO-031).
func (p *pass) offline() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.settings.Availability.Mode == repository.AvailabilityOffline || p.e.o.GlobalOffline()
}

// boundHolds reports whether a bound of an earlier pass still holds: the repository's bytes at its maxBytes, the project at its
// quota or the installation at its capacity guard's warning level. Such a pass ends at once, without an upstream request (R-REPO-052).
func (p *pass) boundHolds(ctx context.Context) (bool, error) {
	v, used, err := p.bound.admits(ctx, 0)
	if err != nil {
		return false, err
	}
	p.mu.Lock()
	p.usedBytes = used
	p.reached = v
	p.mu.Unlock()
	return v.kind != "", nil
}

// maxBytesOf is the mirror's maxBytes, 0 for none.
func maxBytesOf(rs repository.RemoteSettings) int64 {
	if rs.Mirror.MaxBytes == nil {
		return 0
	}
	return *rs.Mirror.MaxBytes
}

// setHalt records why the attempt stops taking work; the first reason wins. A fatal one cancels the work in flight.
func (p *pass) setHalt(h halt, err error) {
	p.mu.Lock()
	first := p.halted == haltNone
	if first {
		p.halted, p.err = h, err
	}
	p.mu.Unlock()
	if !first {
		return
	}
	if p.th != nil {
		p.th.halt()
	}
	if h == haltFatal && p.cancel != nil {
		p.cancel()
	}
}

func (p *pass) isHalted() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.halted != haltNone
}

// fatal stops the attempt at an error of the pass itself.
func (p *pass) fatal(err error) { p.setHalt(haltFatal, err) }

// checkStop reads the repository from the snapshot before a package and halts the attempt when it was deleted, disabled,
// paused or turned back to pull-through, or went offline (R-REPO-053 stops). It returns whether the attempt is halted.
func (p *pass) checkStop(ctx context.Context) bool {
	if p.isHalted() {
		return true
	}
	repo, err := p.e.o.Repos.ByID(ctx, p.id)
	p.apply(ctx, repo, err)
	return p.isHalted()
}

// reread reads the repository as it is stored now, for a request that was refused because the version held is not (ErrRepositoryChanged),
// and halts the attempt as checkStop does. moved is false when the version held is still the one that is read.
func (p *pass) reread(ctx context.Context, held int64) (moved bool) {
	repo, err := repository.ReadStored(ctx, p.e.o.Repos, p.id, held)
	p.apply(ctx, repo, err)
	return err == nil && repo.Version != held
}

// confirm reads the repository as it is stored where the claim found another version than the attempt was given: an update before the claim
// cleared the state for another remote.url, and one after it takes the hold (Q-REPO-131350). A replica's copy may still be older than the
// version the claim read: the attempt then ends before it asks or writes anything, and the next one is due at once. False: it is halted.
func (p *pass) confirm(ctx context.Context) bool {
	p.reread(ctx, p.repo.Version)
	if repo, _ := p.current(); repo.Version < p.state.RepoVersion {
		p.setHalt(haltChanged, nil)
	}
	return !p.isHalted()
}

// moved reports whether a repository has another remote.url than the attempt began with.
func (p *pass) moved(repo repository.Repository) bool {
	rs, ok := repo.Remote()
	return ok && rs.URL != p.address
}

// apply takes the answer of a read of the repository.
func (p *pass) apply(ctx context.Context, repo repository.Repository, err error) {
	switch {
	case err != nil && notFound(err):
		p.setHalt(haltMode, nil)
	case err != nil:
		if ctx.Err() == nil {
			p.fatal(&passError{code: CodeInternal, err: err})
		}
	default:
		p.applySnapshot(ctx, repo)
	}
}

func (p *pass) applySnapshot(ctx context.Context, repo repository.Repository) {
	rs, ok := mirrored(repo)
	switch {
	case p.moved(repo):
		p.setHalt(haltMoved, nil)
		return
	case !ok:
		if _, loaded := repo.Remote(); !loaded {
			p.setHalt(haltPause, nil)
		} else {
			p.setHalt(haltMode, nil)
		}
		return
	case repo.Disabled || rs.Mirror.Paused:
		p.setHalt(haltPause, nil)
		return
	case rs.Availability.Mode == repository.AvailabilityOffline || p.e.o.GlobalOffline():
		p.setHalt(haltOffline, nil)
		return
	}
	p.mu.Lock()
	admits, up, built := p.admits, p.up, p.admitVersion
	p.mu.Unlock()
	if repo.Version != built {
		// A newer document of the repository: the admission and the upstream are built again (R-REPO-051, Q-REPO-188, Q-REPO-8400).
		var err error
		if admits, up, err = p.build(ctx, repo); err != nil {
			if ctx.Err() == nil {
				p.fatal(err)
			}
			return
		}
	}
	p.mu.Lock()
	p.repo, p.settings, p.admits, p.up, p.admitVersion = repo, rs, admits, up, repo.Version
	p.mu.Unlock()
	if p.bound != nil {
		p.bound.set(maxBytesOf(rs), repo)
	}
}

func (p *pass) current() (repository.Repository, repository.RemoteSettings) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.repo, p.settings
}

// store reports the outcome of a write of the pass: a lost fence or any other error halts the attempt.
func (p *pass) wrote(err error) bool {
	if err == nil {
		return true
	}
	p.fatal(err)
	return false
}

func (p *pass) add(f func(*counters)) {
	p.mu.Lock()
	f(&p.c)
	p.mu.Unlock()
}
