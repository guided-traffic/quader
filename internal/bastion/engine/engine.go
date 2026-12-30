// Package engine is the Bastion's request flow (R-BAS-018 to R-BAS-029, R-BAS-042): the classification of a
// request, the credentials, the answers, the fetch on a miss, the artifacts and documents, the negative cache,
// the concurrency budget and the collapsing of misses, the refusal of writes, the unreachable behaviour and the
// Bastion's own responses. It is the one place that knows how the pieces fit; every piece it uses is behind an
// package of its own (mainclient.Client, cache.Cache, guard.Guard, downloads.Buffer, link.Link).
//
// [Deps] lists everything the engine is given, [Engine] is what it hands back. The engine is given the pieces
// the server built and runs (the link, the client with its budget, the cache of package 5, the shared state, the
// guard, the download buffer) and runs only its own janitor; the server runs the loops of the others.
package engine

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/budget"
	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/downloads"
	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/handover"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/link"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/shared"
	"github.com/guided-traffic/quader/internal/bastion/throughput"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/panics"
)

// Deps is everything the engine is given. The server builds it from the configuration and runs the loops of
// the pieces it hands over (the link, the token reloader, the download buffer, the cache sweeper); the engine
// runs only what is its own. It takes no global state.
type Deps struct {
	// Config is the validated configuration of the role.
	Config *config.BastionConfig
	Log    *slog.Logger
	// Metrics is the one set of the Bastion's metrics (internal/bastion/metrics); the engine and every package
	// below it count through it.
	Metrics *metrics.Metrics
	// Replica is the pod name; Release the version of the binary.
	Replica string
	Release string
	// Now is the clock; nil means time.Now. Tests inject one.
	Now func() time.Time

	// Main is the client of the main installation (internal/bastion/mainclient), wrapped by Link.Guard so that
	// a refused token or an interface mismatch in any answer makes the replica unreachable (R-BAS-006,
	// R-BAS-028), and built with the budget (mainclient.SlotBudget): it takes a slot for every call but the
	// handshake and the feed, and holds it until the response body ends or is closed. The engine therefore
	// closes every body on every path.
	Main mainclient.Client
	// Link is the replica's standing connection (internal/bastion/link): Link.State() says reachable or not and
	// since when, anonymousReads, recordDownloads and the start of the feed history; Link.AnswerState(now) is
	// the answers.State the validity rules are judged against; Link.Feed() is the log of the feed entries. The
	// server runs it; the engine hands it its [link.AnswerSink] (Link.SetSink) in [New].
	Link *link.Link
	// Cache is the cache of package 5: entries, the verified read, the fill, the access markers. The server
	// runs its sweeper.
	Cache *cache.Cache
	// Shared is the state the replicas share, or the local one (package 6).
	Shared *shared.State
	// Guard is the abuse protection (guard.New, package 6); the server builds it with the shared state.
	Guard guard.Guard
	// Downloads is the download event buffer (internal/bastion/downloads); the server runs and drains it and
	// follows recordDownloads of the handshake.
	Downloads downloads.Buffer
	// Handover is the link client of the handover per blob (internal/bastion/handover, R-BAS-074); nil offers no
	// handover. The server builds it with the trust and the timeouts of the connection to the main installation.
	Handover *handover.Client
	// Throughput paces a handover's direct read from the object store (R-BAS-097); the client of the main installation paces
	// what it reads with the same pacer. nil paces nothing.
	Throughput *throughput.Pacer
	// Budgets are the budgets of the Bastion's place (R-BAS-096): every request is charged to its subject there. nil charges
	// nothing (tests of other mechanisms).
	Budgets *budget.Budgets
	// Catalogue is the replica's public catalogue (W-35, internal/bastion/catalogue): the anonymous /v2/_catalog is answered from
	// its names, never by a request (R-BAS-099 row 14, Q-BAS-565). nil, an engine test's, answers as a catalogue that is off.
	Catalogue PublicNames
}

// PublicNames is what the engine reads of the public catalogue (catalogue.Reader).
type PublicNames interface {
	RegistryNames(format string) ([]string, error)
}

// Engine is the Bastion's request flow.
type Engine interface {
	// Handler serves every request of the client listener, whatever its path and method: the engine
	// classifies the path itself (R-BAS-018), so the server registers it as the router's fallback.
	http.Handler
	// Start runs the engine's own loop, the janitor of the answers and private copies, until ctx ends or Drain
	// was called. It does not block. The handshake, the feed poll, the token reload, the download buffer and
	// the cache sweep are the server's.
	Start(ctx context.Context) error
	// Drain stops the janitor and waits for the background refreshes of answers that are still running
	// (R-BAS-043); the server calls it after the listeners stopped accepting and the in-flight requests
	// finished or were cut, and then drains the download buffer.
	Drain(ctx context.Context) error
	// Operation is the way of the disable the replica applies and the requests of its callers it runs (R-BAS-133), which its
	// status reports.
	Operation() iface.Operation
	// Ready reports what the engine contributes to readiness: nil, or an error naming what is missing. It
	// does not depend on the main installation (R-BAS-043, Q-BAS-44); it fails before the cache backend's
	// first check passed.
	Ready(ctx context.Context) error
}

