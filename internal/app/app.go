package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/backup/platform"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/journal"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/scrub"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/docserver"
	apkdata "github.com/guided-traffic/quader/internal/formatdata/apk"
	conandata "github.com/guided-traffic/quader/internal/formatdata/conan"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	mavendata "github.com/guided-traffic/quader/internal/formatdata/maven"
	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	ollamadata "github.com/guided-traffic/quader/internal/formatdata/ollama"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/hopmark"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/legaltext"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/observability/health"
	"github.com/guided-traffic/quader/internal/packages/readme"
	"github.com/guided-traffic/quader/internal/packages/remotedescribe"
	"github.com/guided-traffic/quader/internal/proxy/invalidation"
	"github.com/guided-traffic/quader/internal/releasecheck"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
	"github.com/guided-traffic/quader/internal/support"
	"github.com/guided-traffic/quader/internal/sysstate"
	"github.com/guided-traffic/quader/internal/uploads"
	"github.com/guided-traffic/quader/internal/webui"
)

var errUnavailable = errors.New("unavailable")

// Options configure a replica.
type Options struct {
	Loaded *config.Loaded
	// Role overrides process.role when set.
	Role string
	// Environ is the process environment; nil means os.Environ.
	Environ []string
	// LogWriter receives the JSON log; nil means os.Stdout.
	LogWriter io.Writer
	// CgroupRoot is where /proc and /sys/fs/cgroup are read for the kernel gate
	// of the memory guard (Q-ARCH-500); empty means "/". Tests set it.
	CgroupRoot string
	// Extra registers more client-listener routes before the route table is
	// checked. Tests and the drain fixture use it; production passes nil.
	Extra func(*httpserver.Router)
	// Vuln replaces ports of the vulnerability scanning with fakes; tests only (the integration tests of the download
	// block name the data state and the verdict of a remote miss without the sync and the evaluation). Production passes nil.
	Vuln *VulnOverride
	// Malware replaces the signature database of a malware scanner; tests only (wire_malware_scanner.go). Production passes nil.
	Malware *MalwareOverride
	// Mirror replaces the host, the clock and the jitter of the mirror engine; tests only. Production passes nil.
	Mirror *MirrorOverride
	// DialOverride points the connections of the outbound clients at other addresses (outbound.WithDialOverride): a test
	// reaches a stub as the public registry's host name. Tests only. Production passes nil.
	DialOverride map[string]string
	// Database adds options to the database pools of the replica (postgres.WithQueryTracer): a test counts the transactions
	// a request runs in the replica itself (R-ARCH-027, R-VULN-028 V-5). Tests only. Production passes nil.
	Database []postgres.Option
	// SkipInfrastructure starts the HTTP shell without PostgreSQL and Valkey. The
	// shell tests use it; a production caller never sets it.
	SkipInfrastructure bool
	// BastionSwitches answers the switches gui, docs and hideRepositories of a Bastion registration by its name, in place of the ones
	// its configuration stores (bastion.md R-BAS-093, R-BAS-102, R-BAS-131): the handshake, the catalogue routes and the catalogue's
	// builder read it. Tests only. Production passes nil.
	BastionSwitches func(name string) iface.Switches
	// UIAssets replaces the UI build embedded in the binary (webui.Options.Assets): the build the
	// replica serves and publishes to the shared asset store. Tests only: two replicas of one test
	// process stand for two releases with different builds (R-HA-020). Production passes nil.
	UIAssets fs.FS
	// DocsAssets replaces the documentation site's files below /docs/_/ (manual.SiteAssets: the docs build and the screenshots'
	// pictures): what the replica serves there and publishes to the shared asset store. Tests only (Q-ARCH-1083). Production
	// passes nil.
	DocsAssets fs.FS
}

