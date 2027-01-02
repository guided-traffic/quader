package proxy

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/hopmark"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/proxy/invalidation"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/uploads"
	"github.com/guided-traffic/quader/internal/vuln/enforce"
)

// CacheMetadataBytes is the name of the registered cache of the bytes of metadata
// documents by blob digest (R-REPO-025).
const CacheMetadataBytes = "proxy_metadata_bytes"

// ItemStore is the part of the item store the engine uses; *items.Store implements
// it. The engine commits a fetched artifact through the same commit as an upload
// (R-REPO-025), with the origin fill.
type ItemStore interface {
	Spool(ctx context.Context, body io.Reader, o items.IngestOptions) (*items.Spooled, error)
	Commit(ctx context.Context, spec items.CommitSpec) (items.CommitResult, error)
	// LinkIn links a file to a blob inside the transaction of a fill (Prepared.Aliases).
	LinkIn(ctx context.Context, tx meta.Tx, spec items.CommitSpec, d blob.Digests) (items.CommitResult, error)
	// CommitLinked commits a file with the content of a stored blob, with no body and no object write (a shared artifact, Q-OCI-280).
	CommitLinked(ctx context.Context, spec items.CommitSpec, d blob.Digests) (items.CommitResult, error)
	Live(ctx context.Context, repo items.RepoRef, path string) (items.Item, bool, error)
	// Usable looks for the object of an item marked missing again, at most once per interval and blob (Q-STOR-153).
	Usable(ctx context.Context, it items.Item) (items.Item, error)
}

// BlobStore is the part of the blob store the engine uses; *blob.Store implements
// it. A metadata document is committed as a blob whose reference is its cache entry
// (R-REPO-025: "Metadata documents are cache entries only; their bytes are blobs").
type BlobStore interface {
	Commit(ctx context.Context, sp *blob.Spooled, link blob.LinkFunc) (blob.CommitResult, error)
	Open(ctx context.Context, d blob.Digest, size int64, o blob.OpenOptions) (io.ReadCloser, error)
	// RecheckMissing looks for the object of a blob marked missing again, at most once per interval and blob (Q-STOR-153).
	RecheckMissing(ctx context.Context, d blob.Digest, size int64) bool
}

// Clients returns the HTTP client of a remote repository; *upstream.Clients
// implements it.
type Clients interface {
	For(ctx context.Context, r repository.Repository, s repository.RemoteSettings) (*upstream.Client, error)
}

// Notifier attaches a change of a change area to the writing transaction;
// *cluster.Changes implements it.
type Notifier interface {
	Notify(tx meta.Tx, area string, version int, payload any) error
}

// Options configure [New].
// FillGuard decides a cache fill before its upstream is asked (storage.md R-STOR-029); *quota.Service implements it.
type FillGuard interface {
	AdmitFill(ctx context.Context) error
}