// New builds the engine from its dependencies and hands the link the sink that deletes the answers a feed
// entry matches (R-BAS-026).
func New(d Deps) (Engine, error) {
	if d.Config == nil || d.Metrics == nil || d.Main == nil || d.Link == nil || d.Cache == nil || d.Guard == nil || d.Downloads == nil {
		return nil, errors.New("engine: Config, Metrics, Main, Link, Cache, Guard and Downloads are required")
	}
	e, err := newFlow(d)
	if err != nil {
		return nil, err
	}
	d.Link.SetSink(e.answers)
	return e, nil
}

// engine is the request flow.
type engine struct {
	d       Deps
	cfg     *config.BastionSettings
	log     *slog.Logger
	nowFunc func() time.Time

	baseHost string
	// base is server.base_url: a Location the main installation answers is passed on only on its scheme, host and port
	// (R-BAS-099 row 6).
	base      *url.URL
	trusted   []netip.Prefix
	forwarded bool // server.forwarded_header is "forwarded"
	// realm and service are the registry root's challenge on the Bastion's own base URL (R-BAS-051).
	realm, service string

	answers  *answerStore
	neg      *lruCache[*negEntry]
	priv     *lruCache[*privDoc]
	vary     *lruCache[[]string]
	volatile *lruCache[time.Time]
	// noRoom marks the cache keys whose file found no room in the spool (Q-BAS-131). It stands beside volatile, which is also set for
	// answers that say nothing about room.
	noRoom *lruCache[time.Time]

	checks, fetches *group

	// op is the replica's own account of its work while its registration is disabled (R-BAS-133): the requests it runs and the
	// context a hard disable cancels.
	op *operation

	// The bounds of the transfers that must not depend on a client's speed (Q-BAS-123); the defaults are the
	// constants below, tests shorten them.
	collapseWait time.Duration
	fillStall    time.Duration
	paceGrace    time.Duration
	paceMinRate  int64
	paceChunk    time.Duration
	// docMemory is the memory bound of a document (R-BAS-021): a shared document above it is spooled by its content
	// address (Q-BAS-173), anything else above it passed through. fillWaitMax is bastion.cache.fill_wait_max
	// (R-BAS-054). Tests lower both.
	docMemory   int64
	fillWaitMax time.Duration

	// The handover per blob (R-BAS-072 to R-BAS-075): the hosts a link must not name, the cooldown and its end, and the
	// cache keys whose handed bytes failed their digest. handoverCooldown is a field a test shortens (Q-BAS-236).
	refusedHosts     []string
	handoverCooldown time.Duration
	coolMu           sync.Mutex
	coolUntil        time.Time
	noOffer          *lruCache[time.Time]

	// bodyHeld is the bytes of chunked request bodies this replica holds in memory now, at most chunkedBodyShare times
	// bastion.main.max_forwarded_body (R-BAS-095).
	bodyHeld atomic.Int64

	mu       sync.Mutex
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	started  bool
	draining bool
}

const (
	// collapseWaitMax is how long a request waits for the fetch of another request of this replica for the same
	// cache key before it answers 503 busy with Retry-After (R-BAS-025).
	collapseWaitMax = 30 * time.Second
	// fillStallMax is how long the main installation may send no byte to a fill before it is abandoned.
	fillStallMax = 60 * time.Second
	// paceGraceMax and paceMinRate bound how long a client may hold a budget slot with a pass-through body: after
	// the grace period the client must have taken at least paceMinRate bytes per second on average or the
	// transfer is cut (R-BAS-025).
	paceGraceMax = 30 * time.Second
	paceMinRate  = 64 << 10
	// paceChunkMax is how long the write of one chunk (32 KiB) to the client may take.
	paceChunkMax = 10 * time.Second

	volatileTTL     = time.Minute
	volatileEntries = 10000
	varyEntries     = 20000
)

