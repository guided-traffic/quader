package app

import (
	"context"
	"errors"
	"sync"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/invalidation"
	"github.com/guided-traffic/quader/internal/repository"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
	"github.com/guided-traffic/quader/internal/virtual"
)

// AreaMirrorEngine is the remote engine and the format host behind the background requests of a process (Q-ARCH-316,
// docs/developer/mirror.md). In the roles all and web they are the ones the role has for its clients, so a client fetch pre-empts a
// pass in the process (R-REPO-055). In the roles worker and api the area builds an engine of its own, with caches sized for background
// requests and a slot limit that does not divide by the replicas that fill client misses. In the role worker its host is also the one
// the jobs that carry a caller ask: a copy, a move and a restore are answered there as the client path answers (Q-ARCH-26810).
const AreaMirrorEngine Area = "mirror-engine"

// mirrorEngineArea is the result: the builder that makes the host on its first use. The step cannot fail; building can (the format
// registry, the key ring, a start-up error of a component), and a failure is reported by the first job that needs the host and
// tried again by the next one (Q-ARCH-312).
type mirrorEngineArea struct{ b *mirrorHostBuilder }

// The sizes of the background engine's caches in a worker (Q-ARCH-317): the client-sized defaults (128 MiB of metadata bytes,
// 100,000 negative entries, an 8 MiB query cache) would sit under the worker's 1 GiB limit for a process that serves no client.
const (
	backgroundMetadataCacheBytes = 16 << 20
	backgroundNegativeL1Entries  = 10000
)

// wireMirrorEngine prepares the host's builder from the areas every role has and, in the roles all and web, the engine and the host of
// the client path. Where jobs are claimed and no format host is built (the role worker), the builder's host is the process's host, and
// the signature gate classifies through it: the gate's classifier is bound here, before a job runs, and builds the host when it is
// first asked; a host that cannot be built is the gate's error, so the gate refuses.
func (a *App) wireMirrorEngine(_ context.Context, in infra, px proxyArea, inv invalidationArea, fa filesArea, vr virtualArea, vz vulnArea, mw malwareArea,
	sg signaturesArea, fm formatsArea, repo repositoryArea, eng proxyEngineArea, fh formatHostArea,
) (mirrorEngineArea, error) {
	b := &mirrorHostBuilder{
		a: a, in: in, px: px, inv: inv, fa: fa, vr: vr, vz: vz, mw: mw, sg: sg, fm: fm, repo: repo, shared: eng, sharedHost: fh,
		forJobs: a.sub.JobLoops && !a.sub.Has(AreaFormatHost),
	}
	if b.forJobs {
		sg.gate.SetClassifier(b.classify)
	}
	return mirrorEngineArea{b: b}, nil
}

// seamHost is the format host the files layer asks (formathost.NewFilesSeam): the one the role built for its clients or its management
// API, else, in a worker, the builder's, built on the first question. A build that fails is the answer, and the next question builds
// again (Q-ARCH-312).
func (a *App) seamHost() (formats.Host, error) {
	if h, ok := a.host.get(); ok {
		return h, nil
	}
	if b := part[mirrorEngineArea](a.parts).b; b != nil && b.forJobs {
		return b.jobHost()
	}
	return nil, errors.New("formats: this replica has no host")
}

// mirrorHost returns the host of this process's passes (mirror.Host, Q-ARCH-288). It builds on its first call.
func (a *App) mirrorHost() mirror.Host { return &lazyMirrorHost{a: a} }

// lazyMirrorHost asks the area's builder on every call: a build that failed is tried again, a build that succeeded is kept.
type lazyMirrorHost struct{ a *App }

var _ mirror.Host = (*lazyMirrorHost)(nil)

func (l *lazyMirrorHost) resolve() (*formathost.MirrorHost, error) {
	b := part[mirrorEngineArea](l.a.parts).b
	if b == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "This process has no mirror engine area: it runs no passes.")
	}
	return b.get()
}