type Options struct {
	// ClientFailures records a client's failed fetch as a row of the repository's download queue (remote-curation.md R-CUR-011,
	// Q-CUR-19); nil records none.
	ClientFailures ClientFailures
	// Downloads sees every download of an artifact's body from an upstream (operations-and-observability.md R-OPS-049); nil sees none.
	// The engines of one process share one tracker.
	Downloads DownloadTracker
	// Capacity is the capacity guard of the installation's storage (storage.md R-STOR-029, *quota.Service): a client's cache miss of an
	// artifact is refused with 507 quota_exceeded before its upstream is asked while the stored bytes are at the guard's refusal
	// level; what is cached is still served. nil refuses none.
	Capacity FillGuard
	// HopMark is the installation's loop mark (repositories-and-proxy.md R-REPO-025): a request whose client request carries it
	// came back from a remote's upstream, and its fetch is refused before it joins a flight; nil refuses none.
	HopMark *hopmark.Self
	// Detach gives the context of a fetch that outlives its request what is the flight's own in place of what belongs to the request:
	// its ticket of the replica's memory guard, to which the format's reads charge their work (architecture.md Q-ARCH-1566). end is
	// called when the flight has ended, however it ended. Optional.
	Detach func(context.Context) (_ context.Context, end func())
	Runner meta.Runner
	Items  ItemStore
	Blobs  BlobStore
	// Catalog is the format catalog, whose presets say which fetched address every reader may be told; nil is catalog.Default.
	Catalog *catalog.Registry
	// Spool is the replica's spool, which holds a fill whole (storage.md R-STOR-114): an item whose announced length it can never
	// hold is refused before its first byte, unless the stager stages it (R-STOR-118), and it keeps the window a staged one is read from.
	// Nil checks nothing before the body, which the spool still refuses as it arrives, and keeps no window.
	Spool *blob.Spool
	// Stager stages an artifact larger than one part in the object store, so the spool holds a part of it at a time (storage.md
	// R-STOR-118); nil spools every fill whole.
	Stager Stager
	// Flights is the cross-replica lock; nil is a replica without Valkey, which
	// fetches under its in-process single-flight only.
	Flights kv.FlightLock
	// Negatives is the Valkey side of the negative cache; nil keeps the L1 alone.
	Negatives kv.NegativeStore
	// Pace hands out the turns of the paced upstream hosts (R-REPO-3270); nil keeps them in this process, divided by Replicas.
	Pace *kv.Pace
	// Lookups counts a negative entry the reader refused; *kv.Valkey. Optional.
	Lookups LookupCounter
	Changes Notifier
	// Signals carries the signal mirror_yield (R-REPO-055): the engine raises it when a client fetch waits for a slot and
	// pre-empts its background fetches when it receives it. Nil is a replica without the signal path: it raises none and
	// yields to client fetches of its own process only.
	Signals Signals
	Clients Clients
	// Invalid answers whether an invalidation covers an entry (R-REPO-045); nil
	// treats every entry as valid.
	Invalid invalidation.Matcher
	Caches  *cache.Registry
	// Replicas is the number of live replicas that fill client misses, the n of
	// R-REPO-040: the replicas of packages, web and all, their pools included, and
	// not those of api or worker (Q-ARCH-297); cluster.FillCount.Get. Nil is 1.
	Replicas func() int
	// BackgroundShare is this process's part of a repository's background share B while other processes fetch from the same repository
	// in the background too (R-REPO-055, Q-HA-585): it gets the repository's id and B and answers at least 1. It is asked before each
	// background slot is taken, outside every lock, so it must be cheap (jobs.BackgroundRuns.Share). Nil keeps the whole share.
	BackgroundShare func(ctx context.Context, repoID int64, share int) int
	// GlobalOffline says that every remote repository is offline (R-REPO-031): the
	// configuration's key or the runtime switch (offline.Switch.On), or read-only
	// maintenance without cache filling (R-OPS-024); nil reads proxy.global_offline.
	GlobalOffline func() bool
	// OfflineCut is the epoch of the global offline switch on this replica (offline.Switch.Cut): a context that ends when the switch
	// takes hold here. Every upstream exchange of a fetch runs under it and ends then, and a fill that sees it ended stores nothing
	// (R-REPO-031, Q-REPO-606). Nil never ends.
	OfflineCut func() context.Context
	Audit      audit.Recorder
	Config     config.Proxy
	// Enforce applies the download policy of the vulnerability scanning (R-VULN-015): the lookup of a stored artifact
	// reads its block with the repository's policy, and a miss of a version is evaluated before the fetch. Nil is a
	// replica that has not wired the scanning.
	Enforce *enforce.Enforcer
	// SafetyTTL bounds the age of the per-repository state cache
	// (cache.snapshot_safety_ttl); zero is five minutes.
	SafetyTTL time.Duration
	// Limits is the engine of the download limits: background requests record their upstream requests and uncached bytes
	// under the subject system (R-LIM-001, Q-LIM-19). A client's request carries its own charge in its context. Nil records
	// nothing.
	Limits  *limits.Engine
	Metrics prometheus.Registerer
	Log     *slog.Logger
	// Now replaces the clock of the replica, for tests.
	Now func() time.Time
	// View is the read-only view this process built first (the role api, Q-ARCH-294): the engine reads the per-repository state and the
	// negative L1 through the view's two caches instead of registering them a second time, which the registry refuses (R-ARCH-032). The
	// role api builds an engine for the upstream catalogue's lent upstream (remote-curation.md Q-CUR-60, Q-CUR-163). Nil registers them.
	View *View
}

