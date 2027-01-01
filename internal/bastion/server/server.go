// Package server is the process of the role bastion (R-BAS-001, R-BAS-043, R-BAS-044): the configuration is
// loaded and validated by internal/config, the token file and the signing key are read, the cache backend, the
// shared state, the guard, the client of the main installation with its budget, the link, the token reloader
// and the download buffer are built, the TLS material of the two listeners is loaded and reloaded, and two
// listeners serve: the client listener, which hands every request to the engine, and the ops listener with
// /healthz, /readyz and /metrics.
//
// It enables none of the main installation's subsystems: no PostgreSQL pool, no object-store client for the
// main installation's blobs, no job runner, no format route table, no management API, no login (R-BAS-001); its
// web interface is a bundle of its own over the public catalogue (internal/bastion/gui, R-BAS-116). The archtest rule of R-BAS-001 holds its imports to the platform packages.
//
// The server runs the loops of the pieces; the engine runs only its own janitor. Start order (R-BAS-043): the
// token file, the signing key, the CA file of the main installation, the TLS material and the dependencies are
// read when the server is built, so a defect stops startup before a port is bound; then the ops listener, then
// the client listener; readiness follows the cache backend's first check. The link (handshake, feed history,
// reachability), the token reloader, the download buffer and the cache sweeper then run in the background and
// do not gate readiness. Drain order (R-ARCH-024, R-BAS-043): readiness off, the drain delay, the client
// listener shuts down by the deadline, the sweeper and the buffer's flush loop stop, the engine drains, the
// download buffer is sent or spooled, then the link and the reloader stop, the ops listener last.
package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	place "github.com/guided-traffic/quader/internal/bastion/budget"
	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/catalogue"
	"github.com/guided-traffic/quader/internal/bastion/downloads"
	"github.com/guided-traffic/quader/internal/bastion/engine"
	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/gui"
	"github.com/guided-traffic/quader/internal/bastion/handover"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/legal"
	"github.com/guided-traffic/quader/internal/bastion/link"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	bmetrics "github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/settings"
	"github.com/guided-traffic/quader/internal/bastion/shared"
	"github.com/guided-traffic/quader/internal/bastion/throughput"
	"github.com/guided-traffic/quader/internal/bastion/usage"
	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/observability/health"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/tlsfiles"
)

// Options configure a Bastion process.
type Options struct {
	// Loaded is the configuration of the role (config.LoadBastion).
	Loaded *config.BastionLoaded
	// Environ is the process environment; nil means os.Environ.
	Environ []string
	// LogWriter receives the JSON log; nil means os.Stdout.
	LogWriter io.Writer
	// DrainDelay replaces config.BastionShutdownDrainDelay, the time between the readiness flip and the stop of
	// the client listener; tests set it short. Production leaves it zero.
	DrainDelay time.Duration
	// Deps lets a test replace what the server builds from the configuration (the cache, the guard, the shared
	// state, the buffer) before the link is wired over the client. Production passes nil.
	Deps func(*engine.Deps)
}

// Server is one running Bastion replica.
type Server struct {
	o   Options
	cfg *config.BastionConfig

	instance string
	// goLimit is the Go memory limit in effect, 0 when none is known (R-HA-036): the connections are sized from it.
	goLimit int64
	log     *slog.Logger
	logging *observability.Logging
	metrics *observability.Metrics
	bm      *bmetrics.Metrics
	tracer  *observability.Tracer
	tlsm    *tlsfiles.Metrics
	health  *health.Health
	engine  engine.Engine
	deps    engine.Deps
	// legal are the imprint and the privacy notice of the role's ui.legal, rendered in New (R-BAS-100); the web interface serves
	// them.
	legal *legal.Pages
	// gui is the read-only web interface (R-BAS-116 to R-BAS-120), mounted on the client listener before the engine.
	gui *gui.Handler
	// catalogue is the public catalogue of the web interface (R-BAS-109 to R-BAS-113): its sync runs beside the link, and its
	// reader is what the web interface serves from.
	catalogue *catalogue.Catalogue

	clientTLS, opsTLS *httpserver.ListenerTLS
	client, ops       *httpserver.Server

	link     *link.Link
	reloader *mainclient.Reloader
	holder   *mainclient.Holder
	// configuration is the configuration the replica applies (R-BAS-093): the built-in one at first, the stored one from
	// Start, the main installation's from the first handshake.
	configuration *settings.Holder
	// reporting is the usage and the state every flush of the download buffer carries (R-LIM-045).
	reporting *reporting

	started    atomic.Bool
	healthStop context.CancelFunc
	engineStop context.CancelFunc
	// reportStop stops the download buffer's flush loop and sweepStop the cache sweeper (before the drain),
	// linkStop the link and the token reloader (after it).
	reportStop context.CancelFunc
	sweepStop  context.CancelFunc
	linkStop   context.CancelFunc
	bg         sync.WaitGroup
	fatal      chan error
	// closers are released at the end: the Valkey client and the guard's loop.
	closers []io.Closer
}