// App is one running replica.
type App struct {
	o    Options
	cfg  *config.Config
	id   Identity
	sub  Subsystems
	log  *slog.Logger
	tele *telemetry
	// bastionMx are the metrics of the main installation's side of the Bastion, registered once by
	// bastionMetrics (wire_bastion.go).
	bastionMx     *bastionmain.Metrics
	bastionMxOnce sync.Once
	// bastionFmt is the format table of the Bastion interface, built once (bastionFormats).
	bastionFmt     iface.HandshakeFormats
	bastionFmtOnce sync.Once
	// bastionWatcher is the watch of the signs of the Bastions, built once (bastionWatch).
	bastionWatcher     *bastionmain.Watch
	bastionWatcherOnce sync.Once
	// bastionFlights are the Bastions' forwards in flight, made once (bastionInFlight).
	bastionFlights     *bastionmain.InFlight
	bastionFlightsOnce sync.Once
	// markup is the shared state of the replica's README renderers, built once by markupWork (wire_markup.go).
	markup     *readme.Work
	markupOnce sync.Once
	// indexMx are the metrics of the index builds every format that builds its index shares, registered once by indexObserver
	// (wire_index.go).
	indexMx     indexMetrics
	indexMxOnce sync.Once
	// backupMx are the families of the backup lane on this replica's registry (wire_backup_gauges.go).
	backupMx backupMetrics
	// budget splits the margin after the server phase (shutdown.go); tests scale it.
	budget shutdownBudget
	// warnInterval overrides warnEvery in tests.
	warnInterval time.Duration

	health    *health.Health
	startedAt time.Time
	// hop is the installation's loop mark, set from the incarnation once system_state is read (setSystemFacts): the remote
	// clients send it, and the remote engine and the remote clients refuse a request that carries it where it would go upstream
	// again (R-REPO-025).
	hop hopmark.Self

	ops    *httpserver.Server
	client *httpserver.Server
	router *httpserver.Router
	// eps are the client endpoints this process serves, default first (R-EP-002).
	eps []*endpointRuntime
	// opsTLS and clientTLS are the listeners' TLS (nil: plain HTTP).
	opsTLS    *httpserver.ListenerTLS
	clientTLS *httpserver.ListenerTLS
	// memGuard is the memory guard every endpoint's chain, every remote's fetch and every job shares (memory.go).
	memGuard *httpserver.MemoryGuard
	// goLimit is the Go memory limit in effect, 0 when none is known (R-HA-036).
	goLimit int64
	// conns is what the client listeners hold open together (Q-ARCH-40690); nil without a known memory limit.
	conns *httpserver.ConnectionBudget

	started atomic.Bool
	// awaitingValkey is set while step 10 waits for Valkey's first answer; the
	// startup check names it (Q-HA-13, awaitValkeyAnswer).
	awaitingValkey atomic.Bool
	startedCh      chan struct{}
	fatal          chan error
	bootDone       chan struct{}
	bootStop       context.CancelFunc
	// bg tracks every goroutine the app starts itself (the check loop, the
	// listeners' Serve, the gauge evaluator); Shutdown waits for them, so nothing
	// logs after it returned. healthStop ends the check loop last of all.
	bg         sync.WaitGroup
	healthStop context.CancelFunc

	mu    sync.Mutex
	comps []Component // started, in start order
	db    *postgres.DB
	sysf  *postgres.SystemFacts
	vk    *kv.Valkey
	// vkSince is when the Valkey client was started: the bound of its first
	// answer counts from it (valkey.startup_answer_timeout).
	vkSince time.Time

	// The components of the infrastructure areas, mirrored here by wireInfra for
	// the domain steps that do not take them as typed inputs yet; leases is set by
	// the worker step for the registry heartbeat.
	signals *cluster.Signals
	changes *cluster.Changes
	caches  *cache.Registry
	leases  *cluster.Leases
	queue   *jobs.Queue
	blobs   *blob.Store
	// sys is the store of the system state, for the scheduler's read-only check, which runs on the lease manager's goroutine
	// while the wiring still writes parts.
	sys *sysstate.Store
	// uploads is the upload session service (R-STOR-011), built with the blob store and handed to the format host.
	uploads *uploads.Service

	// plan is the wiring steps this role runs (steps.go), checked in New.
	plan []step
	// parts are the results of the wiring steps by type (steps.go). The bootstrap
	// goroutine fills it before the listeners open; everything that serves a
	// request, and the accessors after Started, only reads it.
	parts *wiring
	// The services that job handlers use are late values: the job registry is
	// built, and frozen, before the area that owns the service is wired.
	auditStore late[*audit.Store]
	gc         late[*blob.Collector]
	// storageReconcile is the handler of the job storage-reconcile (wire_storage_reconcile.go).
	storageReconcile late[jobs.Handler]
	// objectStores is the replica's ordered set of object-store connections, for the registry's object-store view (R-STOR-060).
	objectStores late[*blob.Connections]
	repoSvc      late[*repository.Service]
	itemStore    late[*items.Store]
	// formatHooks are the item store's hooks of the format contract, the task remote-cache-cleanup's for the rows of the documents it
	// removes (wire_remote_cache.go).
	formatHooks late[*formathost.Hooks]
	// copyJob is the handler of the jobs items-copy and items-move, the files service's (wire_files.go).
	copyJob late[jobs.Handler]
	// restoreJob is the handler of the job trash-restore, the files service's (wire_files.go).
	restoreJob late[jobs.Handler]
	tokenSvc   late[*token.Service]
	// principals is the identity manager, the task user-dormancy's (R-AUTH-021).
	principals late[*principal.Manager]
	folder     late[*invalidation.Folder]
	reseal     late[resealDeps]
	// catalogue is the builder of the Bastions' public catalogues, the job bastion-catalogue's (wire_bastion_catalogue.go).
	catalogue late[catalogueRuntime]
	// badges is the store and the reader of the job status-badges (wire_status_badges.go).
	badges late[statusBadgeRuntime]
	// supportJob is the runtime of the support bundles' collection job and expiry task (wire_support.go).
	supportJob late[support.Collection]
	// releaseCheck is the look-up of the newest released version (wire_release_check.go).
	releaseCheck late[releasecheck.Checker]
	host         late[formats.Host]
	ociSweep     late[*ocidata.Sweeper]
	// mavenSweep is the sweeper of the task maven-sweep (wire_formats.go).
	mavenSweep late[*mavendata.Sweeper]
	// conanSweep is the sweeper of the task conan-sweep (wire_formats.go).
	conanSweep late[*conandata.Sweeper]
	// ollamaSweep is the sweeper of the task ollama-sweep (wire_formats.go).
	ollamaSweep late[*ollamadata.Sweeper]
	// remoteCache is the cleaner of the task remote-cache-cleanup (wire_remote_cache.go).
	remoteCache late[*remotecache.Cleaner]
	// remoteCacheDelete is the handler of the job remote-cache-delete (wire_remote_cache.go).
	remoteCacheDelete late[*remotecache.Deleter]
	debRemote         late[*debdata.RemoteJobs]
	debIndexer        late[*debdata.Indexer]
	// apkIndexer is the builder of the job apk-index (wire_apk_index.go).
	apkIndexer late[*apkdata.Indexer]
	// rpmIndexer is the builder of the job rpm-index (wire_rpm_index.go).
	rpmIndexer late[*rpmdata.Indexer]
	// ansibleReindex is the handler of the job ansible-reindex (wire_ansible.go).
	ansibleReindex late[jobs.Handler]
	// ansibleDescribe is the handler of the job ansible-remote-describe, which records the upstream's deprecation of a collection a remote
	// cached (wire_ansible.go).
	ansibleDescribe late[jobs.Handler]
	// ansibleDocsFill is the handler of the job ansible-docs-fill (wire_ansible.go).
	ansibleDocsFill late[jobs.Handler]
	// terraformReindex is the handler of the job terraform-reindex (wire_formats.go).
	terraformReindex late[jobs.Handler]
	// condaIndex is the handler of the job conda-index, the built classic index and the reindex (wire_conda_index.go).
	condaIndex late[jobs.Handler]
	// rubygemsIndex is the handler of the job rubygems-index, the built index (wire_rubygems_index.go).
	rubygemsIndex late[jobs.Handler]
	// terraformResign is the handler of the job terraform-resign (wire_formats.go).
	terraformResign late[jobs.Handler]
	// terraformDocs is the handler of the job terraform-provider-docs (wire_formats.go).
	terraformDocs late[jobs.Handler]
	// npmDescribe is the handler of the job npm-remote-describe (wire_remote_describe.go).
	npmDescribe late[jobs.Handler]
	// npmReindex is the handler of the job npm-reindex, which reads a local npm repository's tarballs again (R-NPM-035,
	// wire_remote_describe.go).
	npmReindex late[jobs.Handler]
	// debDescribe is the handler of the job deb-remote-describe (wire_remote_describe.go).
	debDescribe late[jobs.Handler]
	// rpmDescribe is the handler of the job rpm-remote-describe (wire_remote_describe.go).
	rpmDescribe late[jobs.Handler]
	// debContents is the handler of the job deb-contents, which reads a package file's data archive (wire_remote_describe.go).
	debContents late[jobs.Handler]
	// condaScripts is the handler of the job conda-link-scripts, which reads the link scripts of a stored package file
	// (wire_remote_describe.go).
	condaScripts late[jobs.Handler]
	// nugetDescribe is the handler of the job nuget-remote-describe, which writes a cached version's deprecation from the registration
	// (wire_remote_describe.go).
	nugetDescribe late[jobs.Handler]
	// nugetSymbols is the handler of the job nuget-symbol-index, which extracts and keys the PDBs of a symbol package
	// (formats/nuget.md R-NUGET-021, wire_nuget_symbols.go).
	nugetSymbols late[jobs.Handler]
	// nugetNuspec is the handler of the job nuget-nuspec-extract, which stores the .nuspec of a version copied without one out of its
	// .nupkg (formats/nuget.md Q-NUGET-193, wire_nuget_symbols.go).
	nugetNuspec late[jobs.Handler]
	// nugetReindex is the handler of the job nuget-reindex, which clears index_error and queues the indexing of a local repository's
	// symbol packages again (formats/nuget.md R-NUGET-025, wire_nuget_symbols.go).
	nugetReindex late[jobs.Handler]
	// helmIndexFill is the handler of the job helm-remote-index, which fills a Helm remote's index for the shadowing check
	// (formats/helm.md R-HELM-015, wire_helm_remote.go).
	helmIndexFill late[jobs.Handler]
	// cranIndexFill is the handler of the job cran-remote-index, which fills a CRAN remote's source index for the shadowing check
	// (formats/cran.md R-CRAN-019, wire_cran_remote.go).
	cranIndexFill late[jobs.Handler]
	// ociDescribe is the handler of the job oci-describe (wire_remote_describe.go).
	ociDescribe late[jobs.Handler]
	// remoteReread is the handler of the job remote-reread (wireFormats).
	remoteReread late[jobs.Handler]
	// remoteDescribe is the task describe (wire_remote_describe.go).
	remoteDescribe late[*remotedescribe.Task]
	// signatureFetch is the handler of the job signature-fetch (wire_signature_fetch.go).
	signatureFetch late[jobs.Handler]
	shipper        late[journal.Shipper]
	checkBucket    late[[]platform.ConnectionBucket]
	// scrub is the scrub's runner and the recheck of the damaged-blobs list (R-STOR-027, wire_storage_scrub.go).
	scrub late[*scrub.Scrubber]
	// registryMetrics are the counters of the registry token service, shared by every endpoint (wire_registry.go).
	registryMetrics *registrytoken.Metrics
	// scannerSrv is the scanner's listener of the role scanner (wire_scanner.go); nil elsewhere and in the loader of the kind trivy-db.
	scannerSrv *httpserver.Server
	// downloadsState holds the download queue of the remote repositories (wire_remote_downloads.go).
	downloadsState
	// cleanupState holds the engine of the cleanup rules (wire_cleanup.go).
	cleanupState
	// quotaState holds the service of the storage quotas (wire_quota.go).
	quotaState
	// cliLoginState holds the command-line login (wire_clilogin.go).
	cliLoginState
	// propertySetsState holds the service of the property sets (wire_property_sets.go).
	propertySetsState
	// requestsState holds the requests for an allow and the retention of what was fetched for examination (wire_delivery_requests.go).
	requestsState
	// catalogueState holds the upstream catalogue of the remote repositories (wire_upstream_catalogue.go).
	catalogueState
	// attestations are the hooks of the receipt attestations (wire_attestations.go).
	attestations attestationHooks
}