// Engine is the remote engine of one replica.
type Engine struct {
	o     Options
	log   *slog.Logger
	m     *metrics
	slots *slots
	neg   *negatives
	// staged bounds the bytes of the fills the replica stages in the object store (staged_bound.go); nil without a Stager.
	staged *stagedBound

	state   *cache.Cache[int64, *repoState]
	mdBytes *cache.Cache[[32]byte, []byte]
	// queries holds the answers of pass-through queries (query.go); nil when
	// proxy.query_cache_bytes is 0.
	queries *cache.Cache[queryKey, *queryEntry]
	// refusals holds what this replica refused of what the upstreams sent (refused.go); nil for the engine of a view.
	refusals *cache.Cache[refusalKey, refusal]
	// tokens holds the tokens of the upstream handshakes (authenticator.go); nil for the engine of a view.
	tokens *cache.Cache[tokenKey, tokenEntry]
	// challenges holds the last challenge of an upstream per repository and configuration version (authenticator.go).
	challenges *cache.Cache[challengeKey, http.Header]

	base   context.Context
	cancel context.CancelFunc
	bg     sync.WaitGroup
	// stopSignals ends the subscriptions to mirror_yield and flight_takeover; nil when there are none.
	stopSignals func()

	draining atomic.Bool
	stagingState
	// settling is what this replica learned of the time from a file's last byte to its commit, and after starts the timer of a client's
	// wait for a background fetch or for another replica's (takeover.go, beside.go); time.AfterFunc unless a test sets another.
	settling settling
	after    func(d time.Duration, f func()) (stop func() bool)
	// pause waits for a turn of an upstream's pace; a test's moves its clock instead.
	pause func(ctx context.Context, d time.Duration) error
	// readOnly is the engine of a [View]: it asks no store, the object store included.
	readOnly bool

	fmu     sync.Mutex
	flights map[string]*flight
	// direct counts the fetches outside any flight ([Engine.fetchDirect]), for which Quiesce waits as for the flights.
	direct atomic.Int64
	// releaseHold, when set, takes the place of release for the holds lead gives back: a test sees them without a Valkey behind.
	releaseHold func(*kv.FlightHold, kv.Outcome)
	// shortenHold, when set, takes the place of [kv.FlightHold.Shorten], as releaseHold does of release.
	shortenHold func(*kv.FlightHold, time.Duration)
	// followHold, when set, takes the place of [kv.FlightHold.Follow].
	followHold func(*kv.FlightHold, bool)
	// stageFill, when set, takes the place of the stager's StageFill and ContinueStage: a test commits a staged fill without an object
	// store behind.
	stageFill func(ctx context.Context, body io.Reader, o uploads.FillOptions) (stagedFill, error)

	qmu    sync.Mutex
	qcalls map[queryKey]*queryCall
	// qcircuit holds the circuits of the pass-through queries, apart from the repositories' circuits (querycircuit.go, Q-REPO-498).
	qcircuit queryCircuits

	// amu guards acalls, the requests to a token service in flight, and afailed, the failures remembered for tokenFailHold, by token
	// (authenticator.go).
	amu     sync.Mutex
	acalls  map[tokenKey]*tokenCall
	afailed map[tokenKey]heldTokenFailure

	keys sync.Map // repository id -> qualified name, for the gauge of repositories no request touched

	pmu     sync.Mutex
	probes  map[int64]*atomic.Bool
	ensured map[int64]bool

	tmu       sync.Mutex
	throttled map[string]time.Time
	taken     takenOver

	// umu guards unrepaired: when a fill of a lost item last left it lost, by item (Q-REPO-205).
	umu        sync.Mutex
	unrepaired map[string]time.Time

	// noHeads are the upstreams that take no HEAD for the question of a name (question.go).
	noHeads noHeads

	// added are the documents whose addresses this replica recorded although the object store did not take them (unstored.go).
	added addedMaps

	// uses is the buffer of the metadata entries' use (uses.go, R-REPO-046).
	uses *uses
}

// New creates the engine and registers its caches (R-ARCH-032): the per-repository
// state, the negative L1, the bytes of documents by digest, the refusals it remembers
// and the answers of pass-through queries.
func New(o Options) (*Engine, error) {
	switch {
	case o.Blobs == nil:
		return nil, errors.New("proxy: no blob store")
	case o.Clients == nil:
		return nil, errors.New("proxy: no upstream clients")
	}
	return newEngine(o, false)
}