var errStarting = errors.New("starting")

// Run starts a replica and serves until ctx ends or a listener fails, then shuts down in the order of
// R-ARCH-024.
func Run(ctx context.Context, o Options) error {
	s, err := New(o)
	if err != nil {
		return err
	}
	if err := s.Start(ctx); err != nil {
		s.abort()
		return err
	}
	var fatal error
	select {
	case <-ctx.Done():
	case fatal = <-s.fatal:
	}
	return errors.Join(fatal, s.Shutdown(context.WithoutCancel(ctx)))
}

// New reads everything a defect of which must stop startup (R-BAS-006, R-BAS-032, R-BAS-043) and builds the
// replica; nothing is bound and nothing runs.
func New(o Options) (*Server, error) {
	if o.Loaded == nil || o.Loaded.Config == nil {
		return nil, errors.New("bastion: no configuration")
	}
	cfg := o.Loaded.Config
	environ := o.Environ
	if environ == nil {
		environ = os.Environ()
	}
	s := &Server{o: o, cfg: cfg, instance: instanceName(environ), fatal: make(chan error, 1)}
	s.logging = observability.NewLogging(cfg.Log.Log(), o.LogWriter, observability.WithIdentity(s.instance, config.BastionRole))
	s.log = s.logging.Logger()
	s.setMemoryLimit(environ)
	s.metrics = observability.NewMetrics(config.BastionRole, observability.WithMetricsConfig(cfg.MetricsSection()))
	var err error
	if s.bm, err = bmetrics.New(s.metrics.Registry()); err != nil {
		return nil, err
	}
	if s.tlsm, err = tlsfiles.NewMetrics(s.metrics.Registry()); err != nil {
		return nil, err
	}
	s.tracer, err = observability.Tracing(cfg.Tracing.Tracing(),
		observability.WithTraceResource(s.instance, config.BastionRole, buildinfo.Get().Version),
		observability.WithTraceMetrics(s.metrics), observability.WithTraceLogger(s.log))
	if err != nil {
		return nil, err
	}
	s.health = health.New(cfg.HealthSection(), health.WithLogger(s.log.With("component", "health")),
		health.WithIdentity(s.instance, config.BastionRole), health.WithObserver(s.checkObserver()))
	if s.legal, err = legal.New(cfg.UI.Legal, cfg.Server.BaseURL); err != nil {
		return nil, err
	}
	if s.deps, err = s.buildDeps(); err != nil {
		s.closeAll()
		return nil, err
	}
	if s.engine, err = engine.New(s.deps); err != nil {
		s.closeAll()
		return nil, err
	}
	if s.reporting != nil {
		// The status confirms the disable with the way the replica applies and the requests it runs (R-BAS-133).
		s.reporting.operation = s.engine.Operation
	}
	if s.gui, err = s.newGUI(); err != nil {
		s.closeAll()
		return nil, err
	}
	if err := s.startTLS(); err != nil {
		s.closeAll()
		return nil, err
	}
	return s, nil
}

// setMemoryLimit sets the Go memory limit (R-HA-036) before the replica builds what it holds, and logs it.
func (s *Server) setMemoryLimit(environ []string) {
	limit, source := s.cfg.Runtime.ApplyGoMemoryLimit(environ)
	s.goLimit = limit
	if limit <= 0 {
		s.log.Warn("no memory limit is known (runtime.memory_limit_bytes, GOMEMLIMIT): the replica's memory is not bounded")
		return
	}
	s.log.Info("memory limit", "go_memory_limit_bytes", limit, "source", source)
}

// newGUI builds the web interface over the catalogue, the legal pages and the guard, whose class gui counts every request of it
// (Q-LIM-307), with the class's figures of the configuration the request read for the RateLimit fields of a refusal.
func (s *Server) newGUI() (*gui.Handler, error) {
	return gui.New(gui.Options{
		Catalogue: s.catalogue, Legal: s.legal, BaseURL: s.cfg.Server.BaseURL, Guard: s.deps.Guard, Quiet: engine.MarkQuiet,
		Flood:      func(ctx context.Context) settings.Flood { return s.configuration.For(ctx).Flood },
		TimeFormat: func() string { return s.configuration.Current().Configuration.Display.TimeFormat },
		Theme:      func() string { return s.configuration.Current().Configuration.Display.Theme },
		Locale:     func() string { return s.configuration.Current().Configuration.Display.DefaultLocale },
		Disabled:   func() bool { return s.configuration.Current().Disabled != "" },
		Log:        s.log.With("component", "gui"),
	})
}

