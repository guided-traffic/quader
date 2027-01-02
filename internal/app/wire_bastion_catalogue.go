package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/ansible/docgen"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages/readme"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The builder of the Bastions' public catalogues (bastion.md R-BAS-104 to R-BAS-108; W-35's package P6): the worker's job
// bastion-catalogue, its hourly task, the triggers that start it within seconds of a change, and the renderer it reads the
// management API through.

// AreaBastionCatalogue is the trigger of the public catalogue's builder on a replica that claims jobs.
const AreaBastionCatalogue Area = "bastion-catalogue"

// KindBastionCatalogue is the job and the task that build the public catalogues (R-BAS-105).
const KindBastionCatalogue = "bastion-catalogue"

// The figures of the builder (R-BAS-105, the measurement of 2026-11-26 in docs/developer/bastion.md).
const (
	// catalogueSchedule is the reconciliation: every hour by default (maintenance.tasks.bastion-catalogue), so a change a trigger
	// missed stays at most an hour.
	catalogueSchedule = "41 * * * *"
	// catalogueDebounce is the delay of a run a trigger starts: the changes of one publish arrive as several signals and change
	// areas within it, and one run takes them all (the Coalesce key).
	catalogueDebounce = 5 * time.Second
	// catalogueWorkers render the packages of a registration in parallel.
	catalogueWorkers = 4
	// catalogueActiveFor is how long the trigger trusts its answer to "does any registration have a catalogue to build".
	catalogueActiveFor = 10 * time.Second
)

// bastionCatalogueArea is the trigger component; it is nil on a replica that claims no jobs.
type bastionCatalogueArea struct{ trigger *catalogueTrigger }

// catalogueRuntime is what the job's handler runs with, set by the area's step and read late by the handler, because the job
// registry is built before the areas.
type catalogueRuntime struct {
	builder *catalogue.Builder
	regs    func(context.Context) ([]catalogue.Registration, error)
	// again asks for a run after a time, at which a unit whose render failed is to be tried again (catalogue.Report.Next).
	again func(context.Context, time.Duration) error
}

// wireBastionCatalogue builds the builder over the store of 00146 and the renderer of the management API, and the trigger that
// starts its job after a change (R-BAS-105). The renderer and the API services it reads are built at the first run, a job the worker
// claims only once the replica is ready: every area they read exists by then. The trigger is different: its goroutine compares the
// store at once and answers changes from the moment it starts, while the wiring still puts the later steps' results into a.parts, so
// what it lists the registrations over is resolved here, from the step's inputs, and it reads nothing of a.parts.
func (a *App) wireBastionCatalogue(_ context.Context, in infra, co coordArea, id identityArea, _ packagesAPIArea, _ vulnAPIArea) (bastionCatalogueArea, error) {
	if err := requireInputs(AreaBastionCatalogue, given("database", in.db), given("job queue", co.queue)); err != nil {
		return bastionCatalogueArea{}, err
	}
	store := catalogue.NewDB(in.db)
	render := sync.OnceValues(a.catalogueRenderer)
	b := catalogue.New(catalogue.Options{
		Store: store, Renderer: lateRenderer{render}, Main: a.mainOrigins(), PolicyHash: a.readmePolicy(), DocsPolicy: docsPolicy(),
		AnonymousRefused: anonymousRefused(a.cfg), Ecosystems: advisoryEcosystems(), Workers: catalogueWorkers, Log: a.log.With("component", "bastion-catalogue"),
		Losses: func(bastion string, failedUnits map[string]int, listsLeftOut int) {
			a.bastionMetrics().CountCatalogueLosses(bastion, failedUnits, listsLeftOut)
		},
		Waiting: func(ctx context.Context) bool {
			waits, err := co.queue.Waiting(ctx, KindBastionCatalogue)
			return err == nil && waits
		},
	})
	registrations := a.catalogueRegistrations(in, id)
	runAfter := func(ctx context.Context, d time.Duration) error {
		_, err := co.queue.EnqueueNow(ctx, jobs.EnqueueSpec{Kind: KindBastionCatalogue, Delay: d})
		return err
	}
	a.catalogue.set(catalogueRuntime{builder: b, regs: registrations, again: runAfter})
	t := &catalogueTrigger{
		signals: co.signals, log: a.log,
		active: func(ctx context.Context) bool {
			if held, err := store.Held(ctx); err == nil && len(held) > 0 {
				return true
			}
			regs, err := registrations(ctx)
			return err == nil && slices.ContainsFunc(regs, func(r catalogue.Registration) bool { return r.GUI })
		},
		enqueue: func(ctx context.Context) error { return runAfter(ctx, catalogueDebounce) },
		drift: func(ctx context.Context) (bool, error) {
			regs, err := registrations(ctx)
			if err != nil {
				return false, err
			}
			return b.Drift(ctx, regs)
		},
	}
	if co.caches != nil {
		t.register(co.caches)
	}
	return bastionCatalogueArea{trigger: t}, a.startComponent(context.Background(), t)
}