// Ready implements [mirror.Host]: the error of building the host, if it failed; the next call builds again what is missing.
func (l *lazyMirrorHost) Ready(ctx context.Context) error {
	h, err := l.resolve()
	if err != nil {
		return err
	}
	return h.Ready(ctx)
}

// Lister implements [mirror.Host].
func (l *lazyMirrorHost) Lister(format string) (discover.Lister, bool) {
	h, err := l.resolve()
	if err != nil {
		l.a.log.Warn("the mirror host cannot be built; no repository of this process is mirrored until it can", "error", err)
		return nil, false
	}
	return h.Lister(format)
}

// Admits implements [mirror.Host].
func (l *lazyMirrorHost) Admits(ctx context.Context, repo repository.Repository) (func(name string) bool, error) {
	h, err := l.resolve()
	if err != nil {
		return nil, err
	}
	return h.Admits(ctx, repo)
}

// Upstream implements [mirror.Host].
func (l *lazyMirrorHost) Upstream(repo repository.Repository, pass mirror.Pass) (discover.Upstream, error) {
	h, err := l.resolve()
	if err != nil {
		return nil, err
	}
	return h.Upstream(repo, pass)
}

// Fill implements [mirror.Host].
func (l *lazyMirrorHost) Fill(ctx context.Context, repo repository.Repository, pass mirror.Pass, item discover.Item) (mirror.FillResult, error) {
	h, err := l.resolve()
	if err != nil {
		return mirror.FillResult{}, err
	}
	return h.Fill(ctx, repo, pass, item)
}

// mirrorHostBuilder builds the host in stages and keeps what succeeded, so that a retry never builds a stage twice: a cache
// registered twice panics, a flight lock registers its metrics once, a component started twice runs twice.
type mirrorHostBuilder struct {
	a          *App
	in         infra
	px         proxyArea
	inv        invalidationArea
	fa         filesArea
	vr         virtualArea
	vz         vulnArea
	mw         malwareArea
	sg         signaturesArea
	fm         formatsArea
	repo       repositoryArea
	shared     proxyEngineArea // the engine of the client path, in the roles all and web
	sharedHost formatHostArea
	// forJobs: the process claims jobs and has no other format host (the role worker), so the host is built with what a job's caller is
	// answered by, and is the process's host (App.host).
	forJobs bool

	mu      sync.Mutex
	flights kv.FlightLock
	set     *invalidation.Set // the worker's own set of cache invalidations (R-REPO-045), started once
	engine  *proxy.Engine
	started bool
	virtual *virtual.Resolver // the engine of the shadowing check of a job's write, where forJobs
	host    *formathost.Host
	built   *formathost.MirrorHost
}

// jobHost builds the host, if it is not built yet, and returns it as the process's.
func (b *mirrorHostBuilder) jobHost() (*formathost.Host, error) {
	if _, err := b.get(); err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.host, nil
}

// classify is the signature gate's classifier in a worker (sgate.Classifier).
func (b *mirrorHostBuilder) classify(ctx context.Context, repo sgate.Repo, items []sgate.Item) ([]sgate.Subject, error) {
	h, err := b.jobHost()
	if err != nil {
		return nil, err
	}
	return h.GateClassify(ctx, repo, items)
}

func (b *mirrorHostBuilder) get() (*formathost.MirrorHost, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.built != nil {
		return b.built, nil
	}
	if b.shared.engine != nil && b.sharedHost.host != nil {
		h, ok := b.sharedHost.host.(*formathost.Host)
		if !ok {
			return nil, errors.New("app: the format host of this process is not a *formathost.Host")
		}
		mh, err := formathost.NewMirrorHost(h, b.shared.engine)
		if err != nil {
			return nil, err
		}
		b.built = mh
		return mh, nil
	}
	if b.in.db == nil || b.fa.items == nil || b.fa.decider == nil || b.px.clients == nil || b.in.changes == nil || b.forJobs && b.vr.routing == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The format host of this process's background requests and jobs needs the database, the item store, the decision point, the routing of the virtual repositories, the upstream clients and the change log, which this process has not wired.")
	}
	if err := b.buildEngine(); err != nil {
		return nil, err
	}
	if err := b.buildHost(); err != nil {
		return nil, err
	}
	mh, err := formathost.NewMirrorHost(b.host, b.engine)
	if err != nil {
		return nil, err
	}
	b.built = mh
	return mh, nil
}