// instanceName is the pod name for the logs, the metrics and Quader-Bastion-Replica.
func instanceName(environ []string) string {
	env := map[string]string{}
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	for _, k := range []string{"QUADER_POD_NAME", "POD_NAME"} {
		if env[k] != "" {
			return env[k]
		}
	}
	if h, err := os.Hostname(); err == nil && h != "" {
		return fmt.Sprintf("%s-%d", h, os.Getpid())
	}
	return "quader-bastion"
}

func (s *Server) checkObserver() health.Observer {
	passing := s.metrics.NewGaugeVec("quader_health_check_passing", "1 while the readiness check passes, 0 while it fails.", "name")
	return func(name string, ok bool) {
		v := 0.0
		if ok {
			v = 1
		}
		passing.WithLabelValues(name).Set(v)
	}
}

// buildDeps reads the token file and the signing key and assembles the engine's dependencies from the
// configuration: the shared state and the guard, the cache with its backend, the client of the main
// installation with its budget, the link and the download buffer (R-BAS-043).
func (s *Server) buildDeps() (engine.Deps, error) {
	b := s.cfg.Bastion
	tok, err := mainclient.ReadTokenFile(b.Main.TokenFile)
	if err != nil {
		s.bm.TokenReloads.WithLabelValues(bmetrics.ReloadRefused).Inc()
		return engine.Deps{}, fmt.Errorf("bastion.main.token_file %s: %w", b.Main.TokenFile, err)
	}
	s.bm.TokenReloads.WithLabelValues(bmetrics.ReloadLoaded).Inc()
	s.log.Info("bastion token loaded", "hint", tok.Hint)
	key, err := os.ReadFile(b.SigningKeyFile)
	if err != nil {
		return engine.Deps{}, fmt.Errorf("bastion.signing_key_file: %w", err)
	}
	signer, err := cache.NewSigner(key)
	if err != nil {
		return engine.Deps{}, fmt.Errorf("bastion.signing_key_file %s: %w", b.SigningKeyFile, err)
	}
	s.exportConstants()
	c, err := cache.New(context.Background(), b.Cache, signer, cache.Options{
		Metrics: s.bm, Logger: s.log.With("component", "cache"), TempDir: os.TempDir(), Replicas: b.Replicas,
		CatalogueMaxBytes: int64(b.GUI.MaxBytes),
	})
	if err != nil {
		return engine.Deps{}, fmt.Errorf("bastion.cache: %w", err)
	}
	// The configuration the guard, the ceiling and the slots read their figures from; the link applies every handshake's
	// whole (R-BAS-093) and the cache backend keeps it for a restart (Q-BAS-327).
	s.configuration = settings.New(settings.Options{Store: c, Metrics: s.bm, Log: s.log})
	st, g, err := s.openShared(signer)
	if err != nil {
		return engine.Deps{}, err
	}
	slots := s.configuration.Current().Slots
	budget := mainclient.NewBudget(mainclient.BudgetOptions{
		MaxConcurrent: slots.MaxConcurrent, Replicas: b.Replicas, AnonymousShare: slots.AnonymousShare, QueueTimeout: slots.QueueTimeout,
		Ceiling: guard.NewCeiling(st, s.configuration.For), Metrics: s.bm,
	})
	// The throughput between the main installation and the Bastion (R-BAS-097): one pacer per replica over the shared byte
	// counters, which the client admits every forward through and the engine paces a handover's direct read with.
	pacer := throughput.New(throughput.Options{Bytes: st.Bytes, Figures: s.configuration.Current, Metrics: s.bm})
	s.configuration.Watch(func(a *settings.Applied) {
		budget.Resize(a.Slots.MaxConcurrent, a.Slots.AnonymousShare, a.Slots.QueueTimeout)
		pacer.Export(a)
	})
	s.holder = mainclient.NewHolder(tok)
	edge := iface.EdgeLimit{}
	if b.EdgeLimit.Enabled {
		edge = iface.EdgeLimit{RequestsPerSecond: b.EdgeLimit.RequestsPerSecond, Connections: b.EdgeLimit.Connections}
	}
	// The public catalogue survives a restart where the cache does: in a bucket or on a persistent volume (R-BAS-111).
	kept := b.Cache.Backend == "bucket" || b.Cache.Volume.Persistent
	// The outbound families, registered once and shared by the client of the main installation and the link client.
	out := outbound.NewMetrics(s.metrics)
	client, err := mainclient.New(mainclient.Options{
		URL: b.Main.URL, PackagesURL: b.Main.PackagesURL, BaseURL: s.cfg.Server.BaseURL, Replica: s.instance, Release: buildinfo.Get().Version, Tokens: s.holder,
		Budget: budget, Throughput: pacer, EdgeLimit: &edge, CatalogueKept: &kept,
		ConnectTimeout: b.Main.ConnectTimeout, ResponseHeaderTimeout: b.Main.ResponseHeaderTimeout, CAFile: b.Main.CAFile,
		Metrics: s.bm, Log: s.log, Tracer: s.tracer, Outbound: out, TLSMetrics: s.tlsm,
	})
	if err != nil {
		return engine.Deps{}, fmt.Errorf("bastion.main: %w", err)
	}
	// The link client of a handover: a client of its own with the trust and the timeouts of the connection to the main
	// installation, which refuses every host of the Bastion and of the main installation (R-BAS-074, Q-BAS-237).
	links, err := handover.New(handover.Options{
		Release: buildinfo.Get().Version, CAFile: b.Main.CAFile, ConnectTimeout: b.Main.ConnectTimeout,
		ResponseHeaderTimeout: b.Main.ResponseHeaderTimeout,
		RefusedHosts:          []string{s.cfg.Server.BaseURL, b.Main.URL, b.Main.PackagesURL},
		Metrics:               out,
	})
	if err != nil {
		return engine.Deps{}, fmt.Errorf("bastion.main: %w", err)
	}
	// The budgets of the Bastion's place (R-BAS-096) over the shared counters, and the usage they count for the reporting batch
	// (R-LIM-045).
	use := usage.New(0)
	budgets := place.New(place.Options{
		Limiter: st.Limiter, Counters: st.Budget, Counts: st.Counts, Usage: use, Metrics: s.bm, Log: s.log.With("component", "budget"),
		MaxInFlight: s.cfg.Server.MaxInFlight,
	})
	gi, _ := g.(*guard.Instance)
	s.reporting = &reporting{
		replica: s.instance, m: s.bm, usage: use, budgets: budgets, pacer: pacer, guard: gi, state: st, replicas: b.Replicas,
		minReplicas: b.MinReplicas, applied: s.configuration.Current,
		sharedCache: b.Cache.Backend == "bucket", now: time.Now,
	}
	d := engine.Deps{
		Config: s.cfg, Log: s.log.With("component", "engine"), Metrics: s.bm, Replica: s.instance, Release: buildinfo.Get().Version,
		Main: client, Cache: c, Shared: st, Guard: g, Handover: links, Throughput: pacer, Budgets: budgets,
	}
	if s.o.Deps != nil {
		s.o.Deps(&d)
	}
	// The status reports the handovers of the link client the engine reads with, a test's included (R-BAS-075).
	s.reporting.handovers = d.Handover.Outcomes()
	s.wireLink(&d)
	s.wireCatalogue(client, c, st, kept)
	// The anonymous catalog of the registry root is answered from the public catalogue (R-BAS-099 row 14, Q-BAS-565).
	d.Catalogue = s.catalogue
	return d, nil
}