// Run runs one replica of a role until ctx ends, then shuts down in the order of
// R-ARCH-024 and returns. A nil error means a clean exit.
func Run(ctx context.Context, loaded *config.Loaded, role string) error {
	return RunWith(ctx, Options{Loaded: loaded, Role: role})
}

// RunWith is Run with options.
func RunWith(ctx context.Context, o Options) error {
	a, err := New(o)
	if err != nil {
		return err
	}
	if err := a.Start(ctx); err != nil {
		a.abort()
		return err
	}
	var fatal error
	select {
	case <-ctx.Done():
	case fatal = <-a.fatal:
	}
	err = a.Shutdown(context.WithoutCancel(ctx))
	return errors.Join(fatal, err)
}

// New builds the replica without starting anything.
func New(o Options) (*App, error) {
	cfg := o.Loaded.Config
	role := o.Role
	if role == "" {
		role = cfg.Process.Role
	}
	sub, err := SubsystemsFor(role)
	if err != nil {
		return nil, err
	}
	if o.SkipInfrastructure || fixtureBuild {
		sub = sub.shell()
	}
	plan, err := planSteps(wiringSteps(), sub, role)
	if err != nil {
		return nil, err
	}
	if o.Environ == nil {
		o.Environ = os.Environ()
	}
	id := NewIdentity(o.Environ, role)
	tele, err := newTelemetry(cfg, id, o.LogWriter)
	if err != nil {
		return nil, err
	}
	a := &App{
		o: o, cfg: cfg, id: id, sub: sub, plan: plan, parts: &wiring{}, log: tele.log, tele: tele, budget: defaultBudget(),
		startedCh: make(chan struct{}), fatal: make(chan error, 1), bootDone: make(chan struct{}),
	}
	a.health = health.New(cfg.Health,
		health.WithLogger(a.log.With("component", "health")), health.WithIdentity(id.Instance, role),
		health.WithObserver(tele.checkObserver))
	return a, nil
}

// Started is closed when the start-up check has passed (R-ARCH-024 step 10).
func (a *App) Started() <-chan struct{} { return a.startedCh }

// Failed delivers the error that ends a replica whose start-up or run failed
// after Start returned (a bootstrap error such as a wiring step or a route table
// that breaks a rule). RunWith watches it; a caller that drives Start itself
// must too, or it waits for Started forever.
func (a *App) Failed() <-chan error { return a.fatal }

// Health returns the readiness registry.
func (a *App) Health() *health.Health { return a.health }

// ClientAddr returns the bound address of the client listener; nil for a worker.
func (a *App) ClientAddr() net.Addr {
	if a.client == nil {
		return nil
	}
	return a.client.Addr()
}

// OpsAddr returns the bound address of the ops listener.
func (a *App) OpsAddr() net.Addr {
	if a.ops == nil {
		return nil
	}
	return a.ops.Addr()
}

func (a *App) setDB(db *postgres.DB) { a.mu.Lock(); a.db = db; a.mu.Unlock() }
func (a *App) setValkey(v *kv.Valkey, since time.Time) {
	a.mu.Lock()
	a.vk, a.vkSince = v, since
	a.mu.Unlock()
}

func (a *App) setSystemFacts(f postgres.SystemFacts) {
	a.mu.Lock()
	a.sysf = &f
	a.mu.Unlock()
	a.hop.Set(hopmark.Of(f.Incarnation))
}

func (a *App) systemFacts() (postgres.SystemFacts, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sysf == nil {
		return postgres.SystemFacts{}, false
	}
	return *a.sysf, true
}
func (a *App) database() *postgres.DB { a.mu.Lock(); defer a.mu.Unlock(); return a.db }
func (a *App) valkey() *kv.Valkey     { a.mu.Lock(); defer a.mu.Unlock(); return a.vk }

// Start runs R-ARCH-024 steps 1 to 10. It returns once the ops listener is up
// and the bootstrap runs in the background: a replica that cannot reach
// PostgreSQL stays alive and unready. A failure that retrying cannot fix arrives
// on the fatal channel that RunWith watches.
func (a *App) Start(ctx context.Context) error {
	a.startedAt = time.Now()
	bi := a.id.Role
	a.log.Info("starting", "role", bi, "instance", a.id.Instance)
	switch a.id.Role {
	case config.RoleAll:
		a.log.Warn("process.role is all: this role exists for local development only", "role", config.RoleAll)
	case config.RoleWeb:
		// R-ARCH-001: web is api and packages in one process, a development role the chart never renders (Q-HA-315).
		a.log.Warn("process.role is web: this role exists for development and tests; an installation runs the roles api and packages apart", "role", config.RoleWeb)
	}
	a.standingWarnings()

	// Step 2: the ops listener, readiness 503, liveness 200.
	a.health.AddReadiness("startup", startupCheck(&a.started, &a.awaitingValkey), false)
	if err := a.planEndpoints(); err != nil {
		return err
	}
	if err := a.startTLS(); err != nil {
		return err
	}
	opsHandler := httpserver.OpsHandler(httpserver.OpsOptions{
		Live: a.health.LiveHandler(), Ready: a.health.ReadyHandler(), Metrics: a.metricsHandler(),
		AccessLog: a.tele.opsStages(a.cfg), Log: a.log,
	})
	ops, err := a.newServer("ops", a.cfg.Server.OpsListen, opsHandler, a.opsTLS, 0)
	if err != nil {
		return err
	}
	if err := ops.Bind(); err != nil {
		return err
	}
	a.ops = ops
	a.bg.Add(2)
	go func() {
		defer a.bg.Done()
		if err := ops.Serve(); err != nil {
			a.fail(err)
		}
	}()
	// The check loop outlives the drain (probes keep answering) and ends after the
	// listeners; it is not tied to the caller's context.
	hctx, hcancel := context.WithCancel(context.WithoutCancel(ctx))
	a.healthStop = hcancel
	go func() {
		defer a.bg.Done()
		a.health.Run(hctx)
	}()
	a.bg.Add(1)
	go func() {
		defer a.bg.Done()
		a.warnLoop(hctx, a.warnEvery())
	}()
	a.memGuard = a.startMemoryGuard(hctx)
	a.log.Info("ops listener bound", "addr", ops.Addr().String())

	bctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	a.bootStop = cancel
	go func() {
		defer close(a.bootDone)
		if err := a.bootstrap(bctx); err != nil && !errors.Is(err, context.Canceled) {
			a.fail(err)
		}
	}()
	return nil
}