// newEngine builds the engine. readOnly is the engine of a [View]: it has no upstream clients and no blob store, so no
// method that contacts an upstream or stores a body can run, and it keeps neither the metadata bytes nor the answers of
// pass-through queries.
func newEngine(o Options, readOnly bool) (*Engine, error) {
	switch {
	case o.Runner == nil:
		return nil, errors.New("proxy: no transaction runner")
	case o.Items == nil:
		return nil, errors.New("proxy: no item store")
	case o.Caches == nil:
		return nil, errors.New("proxy: no cache registry")
	}
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	if o.Flights == nil {
		o.Flights = kv.NewFlightLock(nil, kv.FlightLockOptions{})
	}
	if o.Pace == nil {
		o.Pace = kv.NewPace(nil, o.Replicas)
	}
	if o.SafetyTTL <= 0 {
		o.SafetyTTL = 5 * time.Minute
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.GlobalOffline == nil {
		off := o.Config.GlobalOffline
		o.GlobalOffline = func() bool { return off }
	}
	if o.OfflineCut == nil {
		o.OfflineCut = context.Background
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	e := &Engine{
		o: o, log: o.Log, m: newMetrics(o.Metrics),
		slots:   newSlots(o.Config.MaxConcurrentFetches, o.Replicas),
		flights: map[string]*flight{}, probes: map[int64]*atomic.Bool{}, ensured: map[int64]bool{},
		throttled: map[string]time.Time{}, qcalls: map[queryKey]*queryCall{}, acalls: map[tokenKey]*tokenCall{}, afailed: map[tokenKey]heldTokenFailure{}, unrepaired: map[string]time.Time{},
	}
	e.slots.now = o.Now
	e.slots.callerPercent = o.Config.MaxCallerFetchPercent
	e.after = e.timer
	e.pause = pause
	e.slots.share = o.BackgroundShare
	e.readOnly = readOnly
	e.uses = newUses(o.Runner)
	if o.Stager != nil { // a staged fill holds one part of the spool, so its own bound applies (R-STOR-118, Q-STOR-716)
		e.staged = newStagedBound(o.Config.StagedFills, e.m)
	}
	e.slots.onWait = e.raiseYield
	e.base, e.cancel = context.WithCancel(context.Background())
	e.neg = &negatives{store: o.Negatives, inv: o.Invalid, counter: o.Lookups, now: o.Now}
	if v := o.View; v != nil && !readOnly {
		// The view's caches hold the same rows, read by the same readers; a change of the state invalidates the shared entry, and this
		// engine loads it again at its next read.
		e.state, e.neg.l1 = v.e.state, v.e.neg.l1
	} else {
		e.state = cache.Register(o.Caches, CacheState, cache.Options[int64, *repoState]{
			MaxEntries: 4096, SafetyTTL: o.SafetyTTL, Areas: []string{cluster.AreaUpstreamState},
			OnChange: e.onStateChange, OnFlush: func(string) { e.reloadAll() },
		})
		e.neg.l1 = cache.Register(o.Caches, CacheNegativeL1, cache.Options[negKey, negEntry]{
			MaxEntries: o.Config.NegativeL1Entries, SafetyTTL: negativeLifetime,
		})
	}
	if readOnly {
		return e, nil
	}
	if o.Config.MetadataCacheBytes > 0 {
		e.mdBytes = cache.Register(o.Caches, CacheMetadataBytes, cache.Options[[32]byte, []byte]{
			MaxBytes: int64(o.Config.MetadataCacheBytes), Weigh: func(_ [32]byte, b []byte) int64 { return int64(len(b)) },
			SafetyTTL: 24 * time.Hour, // content-addressed: it cannot go stale, the bound is the rule's
		})
	}
	e.refusals = registerRefusals(o.Caches)
	e.registerQueries()
	e.registerTokens()
	return e, nil
}

func (e *Engine) now() time.Time { return e.o.Now() }

// Drain is the first act of the shutdown (R-ARCH-024 step 1): from now on this replica
// leads no new cross-replica flight (R-REPO-026, Q-REPO-7). It joins a flight that
// another replica holds and, when none does, fetches under its own single-flight.
func (e *Engine) Drain(context.Context) { e.draining.Store(true) }

// Quiesce cancels the fetches that are still running 5 s before the shutdown
// deadline (R-ARCH-024 step 4): each flight's holder releases with failed, so the
// waiters on other replicas take over at once. A cancelled fetch leaves no entry; its
// spool is the pod's own scratch space. It returns when the flights have ended or ctx
// does.
//
// Before that the staged fills get at most stageSettle to end the part they are in, so that the next fill of each goes on behind it
// (storage.md R-STOR-118, Q-STOR-855).
func (e *Engine) Quiesce(ctx context.Context) {
	e.settleStaging(ctx, stageSettle)
	e.cancel()
	for {
		e.fmu.Lock()
		n := len(e.flights)
		e.fmu.Unlock()
		if n == 0 && e.direct.Load() == 0 {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// Name, Start and Stop make the engine a component of the composition root.
func (e *Engine) Name() string { return "proxy" }

// Start subscribes to the signals mirror_yield (R-REPO-055) and flight_takeover (R-REPO-078) and runs the flush of the metadata uses (R-REPO-046) until Stop; the
// engine's state is filled by its first requests.
func (e *Engine) Start(context.Context) error {
	e.listenSignals()
	e.bg.Add(1)
	panics.Go(e.log, "the flush of the metadata uses", func() {
		defer e.bg.Done()
		e.uses.loop(e.base, UseFlushInterval, e.log)
	}, nil)
	return nil
}

// Stop ends the subscriptions and the background reloads.
func (e *Engine) Stop(ctx context.Context) error {
	if e.stopSignals != nil {
		e.stopSignals()
	}
	e.cancel()
	done := make(chan struct{})
	go func() { e.bg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
	return nil
}

// Draining reports whether Drain was called.
func (e *Engine) Draining() bool { return e.draining.Load() }

// validate checks what the engine relies on in a request.
func (e *Engine) validate(rq Request, kind Kind) error {
	switch {
	case rq.Remote.id == 0 || rq.Adapter == nil || rq.Kind != kind:
		return errs.E(errs.Internal, errs.CodeInternal, "proxy: the request is not complete")
	case rq.Remote.Repo.Disabled:
		return errs.E(errs.NotFound, errs.CodeRepositoryDisabled, "The repository is disabled.")
	}
	return nil
}

// offline reports the offline mode of the repository or the global switch
// (R-REPO-030, R-REPO-031).
func (e *Engine) offline(rem Remote) bool {
	return rem.Settings.Availability.Mode == repository.AvailabilityOffline || e.o.GlobalOffline()
}

// Offline reports whether the remote repository may not contact its upstream now: its offline mode or the global switch
// (R-REPO-030, R-REPO-031). The decision on a probe asks it before it counts anything (R-REPO-065).
func (e *Engine) Offline(rem Remote) bool { return e.offline(rem) }

// MarkBackgroundDownloaded records on the metadata entry at path of the repository that a probe's background download stored the
// content of the document with the digest (R-REPO-065, R-API-081). An entry that holds another digest now (a tag that moved) is
// left alone; ok is false then.
func (e *Engine) MarkBackgroundDownloaded(ctx context.Context, repoID int64, path string, digest [32]byte) (ok bool, err error) {
	err = e.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		n, err := qs.ProxyMarkBackgroundDownloaded(ctx, q.ProxyMarkBackgroundDownloadedParams{RepoID: repoID, Path: path, Digest: digest[:]})
		ok = n > 0
		return err
	})
	return ok, err
}

// mayFill asks the populate check at step 9 (R-AUTHZ-008). A refusal on an endpoint
// that does not fill caches is counted (R-EP-019).
func (e *Engine) mayFill(ctx context.Context, rq Request) bool {
	if rq.Populate != nil && rq.Populate.May(ctx) {
		return true
	}
	if rq.Populate != nil {
		if name, fills := rq.Populate.Endpoint(); name != "" && !fills {
			e.m.fillRefused.WithLabelValues(name).Inc()
		}
	}
	return false
}

// FillRefused counts an upstream contact that an endpoint's cache-fill policy prevented
// before the engine was asked: the virtual engine does not ask a remote member for an
// artifact the caller may not fill (R-EP-019, R-AUTHZ-009 rule 3). The label is the
// endpoint the subject carries, one of the configured names.
func (e *Engine) FillRefused(endpoint string) { e.m.fillRefused.WithLabelValues(endpoint).Inc() }

// denyFill is the refusal of a request that has nothing to serve: 403
// populate_not_permitted, audited by the populate check (R-AUTHZ-008). No negative
// entry is written.
func (e *Engine) denyFill(ctx context.Context, rq Request) error {
	if rq.Populate != nil {
		if err := rq.Populate.Deny(ctx); err != nil {
			return err
		}
	}
	return errs.E(errs.Forbidden, errs.CodePopulateNotPermitted,
		"The caller may read "+rq.Remote.Repo.Name.String()+" but not bring new content into its cache.")
}

func notStored(m Mode) error {
	if m == OnlyIfCached {
		return errs.E(errs.UpstreamTimeout, errs.CodeNotCachedOnlyIfCached, "The item is not cached and the request asked for a cached response only.")
	}
	return errs.NotFoundBecause("the item is not in the cache")
}

func offlineMiss(rem Remote) error {
	return errs.E(errs.NotFound, errs.CodeNotCachedOffline,
		rem.Repo.Name.String()+" is offline and the item is not in its cache.")
}

// offlineStale and [circuitHold.stale] are why a stored document past its period was not renewed where nothing was asked ([AttemptLog.Unrenewed]):
// the words of offlineMiss and [circuitHold.miss] say that nothing is stored.
func offlineStale(rem Remote) error {
	return errs.E(errs.NotFound, errs.CodeNotCachedOffline, rem.Repo.Name.String()+" is offline.")
}

func (c circuitHold) stale() error {
	retry := errs.WithRetryAfter(max(c.retryAfter, time.Second))
	if c.paused {
		return errs.E(errs.Unavailable, errs.CodeUpstreamPause, "The upstream asked Quader to wait before it asks again. Nothing was sent.", retry)
	}
	return errs.E(errs.Unavailable, errs.CodeUpstreamAssumedOffline,
		"Quader holds the upstream as unavailable for now, after repeated failures.", retry)
}

// errOfflineCut is the cause of a fetch the global offline switch cut (Q-REPO-606): its upstream exchange ended when the switch took
// hold, or its fill saw the switch on before it committed.
var errOfflineCut = errors.New("proxy: the global offline switch cut the fetch")

// offlineCut is the answer of a fetch the global offline switch cut: what a request that came after the switch gets, 404
// not_cached_offline, and a stored copy of a document where there is one (metadataAnswer). Nothing of it reaches the circuit or the
// negative cache.
func offlineCut(rem Remote) error {
	return errs.E(errs.NotFound, errs.CodeNotCachedOffline,
		rem.Repo.Name.String()+" went offline while the item was fetched; it is not in its cache.", errs.WithCause(errOfflineCut))
}

// isOfflineCut reports whether err is the answer of a fetch the global offline switch cut.
func isOfflineCut(err error) bool { return errors.Is(err, errOfflineCut) }

// miss is the answer of a client's request that finds the circuit open and nothing stored (R-REPO-029, Q-REPO-219730).
func (c circuitHold) miss() *errs.Error {
	retry := errs.WithRetryAfter(max(c.retryAfter, time.Second))
	if c.paused {
		return errs.E(errs.Unavailable, errs.CodeUpstreamPause,
			"The upstream asked Quader to wait before it asks again, and the item is not cached. Nothing was sent.", retry)
	}
	return errs.E(errs.Unavailable, errs.CodeUpstreamAssumedOffline,
		"The upstream is assumed to be offline after repeated failures and the item is not cached.", retry)
}

// why says why a lost item is not fetched again while the circuit is open.
func (c circuitHold) why() string {
	if c.paused {
		return "the upstream asked Quader to wait before it asks again"
	}
	return "the upstream is assumed to be offline"
}

// withStatus adds the Cache-Status header to the answer of an error (R-REPO-047:
// every response of a remote repository carries it). A refusal of step 9a stays one ([isBudget]).
func withStatus(err error, cs CacheStatus) error {
	ee, ok := errs.As(err)
	if !ok {
		return err
	}
	c := *ee
	c.Headers = maps.Clone(ee.Headers)
	if c.Headers == nil {
		c.Headers = map[string]string{}
	}
	c.Headers["Cache-Status"] = cs.Header()
	if isBudget(err) {
		return &limits.BudgetError{Err: &c}
	}
	return &c
}

// event builds an audit event of the engine for a request.
func (e *Engine) event(rq Request, typ string, details map[string]any) audit.Event {
	rem := rq.Remote
	return audit.Event{
		Type: typ, Actor: auditActor(rq.Caller), Outcome: audit.Failure, Source: rq.Caller.Source,
		Subject:    audit.Subject{Kind: "repository", ID: rem.Repo.ID, Name: rem.Repo.Name.String()},
		Repository: rem.Repo.Name.String(), Path: rq.Path, Endpoint: rq.Caller.Endpoint, Details: mustJSON(details),
	}
}

// failureEvent writes the security event of a classified failure (failure.event) of a request to host, nothing for none.
func (e *Engine) failureEvent(ctx context.Context, rq Request, event, host string) {
	switch event {
	case "egress":
		e.securityEvent(ctx, rq, audit.EventProxyEgressDenied, host, map[string]string{"host": host})
	case "tls":
		e.securityEvent(ctx, rq, audit.EventProxyTLSUntrusted, host, map[string]string{"host": host})
	case "tls_proxy": // host is the upstream asked; the proxy itself is named in the log alone
		e.securityEvent(ctx, rq, audit.EventProxyTLSUntrusted, host, map[string]string{"host": host, "via": "outbound_proxy"})
	}
}

// securityEvent writes a security event about a broken upstream at most once a
// minute per repository, kind and host: a broken upstream fails every request.
func (e *Engine) securityEvent(ctx context.Context, rq Request, typ, host string, details map[string]string) {
	if !e.throttle(rq.Remote.Repo.Name.String()+"\x00"+typ+"\x00"+host, time.Minute) {
		return
	}
	d := make(map[string]any, len(details))
	for k, v := range details {
		d[k] = v
	}
	e.o.Audit.Record(ctx, e.event(rq, typ, d))
}

// throttle reports whether key has not been seen within ttl, and marks it seen.
func (e *Engine) throttle(key string, ttl time.Duration) bool {
	now := e.now()
	e.tmu.Lock()
	defer e.tmu.Unlock()
	if t, ok := e.throttled[key]; ok && now.Sub(t) < ttl {
		return false
	}
	if len(e.throttled) > 4096 {
		for k, t := range e.throttled {
			if now.Sub(t) >= ttl {
				delete(e.throttled, k)
			}
		}
	}
	e.throttled[key] = now
	return true
}

// EntryState reads what the cache entries of a path say, any variant: stored, and
// marked gone by the address the repository has (R-REPO-048 steps 1 and 2, Q-REPO-206370). It never contacts the upstream.
func (e *Engine) EntryState(ctx context.Context, repoID int64, path string) (EntryState, error) {
	return e.entryState(ctx, repoID, path)
}

// StoredBelow reports whether the repository holds a cache entry below the prefix, any kind and variant, gone or not: the stored
// state of a package document that is the folder of its versions' entries (formats.FolderDocument, R-REPO-048 steps 1 and 2). It never
// contacts the upstream.
func (e *Engine) StoredBelow(ctx context.Context, repoID int64, prefix string) (bool, error) {
	return e.storedBelow(ctx, repoID, prefix)
}

// maxCachedArtifacts bounds the list of CachedArtifacts.
const maxCachedArtifacts = 100000

// CachedArtifacts lists the cached artifact paths below a prefix, the cached
// tarballs of one package for the merge tiers of a virtual repository. Entries
// marked gone are not artifacts' marks; the caller applies the gone rules.
func (e *Engine) CachedArtifacts(ctx context.Context, repoID int64, prefix string) ([]string, error) {
	return e.cachedArtifacts(ctx, repoID, prefix, maxCachedArtifacts)
}

// goneGate applies the gone-package rule (R-REPO-029, R-REPO-025 "Gone packages") to
// a request that does not ask for the package document itself and that its cache does
// not answer: what the cache holds was served before, whatever the upstream deleted
// (Q-REPO-494). It returns the 404 to answer, or nil when the request goes on.
func (e *Engine) goneGate(ctx context.Context, rq Request) (*errs.Error, error) {
	docPath, variant, gone, err := e.goneDocument(ctx, rq)
	if err != nil || !gone {
		return nil, err
	}
	notFound := errs.NotFoundBecause("the upstream no longer has the package")
	if rq.Mode != Normal {
		return notFound, nil // the cache view and only-if-cached never refresh
	}
	// The mark heals itself for clients that request artifacts without documents: when
	// the package document has no valid negative entry, refresh it first and go on if
	// the upstream serves it again; any other outcome is 404.
	rem := rq.Remote
	if _, hit := e.neg.lookup(ctx, rem, docPath, variant); hit {
		return notFound, nil
	}
	d, err := e.metadata(ctx, documentRequest(rq, docPath, variant), time.Time{})
	if err != nil && backgroundOutcome(err) {
		return nil, err // a pass that has to wait or yield is not told the package is gone
	}
	if err != nil || d == nil || d.Status.Negative || !d.GoneAt.IsZero() {
		return notFound, nil
	}
	return nil, nil
}

// documentRequest is the request of the package document at docPath for the artifact request rq: the same repository, caller, populate
// check and priority, without what belongs to the artifact alone.
func documentRequest(rq Request, docPath, variant string) Request {
	doc := rq
	doc.Path, doc.Variant, doc.Kind, doc.Mode, doc.Version = docPath, variant, Metadata, Normal, ""
	doc.Expected, doc.Serve, doc.Hit, doc.Headers, doc.Streamed, doc.HoldFill, doc.BodyGate, doc.Uncounted = Digests{}, nil, nil, nil, nil, false, nil, nil
	doc.Arriving = nil
	return doc
}

// documentFirst applies the rule of artifacts named by a document (R-REPO-043, Q-REPO-552, Q-REPO-570) to a fetch the engine is about to
// make: for a path the adapter names ([DocumentNamedArtifacts]) and the URL map holds no row for, the document that names it (its
// package's or the repository's one) is filled first, under its own period, negative cache and flight, and the map read again. It
// returns the 404 to answer when the map still holds none, a failure of the document's read as the answer, and nil when the fetch goes
// on; [fetcher.buildRequest] then reads the row. A stored document of another address that answers for one that could not be read is such
// a failure (Q-REPO-206370), and so is one the object store did not take, whose addresses are recorded where they can be
// ([fetcher.addMappings]). A fresh document costs no upstream request, so a path the document does not name is answered without one.
func (e *Engine) documentFirst(ctx context.Context, rq Request) error {
	doc, pkg, named := namingDocument(rq)
	if !named {
		return nil
	}
	if mapped, err := e.upstreamURL(ctx, rq.Remote, rq.Path); err != nil || mapped != "" {
		return err
	}
	if doc == "" || doc == rq.Path {
		return notNamedByDocument()
	}
	d := documentRequest(rq, doc, "")
	d.Package = pkg // the document's own package, as a client's read of it carries: the rows it records follow from it
	read, err := e.metadata(ctx, d, time.Time{})
	if err != nil && errs.KindOf(err) != errs.NotFound {
		return err // the document could not be read: its failure is the answer (a pass waits or yields as for any request)
	}
	if mapped, err := e.upstreamURL(ctx, rq.Remote, rq.Path); err != nil || mapped != "" {
		return err
	}
	if read != nil && read.NotStored != nil {
		return withStatus(read.NotStored, CacheStatus{}) // it may name the file, and nothing of it is written (Q-REPO-15560)
	}
	if read != nil && read.unasked() {
		return withStatus(errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The document that names where the file lies could not be read from the upstream address "+
			rq.Remote.Repo.Name.String()+" has now; a later attempt may succeed."), CacheStatus{})
	}
	return notNamedByDocument()
}

// namingDocument returns the document that alone names the upstream address of rq's artifact and that document's package
// ([DocumentNamedArtifacts]); named is false for a request whose address the format derives.
func namingDocument(rq Request) (doc, pkg string, named bool) {
	dn, ok := rq.Adapter.(DocumentNamedArtifacts)
	if !ok || rq.Kind != Artifact {
		return "", "", false
	}
	return dn.NamingDocument(rq.Path)
}

// notNamedByDocument is the 404 of an artifact named by a document that the document does not name (Q-REPO-552).
func notNamedByDocument() error {
	return withStatus(errs.NotFoundBecause("the upstream's document does not name the file"), CacheStatus{})
}

// goneDocument finds the package document of the request's package in the gone set
// of the repository. A mark of another address than the repository has says nothing of
// this one's files (Q-REPO-206370).
func (e *Engine) goneDocument(ctx context.Context, rq Request) (docPath, variant string, gone bool, err error) {
	if rq.Package == "" || rq.Adapter == nil {
		return "", "", false, nil
	}
	docPath, ok := rq.Adapter.PackageDocumentPath(rq.Package)
	if !ok || docPath == rq.Path {
		return "", "", false, nil
	}
	st, err := e.stateOf(ctx, rq.Remote)
	if err != nil {
		return "", "", false, err
	}
	mark, gone := st.gone[docPath]
	return docPath, mark.variant, gone && mark.address == rq.Remote.Settings.URL, nil
}

// Peek is what the explanation of a resolution shows of a remote repository's cache for a
// path, read without contacting the upstream (R-REPO-019): a current negative entry (the
// L1, then Valkey; an unavailable Valkey means none), the offline mode, and how long the
// circuit stays open.
type Peek struct {
	Negative       bool
	Offline        bool
	CircuitOpenFor time.Duration
}

// Peek reads the three facts. It writes nothing and asks nobody.
func (e *Engine) Peek(ctx context.Context, rem Remote, path, variant string) (Peek, error) {
	out := Peek{Offline: e.offline(rem)}
	circuit, err := e.circuitPeek(ctx, rem)
	if err != nil {
		return Peek{}, err
	}
	if circuit.open {
		out.CircuitOpenFor = circuit.retryAfter
	}
	_, out.Negative = e.neg.lookup(ctx, rem, path, variant)
	return out, nil
}