// wireCatalogue builds the public catalogue of the web interface (W-35, R-BAS-109 to R-BAS-113): it reads the main installation
// through the client's catalogue routes, paced in the throughput's catalogue class, keeps its documents in the cache backend's
// tree of its own, follows the switches of the configuration the replica applies and the hooks of the link's feed. With the bucket
// backend and Valkey a lease lets one replica sync.
func (s *Server) wireCatalogue(client *mainclient.HTTPClient, c *cache.Cache, st *shared.State, kept bool) {
	g := s.cfg.Bastion.GUI
	bucket := s.cfg.Bastion.Cache.Backend == "bucket"
	o := catalogue.Options{
		Source: client, Store: c, SharedStore: bucket, Kept: kept, Replica: s.instance,
		PollInterval: g.PollInterval, StaleAfter: g.StaleAfter, MaxBytes: int64(g.MaxBytes), DocsIndexMaxBytes: int64(g.DocsIndexMaxBytes), Metrics: s.bm, Log: s.log,
	}
	if bucket && st != nil {
		// A nil lease (no Valkey, or Valkey unavailable) converts to a nil catalogue.Lease: every replica syncs.
		o.Lease = func() catalogue.Lease { return st.CatalogueLease() }
	}
	// A disabled replica's sync pauses and its catalogue stays as it is; an enable wakes the sync (R-BAS-133).
	o.Paused = func() bool { return s.configuration.Current().Disabled != "" }
	s.catalogue = catalogue.New(o)
	var disabled iface.DisableMode
	s.configuration.Watch(func(a *settings.Applied) {
		s.catalogue.SetSwitches(a.Configuration.Switches, a.Source != settings.SourceBuiltin)
		if disabled != "" && a.Disabled == "" {
			s.catalogue.Wake()
		}
		disabled = a.Disabled
	})
	s.link.OnFeed(s.catalogue.Feed)
}