// startupCheck is the startup check of R-OPS-001: it passes once step 10 is
// reached. Its reason says what the replica is still doing: waiting_for_valkey
// while step 10 waits for Valkey's first answer, starting before.
func startupCheck(started, awaitingValkey *atomic.Bool) health.CheckFunc {
	return func(context.Context) error {
		switch {
		case started.Load():
			return nil
		case awaitingValkey.Load():
			return health.WithReason(errUnavailable, "waiting_for_valkey")
		}
		return health.WithReason(errUnavailable, "starting")
	}
}

func (a *App) fail(err error) {
	select {
	case a.fatal <- err:
	default:
	}
}

// bootstrap runs steps 3 to 10 of R-ARCH-024.
func (a *App) bootstrap(ctx context.Context) error {
	// Steps 3 to 7: the key ring first (a configuration check, R-ARCH-021), then
	// the infrastructure in the order of docs/developer/coordination.md: the
	// database, the audit partitions and recorder, the object store, Valkey and
	// the coordination. They are the first steps of the list (steps.go).
	if err := a.runSteps(ctx, a.parts); err != nil {
		return err
	}

	// Step 8, the domain areas, was part of the list as well. Close the start-up
	// registries before the replica serves.
	a.freezeRegistries()
	a.checkCacheBudgets()
	a.startGauges(ctx)

	// A moved binding of a Bastion's host reaches the Bastions through the feed (R-BAS-057, Q-BAS-579).
	a.recordBoundHosts(ctx)
	// A narrowed default endpoint does too, before it answers and after the last answer of the old configuration (R-BAS-012).
	if err := a.startEndpointAccess(ctx); err != nil {
		return err
	}
	// What no Bastion does is written as a sign on its registration (R-BAS-9350).
	if w := a.bastionWatch(); w != nil {
		if err := a.startComponent(ctx, w); err != nil {
			return err
		}
	}

	// Step 9: the client listener.
	if a.sub.ClientListener {
		if err := a.requireServing(); err != nil {
			return err
		}
		if err := a.startClient(); err != nil {
			return err
		}
	}
	// The scanner's listener (R-ARCH-036).
	if a.sub.Scanner {
		if err := a.startScanner(); err != nil {
			return err
		}
		// A scanner reports itself to the scan listener of packages (wire_scanner_report.go, R-OPS-048).
		if err := a.startScannerReport(ctx); err != nil {
			return err
		}
	}

	// Step 10: the start-up check passes, once Valkey has answered or the bound
	// has passed (R-HA-008, Q-HA-13).
	if err := a.awaitValkey(ctx); err != nil {
		return err
	}
	a.started.Store(true)
	a.health.Refresh(ctx)
	close(a.startedCh)
	a.log.Info("started", "ready", a.health.Ready())
	return nil
}

// startGauges registers the gauges that read PostgreSQL and starts the loop that
// refreshes the database gauges.
func (a *App) startGauges(ctx context.Context) {
	if !a.sub.Shell && a.sub.MainPool {
		// The gauges read PostgreSQL: the role scanner has no database (R-ARCH-036).
		a.registerGauges()
	}
	a.tele.metrics.DBGauges().SetLogger(a.log)
	a.bg.Add(1)
	go func() {
		defer a.bg.Done()
		a.tele.metrics.DBGauges().Run(ctx)
	}()
}

// requireServing refuses to open the client listener when the areas it serves
// are missing: a replica that serves /files/ without the item store, or the
// management API without the decision point, never becomes ready and answers 503
// on those routes; it stops here and names what is missing. The shell profile has
// none of them by design and serves its stand-ins.
//
// What a role must have follows from the areas it enables (R-ARCH-001): the parts
// every client listener needs are required on every role, the parts of an area
// only where the role enables the area, so that api is not asked for a format
// dispatcher it must not build and packages is not asked for a login handler.
func (a *App) requireServing() error {
	if a.sub.Shell {
		return nil
	}
	w := a.parts
	ins := []input{
		given("authentication stage", part[authArea](w).stage),
		given("decision point", a.decider()),
		given("repository reader", part[repositoryArea](w).reader),
		given("files service", part[filesArea](w).service),
		given("exposure rule service", part[exposureArea](w).rules),
		given("request limits", part[apiArea](w).rateLimit),
		given("audit store", a.auditStoreForAPI()),
		given("invalidation set", part[invalidationArea](w).set),
		given("virtual engine", part[virtualEngineArea](w).engine),
		given("ownership service", part[ownershipArea](w).service),
	}
	for _, p := range []struct {
		area Area
		in   input
	}{
		{AreaLogin, given("login handler", part[loginArea](w).handler)},
		{AreaSessions, given("session store", part[sessionsArea](w).store)},
		{AreaCIExchange, given("CI exchange", part[ciExchangeArea](w).exchanger)},
		{AreaPackagesAPI, given("package services", part[packagesAPIArea](w).services.View)},
		{AreaVulnAPI, given("vulnerability report", part[vulnAPIArea](w).services.Report)},
		{AreaFormatHost, given("format dispatcher", part[formatHostArea](w).disp)},
		{AreaProxyEngine, given("remote engine", part[proxyEngineArea](w).engine)},
	} {
		if a.sub.Has(p.area) {
			ins = append(ins, p.in)
		}
	}
	return requireInputs("client listener", ins...)
}

// freezeRegistries closes every start-up registry before the replica serves:
// sealed columns, revision columns and the table registry. The job registry is
// frozen where it is built.
func (a *App) freezeRegistries() {
	secrets.Freeze()
	audit.Freeze()
	meta.FreezeRevisionColumns()
	tables.Freeze()
}

func (a *App) versionString() string { return buildVersion() }

func (a *App) startComponent(ctx context.Context, c Component) error {
	if err := c.Start(ctx); err != nil {
		return fmt.Errorf("%s: %w", c.Name(), err)
	}
	a.mu.Lock()
	a.comps = append(a.comps, c)
	a.mu.Unlock()
	return nil
}

// apiDocument is the management API document: the authentication area reads the
// public operations from it and the client listener checks its route table against
// it, and parsing it is a large part of the start-up (Q-OPS-157).
func (a *App) apiDocument() (*v1.Document, error) { return processDocument() }

// processDocument parses the embedded document once per process (Q-ARCH-583). It
// is never changed after it is loaded, so every App of the process shares it: a
// replica runs one App, the tests of this package and the integration harness run
// many in one process.
var processDocument = sync.OnceValues(v1.LoadEmbedded)