// advisoryEcosystems are the names of the ecosystems by the format whose packages they match, for the builder (catalogue.Options).
func advisoryEcosystems() map[string][]string {
	out := map[string][]string{}
	for _, e := range vulnEcosystems() {
		for _, f := range e.Formats {
			out[f] = append(out[f], e.Name)
		}
	}
	return out
}

// anonymousRefused reports whether the default endpoint admits no request without a credential (its auth.anonymous, R-EP-010), so
// that an anonymous visitor reads nothing and the builder builds every catalogue empty (R-BAS-104). It is the same word the
// handshake's anonymousReads takes from the endpoint (R-BAS-019).
func anonymousRefused(cfg *config.Config) bool {
	for _, e := range cfg.Server.ResolveEndpoints() {
		if e.Default {
			return !e.Anonymous
		}
	}
	return true
}

// registerBastionCatalogueJobs registers the job and its task (R-BAS-105): one run at a time in the installation (Coalesce: a change
// during a run waits as the one job behind it), on the default queue, the reconciliation every hour. A run that leaves units whose render
// failed asks for the next one at the time the first of them is due (Q-BAS-182335); a trigger moves that job earlier. The checkpoint names the
// units in hand (Q-BAS-182340), which a job that waits takes over: the builder compares each with its fingerprint.
func (a *App) registerBastionCatalogueJobs(r *jobs.Registry) {
	r.RegisterKind(KindBastionCatalogue, jobs.KindSpec{
		Queue: "default", DedupMode: jobs.Coalesce, HandsOver: true, MaxAttempts: 3,
		Handler: a.catalogue.handler("the public catalogue's builder", func(ctx context.Context, c catalogueRuntime, run *jobs.Run) error {
			regs, err := c.regs(ctx)
			if err != nil {
				return err
			}
			rep, err := c.builder.Run(ctx, regs, run)
			if !rep.Next.IsZero() && ctx.Err() == nil {
				err = errors.Join(err, c.again(ctx, max(time.Until(rep.Next), catalogueDebounce)))
			}
			if rerr := run.SetResult(map[string]any{
				"built": rep.Built, "dropped": rep.Dropped, "stopped": rep.Stopped, "rendered": rep.Rendered,
				"listed": rep.Listed, "checked": rep.Checked, "unchecked": rep.Unchecked, "documents": rep.Documents, "deleted": rep.Deleted, "failed": rep.Failed,
				"reduced": rep.Reduced, "withheld": rep.Withheld, "waiting": rep.Waiting, "listsLeftOut": rep.ListsLeftOut, "swept": rep.Swept,
			}); rerr != nil && err == nil {
				err = rerr
			}
			return err
		}),
	})
	task := jobs.TaskSpec{Schedule: catalogueSchedule}
	if c, ok := a.cfg.Maintenance.Tasks[KindBastionCatalogue]; ok && c.Schedule != "" {
		task.Schedule, task.Disabled = c.Schedule, !c.Enabled
	}
	r.RegisterTask(KindBastionCatalogue, task)
}

// catalogueRegistrations returns the list of every registration with its switches and the base URL its documents are rendered on
// (R-BAS-104, R-BAS-135): the lexically first of the base URLs its deployments reported within the last 24 hours that are entries of
// server.additional_base_urls, which stays the same whichever deployment of a pair made contact last. A disabled registration's
// catalogue is built on, so that an enable finds it current (R-BAS-133). The list reads the database and the registration service it
// is built over here, never a.parts: the trigger calls it on its own goroutine while the wiring still writes them.
func (a *App) catalogueRegistrations(in infra, id identityArea) func(context.Context) ([]catalogue.Registration, error) {
	regs := a.registrationsOver(in, id)
	return func(ctx context.Context) ([]catalogue.Registration, error) {
		if in.db == nil || regs == nil {
			return nil, errors.New("the public catalogue needs the database and the registrations")
		}
		list, err := catalogue.NewDB(in.db).Registrations(ctx)
		if err != nil {
			return nil, err
		}
		reported := bastionBaseURLs{db: in.db}
		out := make([]catalogue.Registration, 0, len(list))
		for _, l := range list {
			reg, err := regs.Get(ctx, l.Name)
			if err != nil {
				return nil, err
			}
			sw := a.bastionSwitches(l.Name, reg.Switches)
			r := catalogue.Registration{ID: l.ID, Name: l.Name, GUI: sw.GUI, Docs: sw.Docs, HideRepositories: sw.HideRepositories}
			if r.GUI {
				bases, _, err := reported.ReportedBaseURLs(ctx, l.Name)
				if err != nil {
					return nil, err
				}
				r.BaseURL = catalogue.StableBaseURL(bases, a.cfg.Server.AdditionalBaseURLs)
			}
			out = append(out, r)
		}
		return out, nil
	}
}