// wireLink builds the link over the client the dependencies hold, wraps that client with the link's guard (a
// refused token or an interface mismatch in any answer makes the replica unreachable, a failing forward
// alone does not, Q-BAS-44), and builds the token reloader and the download buffer (unless a test replaced
// it). The buffer follows recordDownloads of the handshake and reports while the link is reachable.
func (s *Server) wireLink(d *engine.Deps) {
	b := s.cfg.Bastion
	s.link = link.New(link.Options{
		Client: d.Main, Config: link.ConfigFrom(s.cfg), Metrics: s.bm, Log: s.log, Tokens: s.holder, Configuration: s.configuration, Now: d.Now,
	})
	d.Main = s.link.Guard(d.Main)
	d.Link = s.link
	s.reloader = mainclient.NewReloader(mainclient.ReloaderOptions{
		Path: b.Main.TokenFile, Interval: b.Main.TokenReloadInterval, Holder: s.holder, Metrics: s.bm,
		Log: s.log.With("component", "token"), OnChange: func(mainclient.Token) { s.link.TokenChanged() }, Now: d.Now,
	})
	if d.Downloads == nil {
		o := downloads.ReporterOptions{
			Config: b.Audit, Replica: s.instance, Sender: d.Main, Reachable: s.link.Reachable, Metrics: s.bm, Log: s.log, Now: d.Now,
			Spool: d.Cache.Backend(),
		}
		if s.reporting != nil {
			o.Usage, o.Status = s.reporting.usage.Drain, s.reporting.status
		}
		if d.Shared != nil && d.Shared.Flights != nil {
			o.Claim = d.Shared.Flights.TryAcquire
		}
		d.Downloads = downloads.NewReporter(o)
	}
	if rp, ok := d.Downloads.(*downloads.Reporter); ok {
		s.addServedCheck(rp, d.Now)
	}
	buf := d.Downloads
	s.link.Watch(func(st link.State) { buf.SetEnabled(st.Handshaken && st.RecordDownloads) })
}

// addServedCheck registers the reported check servedDownloads (R-BAS-140): it fails while the replica's last report of the downloads
// it served from its cache, or its start before the first, lies longer than iface.ServedOverdue back, the age at which the main
// installation stops judging the download condition in the repositories the registration distributes. Like every reporter of the
// Bastion it never makes the replica unready (R-BAS-043): the Bastion serves on while the main installation is unreachable.
func (s *Server) addServedCheck(rp *downloads.Reporter, now func() time.Time) {
	if now == nil {
		now = time.Now
	}
	started := now()
	s.health.AddReported("servedDownloads", func(context.Context) error {
		since, what := rp.LastServedReport(), "the main installation last took this replica's report of the downloads it served from its cache"
		if since.IsZero() {
			since, what = started, "the main installation took no report of the downloads this replica served from its cache since its start"
		}
		if age := now().Sub(since); age > iface.ServedOverdue {
			return fmt.Errorf("%s at %s, %s ago; it judges no \"not downloaded for N days\" in the repositories this Bastion distributes "+
				"until the reports go through again", what, since.UTC().Format(time.RFC3339), age.Round(time.Second))
		}
		return nil
	})
}

// exportConstants sets the gauges that are configuration (R-BAS-040, R-BAS-041): the periods the alert rules
// read, the warning threshold and the Bastion's own interface version.
func (s *Server) exportConstants() {
	b := s.cfg.Bastion
	s.bm.GracePeriod.Set(b.Answers.GracePeriod.Seconds())
	s.bm.AnswerPeriod.Set(b.Answers.Period.Seconds())
	s.bm.TokenWarnBefore.Set(b.Token.WarnBefore.Seconds())
	s.bm.InterfaceVersion.WithLabelValues(bmetrics.SideBastion).Set(iface.InterfaceVersion)
}

// startTLS builds the TLS of the two listeners (R-BAS-044, R-ARCH-035): one reloader per listener, the ops
// listener inheriting the client listener's pairs by default. A pair that does not load holds the first
// readiness, the listener binds and refuses handshakes until the files are valid; a later rotation that does
// not load keeps the previous pair and only counts and logs.
func (s *Server) startTLS() error {
	sec := s.cfg.ServerSection()
	var err error
	if s.opsTLS, err = httpserver.NewListenerTLS("ops", sec.OpsListenerTLS(), s.tlsOptions("ops")...); err != nil {
		return err
	}
	if s.opsTLS != nil {
		s.opsTLS.UseTemporaryCertificate(s.instance, s.tlsm, s.log.With("component", "tls", "listener", "ops"))
	}
	if s.clientTLS, err = httpserver.NewListenerTLS("client", sec.TLS, s.tlsOptions("client")...); err != nil {
		return err
	}
	return nil
}

func (s *Server) tlsOptions(listener string) []tlsfiles.Option {
	return []tlsfiles.Option{tlsfiles.WithMetrics(s.tlsm), tlsfiles.WithLogger(s.log.With("component", "tls", "listener", listener))}
}

// Health returns the readiness registry.
func (s *Server) Health() *health.Health { return s.health }

// Engine returns the request flow; tests use it.
func (s *Server) Engine() engine.Engine { return s.engine }