// startClient builds, for every endpoint this process serves, the router of its
// surface and its chain, checks the route table and opens the listener (step 9,
// R-EP-002). Every listener is bound before the replica can become ready.
func (a *App) startClient() error {
	cfg := a.cfg
	doc, err := a.apiDocument()
	if err != nil {
		return err
	}
	uiLog := a.log.With("component", "ui")
	ui, err := webui.New(webui.Options{
		Locales: config.Locales(), DefaultLocale: cfg.UI.InstallationLocale(), ImageOrigins: cfg.UI.Readme.ExternalImageOrigins,
		// The saved language of a signed-in user beats Accept-Language (R-UI-001).
		Preference: a.uiPreference(),
		// The theme of the first paint: the reader's own, else the installation's (R-UI-293, R-UI-294).
		Theme:  a.uiTheme(),
		Assets: a.uiTree(),
		// A hashed file of the other release of a rolling upgrade (R-HA-020, Q-HA-120).
		Shared: a.uiShared(),
		// The window's build, which it compares with the API's answers (R-UI-213).
		Build: a.uiBuild(),
		OnSharedError: func(locale, path string, err error) {
			uiLog.Warn("a hashed file of another release could not be read from the shared asset store; the request is answered 503",
				"file", locale+"/"+path, "error", err)
		},
	})
	if err != nil {
		return fmt.Errorf("ui: %w", err)
	}
	docs, err := a.docsHandler()
	if err != nil {
		return fmt.Errorf("docs: %w", err)
	}
	avatars := a.avatarService()
	legal, err := legalPages(cfg.UI.Legal, a.ownOrigins())
	if err != nil {
		return err
	}
	for _, rt := range a.eps {
		router := httpserver.NewEndpointRouter(rt.ep)
		api := v1.New(a.apiOptions(doc, a.bastionServices(rt), legal, avatars))
		// The router drops the routes of a family the endpoint's surface does not hold.
		api.Register(router)
		// Routes outside /api/v1/ that areas own: /auth/ (login) and /files/ (files).
		// Register them on router within the endpoint surfaces (CheckSurface); the route table
		// check below stops start-up for a route that breaks a rule. The shell profile has
		// no login, and neither has the role packages; its /files/ routes have no service
		// and answer 503, because the document lists them.
		if a.sub.Has(AreaLogin) {
			a.registerLogin(router)
		}
		// The package families' owners: only what they register may serve below /files/ and /api/<format>/ (CheckDoors below).
		var formatsErr error
		owned := routesOf(router, func() {
			a.registerFiles(router)
			// The package protocols under /api/<format>/ (wire_formats.go).
			formatsErr = a.registerFormats(router)
			// The trusted-publishing exchanges, family ci_exchange: npm's at the host root and below every registry URL, ovsx's
			// below every VS Code extension repository (wire_trusted_publishing.go).
			a.registerTrustedPublishing(router)
		})
		if formatsErr != nil {
			return formatsErr
		}
		// The registry root below /v2/ (wire_registry.go); it sets rt.registry, which the route table check below reads.
		if err := a.registerRegistry(rt, router); err != nil {
			return err
		}
		if isScanListener(rt) {
			// The malware scanning's routes of the scan listener, beside the registry's (wire_malware_scanlisten.go).
			a.registerMalwareScanRoutes(router)
			// The image scanning's database routes, which the loader of every scanner pod reads (wire_vuln_scanlisten.go, R-VULN-049).
			a.registerTrivyDatabaseRoutes(router)
			// The scanner replicas' reports of themselves (wire_scanner_report.go, R-OPS-048).
			a.registerScannerReportRoutes(router)
		}
		router.Handle(webui.MountPath, ui)
		// The documentation site, in the family ui like the UI (R-API-054).
		router.Handle(docserver.MountPath, docs)
		// A refusal of the chain on /docs/ is a page of the site, never a problem body in a browser tab (R-API-054).
		router.HandleErrorShape(docserver.MountPath, docs.WriteError)
		var extra []string
		if a.o.Extra != nil {
			extra = routesOf(router, func() { a.o.Extra(router) })
		}
		registerFixture(router)
		// A route registered around the wrapper is a defect; one registered through it
		// that breaks a rule stops start-up (R-API-002, R-HA-041). The management API
		// is checked against its document where it is served in full.
		if rt.ep.Serves(config.SurfaceAPI) {
			if err := checkAPIRoutes(doc, router); err != nil {
				return fmt.Errorf("route table of endpoint %s: %w", rt.cfg.Name, err)
			}
		}
		// Below /v2/ the route table admits only what was mounted through the enforcement point of the registry tokens'
		// grants (Q-OCI-56): a handler mounted around it cannot start. Below /.well-known/ it admits only the bound paths the
		// formats declare, which the dispatcher mounted (R-EP-006, Q-EP-102).
		if v := httpserver.CheckRouter(router, rt.registry.Patterns(), rt.registry.UncleanedPrefixes(), a.boundPaths()); len(v) > 0 {
			return fmt.Errorf("route table of endpoint %s: %s", rt.cfg.Name, v[0])
		}
		if v := httpserver.CheckSurface(router.Patterns(), rt.ep); len(v) > 0 {
			return fmt.Errorf("route table: %s", v[0])
		}
		// Every route that can write lies behind a door of the read-only mode, and nothing but the dispatcher and the file
		// handler serves below the package families (R-OPS-024, R-BAS-013).
		if v := httpserver.CheckDoors(append(router.Patterns(), router.UncleanedPrefixes()...), a.doors(owned, extra)); len(v) > 0 {
			return fmt.Errorf("route table of endpoint %s: %s", rt.cfg.Name, v[0])
		}
		if err := a.startEndpoint(rt, router); err != nil {
			return err
		}
		if a.client == nil || rt.cfg.Default {
			a.client, a.router = rt.srv, router
		}
	}
	return nil
}

// upstreamTests is the budget of upstream tests per principal, nil on a replica without the limiter set (an interface holding a nil
// limiter would not be nil).
func (a *App) upstreamTests() v1.UpstreamTestLimiter {
	l := part[limitsArea](a.parts).upstreamTests
	if l == nil {
		return nil
	}
	return l
}