// bastionSwitches are a registration's switches gui, docs and hideRepositories: the stored ones of its configuration (R-BAS-093,
// R-BAS-102, R-BAS-131), or the test's when it set them (Options.BastionSwitches).
func (a *App) bastionSwitches(name string, stored iface.Switches) iface.Switches {
	sw := stored
	if a.o.BastionSwitches != nil {
		o := a.o.BastionSwitches(name)
		sw.GUI, sw.Docs, sw.HideRepositories = o.GUI, o.Docs, o.HideRepositories
	}
	return sw
}

// mainOrigins are the origins of the main installation no document may name (B.13): server.base_url, every additional base URL and
// every further endpoint's base URL. The builder replaces an occurrence with the registration's base URL, which is one of them.
func (a *App) mainOrigins() []string {
	var out []string
	for _, o := range a.ownOrigins() {
		if u, err := url.Parse(o); err == nil && u.Scheme != "" && u.Host != "" {
			out = append(out, u.Scheme+"://"+u.Host)
		}
	}
	return out
}

// readmePolicy is the README renderer's policy hash: a changed sanitizer renders every document again (D1).
func (a *App) readmePolicy() string {
	if rd := part[packagesAPIArea](a.parts).services.Readme; rd != nil {
		return rd.PolicyHash()
	}
	return ""
}

// docsPolicy is what besides the README policy decides the documentation's HTML the catalogue keeps (R-BAS-124): the README
// renderer's version and the Ansible markup converter's. Both convert on every read of the main installation, so no stored fact
// changes with them.
func docsPolicy() string {
	return "readme/" + strconv.Itoa(readme.Version) + " ansible-markup/" + strconv.Itoa(docgen.MarkupVersion)
}

// catalogueRenderer builds the renderer: the management API's handlers on a router of the default endpoint's snapshot, behind a
// chain that resolves the base URL and nothing else (no limit, no request log, no usage record, every caller anonymous). The
// request comes from the loopback, which this resolver alone trusts, with the Bastion's origin as the forwarded one, so the base
// URL of every link is the Bastion's, as for a request of the Bastion itself (R-BAS-104).
func (a *App) catalogueRenderer() (catalogue.Renderer, error) {
	var def *config.ResolvedEndpoint
	for _, e := range a.cfg.Server.ResolveEndpoints() {
		if e.Default {
			def = &e
		}
	}
	if def == nil {
		return nil, errors.New("the public catalogue: no default endpoint")
	}
	ep, err := httpserver.NewEndpoint(*def, a.cfg.Server.AdditionalBaseURLs, httpserver.ForRoleFamilies(config.RoleFamilies(config.RoleAPI)))
	if err != nil {
		return nil, err
	}
	resolver, err := httpserver.NewResolver([]string{catalogueLoopback + "/32"}, def.BaseURL, a.cfg.Server.AdditionalBaseURLs,
		httpserver.WithForwardedHeader(httpserver.HeaderXForwardedFor), httpserver.ForEndpoint(ep))
	if err != nil {
		return nil, err
	}
	doc, err := a.apiDocument()
	if err != nil {
		return nil, err
	}
	router := httpserver.NewEndpointRouter(ep)
	// No interface route answers here: the Bastion's services are none, and the routes the builder reads need none.
	v1.New(a.apiOptions(doc, v1.BastionServices{}, nil, nil)).Register(router)
	statement := a.cfg.Database.RequestStatementTimeout
	chain := httpserver.Chain{
		Router: router, Log: a.log, Endpoint: ep, Resolver: resolver,
		RequestContext: func(ctx context.Context) context.Context { return meta.WithStatementTimeout(ctx, statement) },
	}
	return chainRenderer{h: chain.Handler()}, nil
}