// Legal returns the imprint and the privacy notice rendered at start (R-BAS-100), for the Bastion's web interface.
func (s *Server) Legal() *legal.Pages { return s.legal }

// Catalogue returns the reader of the public catalogue (R-BAS-113), for the Bastion's web interface and the tests.
func (s *Server) Catalogue() catalogue.Reader { return s.catalogue }

// ClientAddr returns the bound address of the client listener; nil before Start.
func (s *Server) ClientAddr() net.Addr {
	if s.client == nil {
		return nil
	}
	return s.client.Addr()
}

// OpsAddr returns the bound address of the ops listener; nil before Start.
func (s *Server) OpsAddr() net.Addr {
	if s.ops == nil {
		return nil
	}
	return s.ops.Addr()
}

// Start binds the listeners and serves. It returns once both are bound and the replica is ready; a failure of
// a listener afterwards arrives on the channel Run watches.
func (s *Server) Start(ctx context.Context) error {
	s.log.Info("starting", "role", config.BastionRole, "instance", s.instance, "interface", iface.InterfaceVersion)
	s.health.AddReadiness("startup", func(context.Context) error {
		if !s.started.Load() {
			return health.WithReason(errStarting, "starting")
		}
		return nil
	}, false)
	s.addTLSReadiness()
	// The first check of the cache backend gates the first readiness; a later failure is reported, never unready
	// (R-BAS-043, R-BAS-030). The main installation gates nothing (Q-BAS-44).
	s.health.AddReadiness("cache", func(ctx context.Context) error {
		return health.WithReason(s.engine.Ready(ctx), "cache backend check failed")
	}, true)

	opsHandler := httpserver.OpsHandler(httpserver.OpsOptions{
		Live: s.health.LiveHandler(), Ready: s.health.ReadyHandler(), Metrics: s.metrics.Handler(),
		AccessLog: observability.RequestLog(s.log, s.metrics, observability.WithListener("ops"), observability.WithRequestRecords(s.cfg.Log.Request.OpsListener)),
		Log:       s.log,
	})
	var err error
	if s.ops, err = s.newServer("ops", s.cfg.Server.OpsListen, opsHandler, s.opsTLS); err != nil {
		return err
	}
	if err := s.ops.Bind(); err != nil {
		return err
	}
	s.serve(s.ops)
	hctx, hcancel := context.WithCancel(context.WithoutCancel(ctx))
	s.healthStop = hcancel
	s.bg.Add(1)
	go func() { defer s.bg.Done(); s.health.Run(hctx) }()
	s.log.Info("ops listener bound", "addr", s.ops.Addr().String())

	handler, err := s.clientHandler()
	if err != nil {
		return err
	}
	if s.client, err = s.newServer("client", s.cfg.Server.Listen, handler, s.clientTLS); err != nil {
		return err
	}
	ectx, ecancel := context.WithCancel(context.WithoutCancel(ctx))
	s.engineStop = ecancel
	if err := s.engine.Start(ectx); err != nil {
		return fmt.Errorf("engine: %w", err)
	}
	// Before the first request and before the first handshake: the configuration this replica or another one stored, so that a
	// replica started while the main installation is unreachable keeps the administrator's figures; without one the built-in
	// configuration holds (Q-BAS-327). The format table stored with it gives each format its error shape and its read routes with a
	// body until the first handshake (R-BAS-095); without one, the built-in table of this release does (Q-BAS-577). A cache backend
	// that cannot be read costs at most its timeout and stops nothing.
	formats, ok := s.configuration.LoadStored(ctx)
	if !ok {
		formats = settings.BuiltinFormats()
	}
	s.link.UseStartFormats(formats)
	// The stored state of the public catalogue: a replica that finds one serves its pages from it, with its age, also while the
	// main installation is unreachable (R-BAS-111). It gates nothing.
	s.catalogue.Load(ctx)
	if err := s.client.Bind(); err != nil {
		return err
	}
	s.serve(s.client)
	s.log.Info("client listener bound", "addr", s.client.Addr().String())
	s.started.Store(true)
	s.runLink(ctx)
	// The start-up check turned true: first readiness does not wait for the next tick.
	s.health.Refresh(ctx)
	return nil
}