// apiOptions are the handlers' options of the management API: every endpoint's, with the services of the Bastion interface its own
// (the default endpoint's), and the renderer of the public catalogue's, which reads as the anonymous caller and serves no interface
// route (wire_bastion_catalogue.go).
func (a *App) apiOptions(doc *v1.Document, bastion v1.BastionServices, legal *legaltext.Pages, avatars v1.AvatarService) v1.Options {
	cfg := a.cfg
	return v1.Options{
		Document: doc, Identity: v1.Identity{Replica: a.id.Instance, Role: a.id.Role},
		Ready: a.health.Serving, PublicVersion: cfg.System.PublicVersion, Formats: formatNames(),
		Access:   a.access(),
		Replicas: replicaSource{a: a}, Scanners: scannerSource{a: a}, Facts: configFacts{cfg: cfg, a: a},
		// The downloads from upstreams of every replica, read from PostgreSQL (R-OPS-052, wire_upstream_downloads.go).
		UpstreamDownloads:        part[upstreamDownloadsArea](a.parts).reader(),
		UpstreamDownloadInterval: cfg.Proxy.UpstreamDownloads.PublishInterval,
		Workers:                  a.workerLoad(), // what the workers run now (wire_worker_load.go)
		UpstreamTests:            a.upstreamTests(),
		API:                      a.apiServices(),
		Auth:                     a.authServices(), Avatars: avatars, AuditStore: a.auditStoreForAPI(), Authz: a.authzServices(), CI: a.ciAPI(),
		// The endpoint and exposure-rule operations (R-EP-016, wire_exposure.go).
		Endpoints:    a.endpointServices(),
		Repositories: a.repositoryAPI(), Packages: part[packagesAPIArea](a.parts).services,
		// The status badges of public packages (wire_status_badges.go).
		StatusBadges: part[statusBadgesArea](a.parts).services,
		Files:        part[filesArea](a.parts).service, FilesDecider: part[filesArea](a.parts).decider,
		ContentTypes: a.contentTypes(), // the table of content types (R-OPS-034)
		FileNames:    a.fileNames(), FolderTimes: a.folderTimes(), FolderVersions: a.folderVersions(),
		// The links to one stored file (wire_file_links.go).
		FileLinks: part[identityArea](a.parts).links, FileLinkCreators: part[identityArea](a.parts).principals,
		Cache: a.cacheAPI(),
		// The delivery rules of a remote repository (wire_delivery_rules.go).
		DeliveryRules: a.deliveryRulesAPI(),
		// The cleanup rules (wire_cleanup.go).
		Cleanup: a.cleanupAPI(),
		Quota:   a.quotaService(), StorageSettings: part[filesArea](a.parts).items,
		// The administrator's property sets (wire_property_sets.go).
		PropertySets:    a.propertySets(),
		OutboundProxies: a.outboundProxiesStore(),
		// The assistant's setting and turns (wire_agent.go).
		Agent:              part[apiArea](a.parts).agent,
		ClientCertificates: a.clientCertificatesStore(),
		ProxyOffline:       part[infra](a.parts).offline,
		Deb:                a.debAPI(),
		IndexStates:        a.indexStates(),
		UpstreamSignatures: a.upstreamSignatures(),
		Resolution:         a.resolutionExplainer(),
		// The imprint and the privacy notice of ui.legal, rendered once above (R-UI-225).
		Legal: legal,
		// The operations of the Bastion work answer 501 until their packages are built (wire_bastion.go).
		Bastions:     a.bastionRegistrations(),
		BastionSigns: a.bastionSigns(),
		Bastion:      bastion,
		// The vulnerability scanning's operations (wire_vuln_api.go).
		Vuln: part[vulnAPIArea](a.parts).services,
		// The backup runs, the summary and the backup block of the system information (wire_backup_gauges.go).
		Backup: a.backupAPI(),
		// The signing keys of the Debian repositories (wire_formats.go).
		SigningKeys: a.signingKeyCustody(), TerraformKeys: a.terraformKeyStore(), TerraformDocs: a.terraformDocStore(), OllamaRemoteKeys: a.ollamaKeyStore(), Ansible: a.ansibleStore(), AnsibleDocsReads: a.ansibleDocsMetrics(), DebContents: a.debContentsStore(), PackageScripts: a.packageScripts(), Reindexers: a.reindexers(),
		// A signature posted through a virtual Ansible Galaxy repository is decided by the format as a publish through it (R-SIG-031).
		AnsibleHost: func() formats.Host { return part[managementHostArea](a.parts).host },
		// The build tool's lookup of an npm version is decided by the format for the caller (R-NPM-039).
		NPMHost: func() formats.Host { return part[managementHostArea](a.parts).host },
		// The deprecation of a version or a package and the yank of a version, written by its format through the format host (R-API-085).
		PackageState: v1.PackageStateServices{Host: func() formats.Host { return part[managementHostArea](a.parts).host }},
		// The banner and the read-only maintenance mode (R-OPS-024, R-OPS-025).
		SystemState: part[infra](a.parts).sys,
		// The log levels and the lock diagnostics (wire_log_levels.go, R-OPS-012, R-OPS-026).
		Logging: a.tele.logging, Locks: a.lockReader(),
		// The deletion pause, seen and ended on Settings › Storage (R-HA-025, wire_deletions.go).
		Deletions: a.deletionsAPI(),
		// The installation-wide cache flush (wire_invalidation.go, R-OPS-047).
		CacheFlush: a.cacheFlushAPI(),
		// The support bundles (wire_support.go, R-OPS-027).
		SupportBundles: a.supportBundlesAPI(),
		// The download limits and the usage overview (wire_limits.go).
		Limits: a.limitsAPI(),
		// The download queue of the remote repositories (wire_remote_downloads.go).
		RemoteDownloads: a.remoteDownloadsAPI(),
		// The requests for an allow and the discard of what was fetched for examination (wire_delivery_requests.go).
		DeliveryRequests: a.deliveryRequestsAPI(),
		// The upstream catalogue of the remote repositories (wire_upstream_catalogue.go).
		UpstreamCatalogue: a.upstreamCatalogueAPI(),
		// The list of damaged blobs and the recheck of one blob (wire_storage_scrub.go).
		Storage: a.storageAPI(),
		// What a request's examination stored is the deciders' until an allow (remote-curation.md Q-CUR-283).
		Withheld: a.examinedReader(),
		// The malware scanning's operations and the member malware of a file (wire_malware.go).
		Malware: a.malwareAPI(),
		// The operations of the delivery by signed links of the object store (wire_downloadlinks.go).
		DownloadLinks: a.downloadLinksAPI(),
		// The installation's retention of untagged OCI images (formats/oci.md R-OCI-018), held by the OCI data port.
		OCISettings: a.ociSettingsAPI(),
		// The signatures' operations and the member signatures of a file and a version (wire_signatures.go).
		Signatures: a.signaturesAPI(),
		// Quader's signing identity (wire_signing.go).
		Signing: a.signingAPI(),
		// The system repositories' "in use" line, from this replica's configuration: upstream/scanner-trivy while the image
		// scanning reads its database through it (R-REPO-070, R-VULN-044), upstream/clamav while the malware scanning
		// keeps its database there (R-REPO-075, wire_malware_database.go).
		Upstream: v1.UpstreamServices{
			ScannerTrivyInUse: cfg.Vulnerabilities.ReadsThroughScannerTrivy, ScannerGrypeInUse: cfg.Vulnerabilities.ReadsThroughScannerGrype,
			ClamavInUse: a.malwareDatabaseInUse,
		},
		// The marker of what a provisioning pipeline writes, read beside the five objects it marks (terraform-provider.md R-TFP-013).
		Managed: a.managedReader(),
	}
}

// managedReader reads the markers of what a provisioning pipeline wrote; nil on a replica without the database.
func (a *App) managedReader() *managed.Reader {
	db := a.database()
	if db == nil {
		return nil
	}
	return managed.NewReader(db)
}

// checkAPIRoutes compares the management API routes of one endpoint's router with
// the document. The routes the endpoint's surface leaves out (the ci_exchange
// route on a surface without it) count as present: the check is about the
// document and the registration agreeing, not about what this endpoint serves
// (CR2-4).
func checkAPIRoutes(doc *v1.Document, router *httpserver.Router) error {
	return doc.CheckRoutes(append(router.Patterns(), router.Dropped()...))
}

// newServer builds one listener. maxInFlight is the in-flight limit of a client listener's endpoint, from which its connection
// cap derives beside the process's memory (Q-ARCH-1081, Q-ARCH-40690); zero leaves the listener uncapped: the ops listener and a scanner's, whose callers are the
// installation's own.
func (a *App) newServer(name, addr string, h httpHandler, tls *httpserver.ListenerTLS, maxInFlight int) (*httpserver.Server, error) {
	s := a.cfg.Server
	cut, sendBuffer := a.tele.metrics.TransferCut, int(s.SendBuffer)
	if name == "ops" {
		cut = nil // a probe or a scrape that is reset at the ops deadline is no transfer of a client
		sendBuffer = 0
	}
	return httpserver.NewServer(httpserver.ServerConfig{
		Name: name, Addr: addr, Handler: h, TLS: tls, Log: a.log.With("component", "http", "listener", name),
		ReadHeaderTimeout: s.ReadHeaderTimeout, IdleTimeout: s.IdleTimeout, MaxHeaderBytes: s.MaxHeaderBytes,
		MaxConnections: httpserver.ConnectionCap(maxInFlight, a.conns), Budget: a.conns,
		SendBuffer: sendBuffer, StallTimeout: s.TransferStallTimeout, OnTransferCut: cut,
	})
}