func newFlow(d Deps) (*engine, error) {
	if d.Shared == nil {
		d.Shared = shared.NewLocal(d.Config.Bastion.Replicas, d.Now)
	}
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	u, err := url.Parse(d.Config.Server.BaseURL)
	if err != nil || u.Hostname() == "" {
		return nil, errors.New("engine: server.base_url has no host")
	}
	e := &engine{
		d: d, cfg: &d.Config.Bastion, log: d.Log, nowFunc: d.Now, baseHost: strings.ToLower(u.Hostname()), base: u,
		forwarded: d.Config.Server.ForwardedHeader == "forwarded",
		checks:    newGroup(), fetches: newGroup(),
		collapseWait: collapseWaitMax, fillStall: fillStallMax, paceGrace: paceGraceMax, paceMinRate: paceMinRate, paceChunk: paceChunkMax,
		docMemory: maxDocumentBytes, fillWaitMax: d.Config.Bastion.Cache.FillWaitMax,
		handoverCooldown: handoverCooldownMax, noOffer: newLRU[time.Time](volatileEntries, 0, nil),
	}
	e.refusedHosts = mainHosts(e.baseHost, d.Config.Bastion.Main.URL, d.Config.Bastion.Main.PackagesURL)
	if e.fillWaitMax <= 0 {
		e.fillWaitMax = remoteWaitMax
	}
	base := strings.TrimSuffix(d.Config.Server.BaseURL, "/")
	e.realm, e.service = base+"/v2/_token", u.Host
	if e.nowFunc == nil {
		e.nowFunc = time.Now
	}
	for _, s := range d.Config.Server.TrustedProxies {
		if p, err := netip.ParsePrefix(s); err == nil {
			e.trusted = append(e.trusted, p.Masked())
		} else if a, err := netip.ParseAddr(s); err == nil {
			a = a.Unmap()
			e.trusted = append(e.trusted, netip.PrefixFrom(a, a.BitLen()))
		} else {
			return nil, errors.New("engine: server.trusted_proxies entry " + s + " is neither an address nor a CIDR")
		}
	}
	e.answers = newAnswerStore(e)
	e.neg = newLRU[*negEntry](e.cfg.Cache.NegativeMaxEntries, keptBytes(e.cfg.Cache.NegativeMaxEntries), nil)
	e.priv = newLRU[*privDoc](0, int64(e.cfg.Cache.PrivateDocumentsMaxBytes), nil)
	e.vary = newLRU[[]string](varyEntries, 0, nil)
	e.volatile = newLRU[time.Time](volatileEntries, 0, nil)
	e.noRoom = newLRU[time.Time](volatileEntries, 0, nil)
	e.op = newOperation()
	e.watchDisable()
	return e, nil
}

func (e *engine) now() time.Time { return e.nowFunc() }

// anonymousReads is the handshake's anonymousReads (R-BAS-019): an anonymous request is admitted exactly
// while it is true; before the first handshake it is not known and nothing is admitted (Q-BAS-99).
func (e *engine) anonymousReads() bool {
	st := e.d.Link.State()
	return st.Handshaken && st.AnonymousReads
}

// Start implements [Engine].
func (e *engine) Start(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.started {
		return errors.New("engine: already started")
	}
	e.started = true
	ctx, e.cancel = context.WithCancel(ctx)
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		t := time.NewTicker(janitorEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				e.janitor()
			}
		}
	}()
	return nil
}

// janitorEvery is how often the janitor runs.
const janitorEvery = time.Minute

// Drain implements [Engine].
func (e *engine) Drain(ctx context.Context) error {
	e.mu.Lock()
	cancel := e.cancel
	e.draining = true
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() { e.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// background runs f in a goroutine the engine waits for in Drain; after Drain began it runs nothing and
// reports false.
func (e *engine) background(f func()) bool {
	e.mu.Lock()
	if e.draining {
		e.mu.Unlock()
		return false
	}
	e.wg.Add(1)
	e.mu.Unlock()
	// A fill or a refresh runs here, outside the recovery of the request: a panic is logged with its stack and ends that work, never
	// the role (R-ARCH-028). What waits on the work is released by the work's own deferred calls (fillRun.run).
	panics.Go(e.log, "background work of the engine", f, func(error) { e.wg.Done() })
	return true
}

// Ready implements [Engine]: the cache backend's first check (R-BAS-043).
func (e *engine) Ready(ctx context.Context) error { return e.d.Cache.Ready(ctx) }

// janitor drops what no answer can use any more (R-BAS-026): answers past period and grace, the feed entries
// older than the longest answer, the negative entries past their period (R-BAS-024), the registries' expired items.
func (e *engine) janitor() {
	now := e.now()
	e.answers.prune(now)
	e.d.Link.Feed().Prune(answers.PruneCutoff(now, e.cfg.Answers.Period, e.cfg.Answers.GracePeriod))
	e.neg.retain(func(_ lruKey, n *negEntry) bool { return now.Before(n.StoredAt.Add(e.cfg.Cache.NegativePeriod)) })
	running := func(_ lruKey, until time.Time) bool { return now.Before(until) }
	e.volatile.retain(running)
	e.noRoom.retain(running)
	e.noOffer.retain(running)
}