// runLink starts the loops of the pieces the engine uses: the link (handshake, feed), the token reloader, the
// download buffer and the cache sweeper, which takes the sweep lease from the shared state (R-BAS-031). They do
// not gate readiness (R-BAS-043).
func (s *Server) runLink(ctx context.Context) {
	lctx, lcancel := context.WithCancel(context.WithoutCancel(ctx))
	s.linkStop = lcancel
	rctx, rcancel := context.WithCancel(context.WithoutCancel(ctx))
	s.reportStop = rcancel
	cctx, ccancel := context.WithCancel(context.WithoutCancel(ctx))
	s.sweepStop = ccancel
	s.bg.Add(5)
	go func() { defer s.bg.Done(); s.link.Run(lctx) }()
	go func() { defer s.bg.Done(); s.reloader.Run(lctx) }()
	go func() { defer s.bg.Done(); s.deps.Cache.RunSweeper(cctx, s.deps.Shared) }()
	// The public catalogue's sync stops with the sweeper, before the drain: it reads nothing a caller waits for.
	go func() { defer s.bg.Done(); s.catalogue.Run(cctx) }()
	go func() {
		defer s.bg.Done()
		if err := s.deps.Downloads.Run(rctx); err != nil {
			s.log.Warn("download buffer stopped", "error", err)
		}
	}()
}

func (s *Server) addTLSReadiness() {
	type named struct {
		name string
		l    *httpserver.ListenerTLS
	}
	listeners := []named{{"ops", s.opsTLS}, {"client", s.clientTLS}}
	have := false
	for _, x := range listeners {
		have = have || x.l != nil
	}
	if !have {
		return
	}
	s.health.AddReadiness("tls", func(context.Context) error {
		var errs []error
		for _, x := range listeners {
			if x.l == nil {
				continue
			}
			if err := x.l.Loaded(); err != nil {
				errs = append(errs, fmt.Errorf("%s listener: %w", x.name, err))
			}
		}
		return health.ConfigError(errors.Join(errs...), "certificate")
	}, true)
}

// newServer builds one listener. The client listener holds at most httpserver.ConnectionCap of server.max_in_flight connections
// open, 4,096 with the role's default, and no more than its memory holds (Q-ARCH-1081, Q-ARCH-40690); the ops listener is uncapped.
func (s *Server) newServer(name, addr string, h http.Handler, tls *httpserver.ListenerTLS) (*httpserver.Server, error) {
	sec := s.cfg.ServerSection()
	lg := s.log.With("component", "http", "listener", name)
	conns := 0
	var errLog *log.Logger // the ops listener: net/http's lines at WARN
	if name == "client" {
		conns = httpserver.ConnectionCap(sec.MaxInFlight, httpserver.NewConnectionBudget(s.goLimit))
		errLog = log.New(connLines{log: lg}, "", 0)
	}
	return httpserver.NewServer(httpserver.ServerConfig{
		Name: name, Addr: addr, Handler: h, TLS: tls, Log: lg, ErrorLog: errLog,
		ReadHeaderTimeout: sec.ReadHeaderTimeout, IdleTimeout: sec.IdleTimeout, MaxHeaderBytes: sec.MaxHeaderBytes,
		MaxConnections: conns, StallTimeout: sec.TransferStallTimeout, OnTransferCut: s.metrics.TransferCut,
	})
}

func (s *Server) serve(srv *httpserver.Server) {
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		if err := srv.Serve(); err != nil {
			select {
			case s.fatal <- err:
			default:
			}
		}
	}()
}

// clientHandler is the chain of the client listener: panic recovery, trace context, request log and metrics,
// the in-flight limit, the client address (R-ARCH-005 steps 1 to 5), then the web interface for `/`, `/ui` and
// everything below `/ui/` (R-BAS-116) and the engine for every other path. The engine decides by the path itself
// (R-BAS-018), so it is the router's fallback and the handler of the paths ServeMux would redirect. There is no authentication stage and no rate-limit stage: the engine's guard owns
// both (R-BAS-019, R-BAS-035).
func (s *Server) clientHandler() (http.Handler, error) {
	sec := s.cfg.ServerSection()
	router := httpserver.NewOpsRouter()
	front := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gui.Owns(r.URL.Path) {
			s.gui.ServeHTTP(w, r)
			return
		}
		s.engine.ServeHTTP(w, r)
	})
	router.SetFallback(front)
	router.HandleUncleaned("/", front)
	resolver, err := httpserver.NewResolver(sec.TrustedProxies, sec.BaseURL, nil,
		httpserver.WithForwardedHeader(httpserver.ForwardedHeader(sec.ForwardedHeader)))
	if err != nil {
		return nil, fmt.Errorf("server.trusted_proxies: %w", err)
	}
	return httpserver.Chain{
		Router: router, Log: s.log, Trace: s.tracer.MiddlewareFor(""), TraceID: observability.RequestID, AccessLog: s.requestLog(),
		OnRequest:   func(r *http.Request) { observability.RequestInfoFrom(r.Context()).SetHandler("bastion") },
		MaxInFlight: sec.MaxInFlight, Resolver: resolver, Annotate: annotate,
		Replica: s.instance, ReplicaHeader: httpserver.ReplicaNever, Draining: s.health.Draining,
		// Every problem of the client listener, the chain's own refusals included, has the type about:blank (R-BAS-099,
		// Q-BAS-321).
		RequestContext: errs.WithBastionAnswer,
	}.Handler(), nil
}