// abort tears down a half-started replica after Start failed.
func (a *App) abort() {
	if a.bootStop != nil {
		a.bootStop()
	}
	if a.healthStop != nil {
		a.healthStop()
	}
	if a.ops != nil {
		_ = a.ops.Close()
	}
	a.bg.Wait()
}

// Shutdown is the sequence of R-ARCH-024 for SIGTERM. ctx carries no deadline of
// its own; the budget comes from health.shutdown_drain_delay and
// server.shutdown_timeout, which the configuration keeps inside the pod's grace
// period (R-HA-011). Every phase works against one absolute plan (planShutdown):
// the server phase ends at start + drain + timeout, and the commit grace, the
// flush and close of the components and the ops listener share the margin after
// it, so the process exits before the kubelet's SIGKILL whatever a phase does.
func (a *App) Shutdown(ctx context.Context) error {
	var errsOut []error
	start := time.Now()
	a.log.Info("shutting down")
	if a.bootStop != nil {
		a.bootStop()
		<-a.bootDone
	}

	// Step 1: readiness off at once; workers stop claiming. The drainers write to the database, so they run against the plan:
	// they are waited for until the end of the drain step and no longer, whatever the database does (Q-ARCH-460).
	a.health.SetDraining()
	a.mu.Lock()
	comps := append([]Component(nil), a.comps...)
	a.mu.Unlock()
	var drain time.Duration
	if a.client != nil {
		drain = a.cfg.Health.ShutdownDrainDelay
	}
	plan := planShutdown(start, drain, a.cfg.Server.ShutdownTimeout, a.budget)
	a.drainComponents(ctx, comps, plan.DrainBy)

	// Step 2: a web replica keeps serving for the drain delay, counted from the start of the shutdown; workers have no
	// Service routing to them and skip it.
	if drain > 0 {
		a.log.Info("draining", "delay", drain.String())
		sleep(ctx, time.Until(start.Add(drain)))
	}

	// Steps 3 and 4: stop accepting, let in-flight requests and running work
	// finish until the deadline; cancel what still runs 5 s before it, and the job
	// worker early enough for the release writes of its jobs to get their whole
	// settle deadline (Q-ARCH-329).
	sctx, cancel := context.WithDeadline(ctx, plan.ServerBy)
	defer cancel()
	first, rest := quiesceGroups(comps)
	at := plan.QuiesceAt
	if len(first) > 0 {
		at = plan.ReleaseAt
	}
	quiesced := make(chan struct{})
	settled := make(chan struct{}) // closed when the listeners and the settlers have returned
	quiesce := time.AfterFunc(time.Until(at), func() {
		defer close(quiesced)
		for _, q := range first {
			q.Quiesce(sctx)
		}
		if len(first) > 0 && len(rest) > 0 {
			a.waitForTheRest(sctx, plan.QuiesceAt, settled)
		}
		for _, q := range rest {
			q.Quiesce(sctx)
		}
	})
	defer quiesce.Stop()
	var wg sync.WaitGroup
	for _, srv := range a.clientServers() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := srv.ShutdownBy(sctx, plan.CommitBy); err != nil {
				a.log.Warn("client listener", "error", err)
			}
		}()
	}
	for _, rt := range a.eps {
		a.tele.metrics.EndpointListenerUp(rt.cfg.Name, false)
	}
	for _, c := range comps {
		if s, ok := c.(Settler); ok {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := s.Settle(sctx); err != nil {
					a.log.Warn("settle", "component", c.Name(), "error", err)
				}
			}()
		}
	}
	wg.Wait()
	close(settled)
	// A quiesce that is not due yet never starts; one that has started is waited for, so no
	// handler is being cancelled while the components close, and no more than until the close
	// deadline.
	if !quiesce.Stop() {
		select {
		case <-quiesced:
		case <-time.After(time.Until(plan.CloseBy)):
			a.log.Warn("a quiesce was still running at the close deadline")
		}
	}

	// Step 6: flush the buffers, then stop the components (signals first, then
	// reverse start order: leases, registry row, change log, Valkey, pools), then
	// the ops listener, last. A component that ignores its context is abandoned
	// shortly after the close deadline, so the exit deadline holds.
	cctx, ccancel := context.WithDeadline(ctx, plan.CloseBy)
	defer ccancel()
	closed := make(chan []error, 1)
	var closing atomic.Value // the step the close phase is in, for the overrun's log line
	go func() { closed <- a.closeComponents(cctx, comps, &closing) }()
	select {
	case e := <-closed:
		errsOut = append(errsOut, e...)
		// The pools return at their deadline and close in the background, so the overrun below never sees them; the goroutines
		// show where a held connection waits (a borrower's statement, a cleanup's cancel request or its wait for the server).
		if errors.Is(errors.Join(e...), postgres.ErrPoolsOpen) {
			a.log.Error("database pools were still open at the close deadline", "pools", a.poolCounts(), "goroutines", health.GoroutineDump())
		}
	case <-time.After(time.Until(plan.CloseBy.Add(a.budget.Abandon))):
		a.log.Error("components did not stop before the close deadline; abandoning them to keep the exit deadline", "at", closing.Load(), "pools", a.poolCounts(), "goroutines", health.GoroutineDump())
		errsOut = append(errsOut, errors.New("close phase overran its deadline"))
	}
	a.shutdownTail(ctx, plan)
	a.log.Info("stopped", "took", time.Since(start).Round(time.Millisecond).String())
	return errors.Join(errsOut...)
}

// drainComponents is step 1: every Drainer gets the same context, which ends at by, and they run side by side. A drain that
// has not returned by then is left running against its ended context and named in the log; the shutdown goes on with the
// time the plan still has (Q-ARCH-460).
func (a *App) drainComponents(ctx context.Context, comps []Component, by time.Time) {
	dctx, cancel := context.WithDeadline(ctx, by)
	defer cancel()
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		running = map[string]struct{}{}
	)
	for _, c := range comps {
		d, ok := c.(Drainer)
		if !ok {
			continue
		}
		wg.Add(1)
		mu.Lock()
		running[c.Name()] = struct{}{}
		mu.Unlock()
		go func() {
			defer wg.Done()
			d.Drain(dctx)
			mu.Lock()
			delete(running, c.Name())
			mu.Unlock()
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-dctx.Done():
		mu.Lock()
		names := make([]string, 0, len(running))
		for n := range running {
			names = append(names, n)
		}
		mu.Unlock()
		sort.Strings(names)
		a.log.Warn("components were still draining at the end of the drain step; the shutdown goes on", "components", names)
	}
}

// waitForTheRest is the pause between the quiesce of the job worker and that of the other components (the remote engines),
// until at, the quiesce instant of the plan (Q-ARCH-318). On a replica without client listeners the engines serve the job
// handlers only, so once the settle step is over, every handler has returned and nothing is left that the pause would let
// finish: the pause ends then instead of holding the stop to the quiesce instant with nothing running (Q-ARCH-502). A replica
// with client listeners keeps the pause, because a fetch that a request started may still be finishing in the background.
func (a *App) waitForTheRest(ctx context.Context, at time.Time, settled <-chan struct{}) {
	if a.client != nil {
		sleep(ctx, time.Until(at))
		return
	}
	t := time.NewTimer(time.Until(at))
	defer t.Stop()
	select {
	case <-t.C:
	case <-settled:
	case <-ctx.Done():
	}
}