// buildHost builds the format host over the engine, once, and binds every format to it: a format registers its metrics when it is bound,
// so a process binds one host.
func (b *mirrorHostBuilder) buildHost() error {
	if b.host != nil {
		return nil
	}
	a := b.a
	pkgs, err := packages.NewStore(b.in.db)
	if err != nil {
		return err
	}
	markup, err := a.hostMarkup()
	if err != nil {
		return err
	}
	o := formathost.Options{
		Markup: markup,
		Runner: b.in.db, Decider: b.fa.decider, Items: b.fa.items, Packages: pkgs, Deps: b.fm.deps, Engine: b.engine, Detach: a.memGuard.Flight,
		Vuln: b.vz.hostPorts(), Enforce: b.vz.enforcer, Repos: b.repo.reader, Log: a.log.With("component", "formats"),
	}
	if b.forJobs {
		if err := b.answerCallers(&o); err != nil {
			return err
		}
	}
	h, err := formathost.New(o)
	if err != nil {
		return err
	}
	var met *observability.Metrics
	if a.tele != nil {
		met = a.tele.metrics
	}
	for _, f := range formats.List() {
		if bd, ok := f.(hostBinder); ok {
			bd.Bind(h, a.cfg, met)
		}
	}
	b.host = h
	if b.forJobs {
		a.host.set(h)
	}
	return nil
}

// answerCallers adds what a job that carries a caller is answered by, as wireFormatHost sets it for the client path: the shadowing check
// on a virtual engine over this process's remote engine, the malware and the signature gate, and the records of a refusal and of a probe
// (Q-ARCH-26810). What stands behind a request alone stays out: a job holds its credential in its own transaction, and the worker has no
// listener. The virtual engine merges no document here, so it has no cache and hears no signal; it is built once, whatever fails after it.
func (b *mirrorHostBuilder) answerCallers(o *formathost.Options) error {
	a := b.a
	if b.virtual == nil {
		eng, err := a.newVirtualEngine(virtualEngineParts{
			in: b.in, routing: b.vr.routing, decider: b.fa.decider, repos: b.repo.reader, deps: b.fm.deps, items: b.fa.items, engine: b.engine,
		})
		if err != nil {
			return err
		}
		b.virtual = eng
	}
	resolver, err := formathost.NewResolver(b.virtual, a.readScoper(), nil, b.in.readSets)
	if err != nil {
		return err
	}
	o.Resolver, o.Malware, o.SignatureGate = resolver, b.mw.gate, b.sg.gate
	if v := a.signatureVerdicts(); v != nil {
		o.Verdicts = v
	}
	o.Refusals, o.Downloads, o.ProbeMetrics = a.deliveryRecorder(), probeDownloads{a}, a.probeMetrics()
	o.DownloadBuffer = int(a.cfg.Storage.Download.BufferSize)
	return nil
}