// requestLog is the request log of the client listener. A request the guard refused as quiet (an address on
// the block list, R-BAS-037) is counted in the metrics but not logged: the guard logs one line per block, not
// one per refused request. The engine marks the request in a slot this stage puts into the context; the
// logger below skips the record when the slot says so.
func (s *Server) requestLog() func(http.Handler) http.Handler {
	logger := slog.New(quietHandler{s.log.Handler()})
	reqLog := observability.RequestLog(logger, s.metrics, observability.WithListener("client"),
		observability.WithRequestRecords(s.cfg.Log.Request.Enabled), observability.WithDraining(s.health.Draining))
	return func(next http.Handler) http.Handler {
		inner := reqLog(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			inner.ServeHTTP(w, r.WithContext(engine.WithQuietSlot(r.Context())))
		})
	}
}

// quietHandler drops the records of requests the engine marked as quiet.
type quietHandler struct{ slog.Handler }

// Handle implements [slog.Handler].
func (h quietHandler) Handle(ctx context.Context, r slog.Record) error {
	if engine.Quiet(ctx) {
		return nil
	}
	return h.Handler.Handle(ctx, r)
}

// WithAttrs implements [slog.Handler].
func (h quietHandler) WithAttrs(a []slog.Attr) slog.Handler {
	return quietHandler{h.Handler.WithAttrs(a)}
}

// WithGroup implements [slog.Handler].
func (h quietHandler) WithGroup(n string) slog.Handler { return quietHandler{h.Handler.WithGroup(n)} }

// annotate records the resolved client address and the effective host for the request log.
func annotate(r *http.Request, info httpserver.RequestInfo) {
	ri := observability.RequestInfoFrom(r.Context())
	if info.Client.IsValid() {
		ri.SetRemoteAddr(info.Client.String())
	}
	ri.SetHost(info.Host)
}

func (s *Server) abort() {
	for _, stop := range []context.CancelFunc{s.engineStop, s.sweepStop, s.reportStop, s.linkStop} {
		if stop != nil {
			stop()
		}
	}
	if s.healthStop != nil {
		s.healthStop()
	}
	for _, srv := range []*httpserver.Server{s.client, s.ops} {
		if srv != nil {
			_ = srv.Close()
		}
	}
	s.bg.Wait()
	s.closeAll()
}

// Shutdown is the drain of R-BAS-043 and R-ARCH-024: readiness off, the drain delay, the client listener shuts
// down by the deadline, the engine drains, the ops listener last.
func (s *Server) Shutdown(ctx context.Context) error {
	var errsOut []error
	start := time.Now()
	s.log.Info("shutting down")
	s.health.SetDraining()
	sec := s.cfg.ServerSection()
	drain := config.BastionShutdownDrainDelay
	if s.o.DrainDelay > 0 {
		drain = s.o.DrainDelay
	}
	deadline := start.Add(drain + sec.ShutdownTimeout)
	if s.client != nil {
		s.log.Info("draining", "delay", drain.String())
		sleep(ctx, drain)
		sctx, cancel := context.WithDeadline(ctx, deadline)
		if err := s.client.ShutdownBy(sctx, deadline.Add(httpserver.DefaultCommitGrace)); err != nil {
			s.log.Warn("client listener", "error", err)
		}
		cancel()
	}
	if s.engineStop != nil {
		s.engineStop()
	}
	if s.sweepStop != nil {
		s.sweepStop()
	}
	if s.reportStop != nil {
		s.reportStop() // the flush loop stops; Drain sends what is left
	}
	dctx, dcancel := context.WithDeadline(ctx, deadline.Add(config.ShutdownMargin/2))
	if err := s.engine.Drain(dctx); err != nil {
		errsOut = append(errsOut, fmt.Errorf("drain engine: %w", err))
	}
	// The buffer is sent or spooled after the last request that could add to it (R-BAS-039).
	if err := s.deps.Downloads.Drain(dctx); err != nil {
		errsOut = append(errsOut, fmt.Errorf("drain downloads: %w", err))
	}
	dcancel()
	if s.linkStop != nil {
		s.linkStop()
	}
	opsBy := time.Now().Add(config.ShutdownMargin / 2)
	octx, ocancel := context.WithDeadline(ctx, opsBy)
	if s.ops != nil {
		// A probe or a scrape is never committing: its connection is held no longer than the listener's own bound.
		_ = s.ops.ShutdownBy(octx, opsBy)
	}
	ocancel()
	if s.healthStop != nil {
		s.healthStop()
	}
	s.bg.Wait()
	s.closeAll()
	_ = s.tracer.Shutdown(ctx)
	s.log.Info("stopped", "took", time.Since(start).Round(time.Millisecond).String())
	return errors.Join(errsOut...)
}

// sleep waits for d or the end of ctx.
func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}