// catalogueLoopback is the peer of the renderer's requests.
const catalogueLoopback = "127.0.0.1"

// chainRenderer reads through the renderer's chain.
type chainRenderer struct{ h http.Handler }

// Get implements catalogue.Renderer. The request carries the registration, so that every decision of the render is bounded by what
// it distributes (authorization.md R-AUTHZ-043, bastion.md Q-BAS-523): the anonymous subject of the render is the one of a forward
// through that Bastion. The catalogue keeps the answer until the next change, so it is computed now (caller.WithKeptAnswer).
// Each render is a step of the run: what a page charges is given back with its answer.
func (c chainRenderer) Get(ctx context.Context, bastion, base, target string) (catalogue.Answer, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return catalogue.Answer{}, fmt.Errorf("the public catalogue: the base URL %q", base)
	}
	if bastion == "" {
		return catalogue.Answer{}, errors.New("the public catalogue: a render without its Bastion")
	}
	ctx, end := workmem.Scope(ctx)
	defer end()
	req, err := http.NewRequestWithContext(caller.WithKeptAnswer(caller.WithBastion(ctx, bastion)), http.MethodGet, target, nil)
	if err != nil {
		return catalogue.Answer{}, err
	}
	req.Host, req.RemoteAddr = u.Host, catalogueLoopback+":1"
	req.Header.Set("X-Forwarded-Proto", u.Scheme)
	req.Header.Set("X-Forwarded-Host", u.Host)
	w := &answerWriter{h: http.Header{}}
	c.h.ServeHTTP(w, req)
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return catalogue.Answer{Status: w.status, ContentType: w.h.Get("Content-Type"), Body: w.b.Bytes()}, nil
}

// answerWriter keeps an answer in memory.
type answerWriter struct {
	h      http.Header
	status int
	b      bytes.Buffer
}

func (w *answerWriter) Header() http.Header { return w.h }
func (w *answerWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
}

func (w *answerWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.b.Write(p)
}

// lateRenderer builds the renderer at its first read.
type lateRenderer struct {
	f func() (catalogue.Renderer, error)
}

// Get implements catalogue.Renderer.
func (l lateRenderer) Get(ctx context.Context, bastion, base, target string) (catalogue.Answer, error) {
	r, err := l.f()
	if err != nil {
		return catalogue.Answer{}, err
	}
	return r.Get(ctx, bastion, base, target)
}

// catalogueTrigger starts the job a debounce after a change that may change a catalogue (R-BAS-105): a package's metadata, a
// verdict of the malware scanning or of a signature, a repository's settings, the authorization, the advisory data. It enqueues
// only while some registration's web interface is on or some registration still holds a catalogue, so an installation without
// one queues nothing. When its replica starts it starts a run once if the store does not hold what a run would leave, so that a
// change of the configuration a run reads, which only a restart applies, does not wait for the hourly run (catalogue.Builder.Drift).
// The status badges' job starts on the same changes (wire_status_badges.go, R-API-087): the trigger is the same with another cache's
// name and no drift.
type catalogueTrigger struct {
	signals *cluster.Signals
	log     *slog.Logger
	// name is the trigger's cache in the registry, "bastion_catalogue_trigger" when empty; what names the job in its log lines.
	name, what string
	// active answers whether some registration holds a catalogue or has its web interface on; enqueue starts the job a debounce
	// later; drift answers whether a run would change what the store holds (nil: no run at a start).
	active  func(context.Context) bool
	enqueue func(context.Context) error
	drift   func(context.Context) (bool, error)

	kick   chan struct{}
	cancel context.CancelFunc
	unsub  []func()
	wg     sync.WaitGroup
	// activeAt and wasActive cache the answer of active for catalogueActiveFor.
	mu        sync.Mutex
	activeAt  time.Time
	wasActive bool
}

// catalogueTriggerAreas are the change areas after which the trigger starts a run: a repository's settings, the authorization, the
// advisory data, a new signature set in use and a change of the rescan settings, which change the catalogue's state (R-MAL-042,
// Q-BAS-491), a registration's configuration, whose switches gui and docs decide what is built (R-BAS-102), and what a Bastion may
// distribute (R-BAS-134).
func catalogueTriggerAreas() []string {
	return []string{
		cluster.AreaRepoConfig, cluster.AreaAuthz, cluster.AreaVulnData, cluster.AreaMalwareDatabase, cluster.AreaMalwareSettings,
		cluster.AreaBastionConfiguration, cluster.AreaBastionDistribution,
	}
}