// buildEngine builds the worker's own engine: the stages flight lock, engine and start are each done once.
func (b *mirrorHostBuilder) buildEngine() error {
	a := b.a
	if b.flights == nil {
		b.flights = kv.NewFlightLock(b.in.vk, kv.FlightLockOptions{
			TTL: a.cfg.Cluster.FlightLockTTL, PollInterval: a.cfg.Proxy.LockPollInterval(),
			InstanceUID: a.id.UID, Registerer: a.tele.metrics.Registry(),
		})
	}
	if b.set == nil {
		// A worker has no client listener and so no set of invalidations; the engine's freshness rules (R-REPO-027, R-REPO-045)
		// need one, or a pass would read a document an invalidation made stale as fresh.
		if b.inv.set != nil {
			b.set = b.inv.set
		} else {
			set, err := invalidation.NewSet(invalidation.SetOptions{
				Runner: b.in.db, Changes: b.in.changes, SafetyInterval: a.cfg.Cache.SnapshotSafetyTTL, Log: a.log.With("component", "invalidation"),
			})
			if err != nil {
				return err
			}
			if err := a.startComponent(context.Background(), &invalidationComponent{set: set}); err != nil {
				return err
			}
			b.set = set
		}
	}
	if b.engine == nil {
		opts := proxy.Options{
			Runner: b.in.db, Items: b.fa.items, Blobs: b.in.blobs, Spool: b.in.blobs.Spool(), Flights: b.flights, Negatives: kv.NewNegativeStore(b.in.vk),
			Pace:    kv.NewPace(b.in.vk, nil),
			Changes: b.in.changes, Clients: b.px.clients, Invalid: b.set, Caches: b.in.caches,
			// The engine of a worker serves no client: it is not one of the replicas that fill client misses, and its background
			// slots must reach the share B of the repository, which a division by their number would not (Q-ARCH-317).
			Replicas: nil,
			// B is the installation's: the workers that run jobs of one remote divide it (R-REPO-055, Q-HA-585).
			BackgroundShare: jobs.NewBackgroundRuns(b.in.db.Main(), a.id.UID, a.log.With("component", "jobs")).Share,
			Audit:           b.in.rec, Config: backgroundProxyConfig(a.cfg.Proxy), Enforce: b.vz.enforcer, SafetyTTL: a.cfg.Cache.SnapshotSafetyTTL,
			Metrics: a.tele.metrics.Registry(), Log: a.log.With("component", "proxy"),
			// A fetch outlives the request or the run that started it (Q-ARCH-1566), here as on a replica that serves clients.
			Detach:        a.memGuard.Flight,
			GlobalOffline: a.offlineForMaintenance(b.in), OfflineCut: a.offlineCut(b.in),
			// The role api built the read-only view of the remote members first; the engine shares its caches, which a process registers
			// once (remote-curation.md Q-CUR-163).
			View: part[virtualEngineArea](a.parts).view,
			// The system's upstream work of the worker (a mirror pass, the image scanning's database task) is recorded under the subject
			// system of its repository and limited by nothing (usage-and-limits.md Q-LIM-19, vulnerability-scanning.md R-VULN-044): the
			// engine charges a background request without a charge of its own to Limits.System.
			Limits: part[downloadLimitsArea](a.parts).engine,
			// The fills of the worker are downloads from upstreams too: a pass's, a queue row's, the image database's (R-OPS-049).
			Downloads: part[upstreamDownloadsArea](a.parts).downloads(),
			// A request that came back from a remote's upstream is not fetched again (R-REPO-025).
			HopMark: &a.hop,
		}
		if b.in.vk != nil { // a nil *kv.Valkey in the interface would not be nil
			opts.Lookups = b.in.vk
		}
		if b.in.signals != nil {
			opts.Signals = b.in.signals
		}
		if a.uploads != nil { // a pass's fill above one part is staged as a client's is (R-STOR-118)
			opts.Stager = a.uploads
		}
		e, err := proxy.New(opts)
		if err != nil {
			return err
		}
		a.tele.metrics.Repos().OnForget(e.Forget)
		b.engine = e
	}
	if !b.started {
		if err := a.startComponent(context.Background(), b.engine); err != nil {
			return err
		}
		b.started = true
	}
	return nil
}

// backgroundProxyConfig is the proxy section for an engine that serves background requests only: the caches that a client's hit
// uses are small, and the query cache of pass-through searches is off.
func backgroundProxyConfig(p config.Proxy) config.Proxy {
	p.MetadataCacheBytes = min(p.MetadataCacheBytes, backgroundMetadataCacheBytes)
	p.NegativeL1Entries = min(p.NegativeL1Entries, backgroundNegativeL1Entries)
	p.QueryCacheBytes = 0
	return p
}