// poolCounts is the state of the database pools for the log of an overrun: which pool had its connections taken, which waited
// for one, and how many connections were opened. Empty without a database.
func (a *App) poolCounts() string {
	db := a.database()
	if db == nil {
		return ""
	}
	st := db.Stats()
	one := func(name string, p postgres.PoolStats) string {
		return fmt.Sprintf("%s: max %d, total %d, idle %d, acquired %d, waited %d, canceled %d, opened %d", name, p.Max, p.Total, p.Idle, p.Acquired, p.EmptyAcquireCount, p.CanceledAcquireCount, p.NewConns)
	}
	return one("main", st.Main) + "; " + one("control", st.Control) + "; " + one("lease", st.Lease)
}

// shutdownTail is what follows the close phase: the ops listener, the background goroutines and the tracer. Each step
// waits for at most the ops reserve and never past the exit deadline, whatever the close phase left: a connection that
// does not finish, a goroutine that does not end or a collector that does not answer must not keep a drained pod to the
// end of its grace period (R-ARCH-024 step 6, Q-HA-280). What is still open at its bound is reset or abandoned
// and logged with the goroutines of the process.
func (a *App) shutdownTail(ctx context.Context, plan shutdownPlan) {
	if a.ops != nil {
		by := plan.opsBy(time.Now(), a.budget)
		octx, cancel := context.WithDeadline(ctx, by)
		if err := a.ops.ShutdownBy(octx, by); err != nil {
			a.log.Warn("ops listener: connections still open at the ops deadline were reset", "error", err, "goroutines", health.GoroutineDump())
		}
		cancel()
	}
	// The check loop goes last: it waits for the checks that are running. The listeners and the gauge evaluator are done
	// by now; wait for them too, but not past the bound of this step.
	if a.healthStop != nil {
		a.healthStop()
	}
	bgDone := make(chan struct{})
	go func() { a.bg.Wait(); close(bgDone) }()
	bctx, bcancel := context.WithDeadline(ctx, plan.opsBy(time.Now(), a.budget))
	defer bcancel()
	select {
	case <-bgDone:
	case <-bctx.Done():
		a.log.Warn("background goroutines still running at the end of the shutdown", "goroutines", health.GoroutineDump())
	}
	tctx, tcancel := context.WithDeadline(ctx, plan.opsBy(time.Now(), a.budget))
	defer tcancel()
	a.tele.shutdown(tctx)
}

// quiesceOrder is the order in which the components that quiesce are asked to (R-ARCH-024 step 4): the job worker first, because its
// handlers run the passes of a mirror through the remote engine and a pass whose engine was cancelled under it would record failures
// while its context is live; then the others in reverse start order (Q-ARCH-318).
func quiesceOrder(comps []Component) []Quiescer {
	first, rest := quiesceGroups(comps)
	return append(first, rest...)
}

// quiesceGroups splits quiesceOrder into the components that quiesce first and the others.
func quiesceGroups(comps []Component) (first, rest []Quiescer) {
	for i := len(comps) - 1; i >= 0; i-- {
		switch q := comps[i].(type) {
		case QuiescesFirst:
			first = append(first, q)
		case Quiescer:
			rest = append(rest, q)
		}
	}
	return first, rest
}

// closeComponents flushes, then stops, every component. Signals stop first: the
// pending signals are published before the leases are released (R-ARCH-024 step 6).
func (a *App) closeComponents(ctx context.Context, comps []Component, closing *atomic.Value) []error {
	var errsOut []error
	for i := len(comps) - 1; i >= 0; i-- {
		if f, ok := comps[i].(Flusher); ok {
			closing.Store("flush " + comps[i].Name())
			if err := f.Flush(ctx); err != nil {
				errsOut = append(errsOut, fmt.Errorf("flush %s: %w", comps[i].Name(), err))
			}
		}
	}
	for _, c := range stopOrder(comps) {
		closing.Store("stop " + c.Name())
		if err := c.Stop(ctx); err != nil {
			errsOut = append(errsOut, fmt.Errorf("stop %s: %w", c.Name(), err))
		}
	}
	return errsOut
}

// stopFirst marks a component that stops before the others, whatever its start
// position (signals).
type stopFirst interface{ stopsFirst() }

// stopOrder is the reverse start order, with the components that stop first in
// front.
func stopOrder(comps []Component) []Component {
	var first, rest []Component
	for i := len(comps) - 1; i >= 0; i-- {
		if _, ok := comps[i].(stopFirst); ok {
			first = append(first, comps[i])
		} else {
			rest = append(rest, comps[i])
		}
	}
	return append(first, rest...)
}

// Blobs returns the blob store; nil in a shell without infrastructure.
func (a *App) Blobs() *blob.Store { a.mu.Lock(); defer a.mu.Unlock(); return a.blobs }

// Areas returns the wiring areas this replica built, in step order: the planned steps of its role (R-ARCH-001). The
// integration tests of the roles compare it with the role table.
func (a *App) Areas() []string {
	out := make([]string, 0, len(a.plan))
	for _, s := range a.plan {
		out = append(out, string(s.area))
	}
	return out
}

// Queue returns the job queue every role enqueues on; nil in a shell without infrastructure.
func (a *App) Queue() *jobs.Queue { a.mu.Lock(); defer a.mu.Unlock(); return a.queue }

// Caches returns the registry in-process caches register with.
func (a *App) Caches() *cache.Registry { a.mu.Lock(); defer a.mu.Unlock(); return a.caches }

// Changes returns the change log, for the writers of change areas.
func (a *App) Changes() *cluster.Changes { a.mu.Lock(); defer a.mu.Unlock(); return a.changes }

// Repositories returns the replica's repository snapshot reader; nil in the shell
// profile.
func (a *App) Repositories() repository.Reader {
	r := part[repositoryArea](a.parts).reader
	if r == nil { // a nil *SnapshotReader in the interface would not be nil
		return nil
	}
	return r
}

// RepositoryService returns the repository write side; nil in the shell profile.
func (a *App) RepositoryService() *repository.Service { return part[repositoryArea](a.parts).service }

// Authorizer returns the decision point for a caller that has no request, nil in
// the shell profile. The integration tests ask it whether a grant has reached the
// replica.
func (a *App) Authorizer() authz.Authorizer {
	e := part[authzArea](a.parts).engine
	if e == nil {
		return nil
	}
	return e
}

// AuthzService returns the policy and role-binding service; nil in the shell
// profile.
func (a *App) AuthzService() *authz.Service { return part[authzArea](a.parts).service }

// Flush writes the download statistics and the repository activity now, which
// Shutdown does at step 6. A test that reads what a replica buffered calls it
// instead of waiting for the flush interval. The audit buffer is not part of it:
// its writer flushes on its own short interval and stops for good at shutdown.
func (a *App) Flush(ctx context.Context) error {
	a.mu.Lock()
	comps := append([]Component(nil), a.comps...)
	a.mu.Unlock()
	var errsOut []error
	for _, c := range comps {
		if s, ok := c.(interface{ Sync(context.Context) error }); ok {
			if err := s.Sync(ctx); err != nil {
				errsOut = append(errsOut, fmt.Errorf("flush %s: %w", c.Name(), err))
			}
		}
	}
	return errors.Join(errsOut...)
}

// Valkey returns the Valkey client; nil in the shell profile.
func (a *App) Valkey() *kv.Valkey { return a.valkey() }

// Signals returns the signal path.
func (a *App) Signals() *cluster.Signals { a.mu.Lock(); defer a.mu.Unlock(); return a.signals }