// catalogueTriggerSignals are the signals after which the trigger starts a run: a package's metadata, a malware or a signature verdict, a
// write of findings (vuln_findings, R-VULN-054: an evaluation, an image scan's detection, a triage), and a Bastion's contact that reported a base URL none of its registration's replicas reported within the last 24 hours
// (bastion_base_url, Q-BAS-499, R-BAS-135): a web interface switched on before its Bastion first connected, a Bastion that moved, or
// a new deployment of a pair, which may move the stable base URL, is built within seconds of the contact.
func catalogueTriggerSignals() []string {
	return []string{cluster.AreaMetadataChanged, cluster.AreaMalwareVerdict, cluster.AreaSignatureVerdict, cluster.AreaVulnFindings, cluster.AreaBastionBaseURL}
}

// register hears the change areas through the cache registry. A change of a registration's configuration forgets the cached answer
// of active first: the switch it carries may be what turns a web interface on.
func (t *catalogueTrigger) register(caches *cache.Registry) {
	name := t.name
	if name == "" {
		name = "bastion_catalogue_trigger"
	}
	cache.Register(caches, name, cache.Options[struct{}, struct{}]{
		MaxEntries: 1, SafetyTTL: time.Hour, Areas: catalogueTriggerAreas(),
		OnChange: func(_ *cache.Cache[struct{}, struct{}], area string, _ int, _ json.RawMessage) {
			if area == cluster.AreaBastionConfiguration {
				t.forget()
			}
			t.fire()
		},
		OnFlush: func(string) { t.forget(); t.fire() },
	})
}

// forget drops the cached answer of active, so that the next change asks again.
func (t *catalogueTrigger) forget() {
	t.mu.Lock()
	t.activeAt = time.Time{}
	t.mu.Unlock()
}

// Name implements Component.
func (t *catalogueTrigger) Name() string {
	if t.name != "" {
		return strings.ReplaceAll(t.name, "_", "-")
	}
	return "bastion-catalogue-trigger"
}

// job is what the log lines name.
func (t *catalogueTrigger) job() string {
	if t.what != "" {
		return t.what
	}
	return "the public catalogue's builder"
}

func (t *catalogueTrigger) fire() {
	select {
	case t.kick <- struct{}{}:
	default:
	}
}

// Start subscribes to the signals and runs the enqueue loop, after the check of the store against what a run would leave.
func (t *catalogueTrigger) Start(ctx context.Context) error {
	if t.kick == nil {
		t.kick = make(chan struct{}, 1)
	}
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	t.cancel = cancel
	if t.signals != nil {
		for _, area := range catalogueTriggerSignals() {
			unsub, err := t.signals.Subscribe(lctx, area, func([]string, bool) { t.fire() })
			if err != nil {
				t.log.Warn(t.job()+" does not hear a signal; its hourly run takes the change", "area", area, "error", err)
				continue
			}
			t.unsub = append(t.unsub, unsub)
		}
	}
	t.wg.Add(1)
	go func() {
		defer t.wg.Done()
		if t.drift != nil {
			if drift, err := t.drift(lctx); err != nil && lctx.Err() == nil {
				t.log.Warn(t.job()+" could not compare its store with the configuration; its hourly run does", "error", err)
			} else if drift {
				t.start(lctx)
			}
		}
		for {
			select {
			case <-lctx.Done():
				return
			case <-t.kick:
			}
			if t.isActive(lctx) {
				t.start(lctx)
			}
		}
	}()
	return nil
}

// start enqueues the job.
func (t *catalogueTrigger) start(ctx context.Context) {
	if err := t.enqueue(ctx); err != nil && ctx.Err() == nil {
		t.log.Warn(t.job()+" was not started after a change; its hourly run takes it", "error", err)
	}
}

// isActive reports whether some registration has a catalogue to build or to drop.
func (t *catalogueTrigger) isActive(ctx context.Context) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.activeAt.IsZero() && time.Since(t.activeAt) < catalogueActiveFor {
		return t.wasActive
	}
	t.wasActive, t.activeAt = t.active(ctx), time.Now()
	return t.wasActive
}

// Stop implements Component.
func (t *catalogueTrigger) Stop(context.Context) error {
	for _, u := range t.unsub {
		u()
	}
	if t.cancel != nil {
		t.cancel()
	}
	t.wg.Wait()
	return nil
}
