package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/statusbadge"
	badgestore "github.com/guided-traffic/quader/internal/statusbadge/store"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The status badges of public packages (api-and-ui.md R-API-087): the store of the kept pictures (00170, 00354, 00391), the replica's cache
// of them where the management API is served, and where jobs are claimed the job status-badges that keeps them current and its trigger.

// AreaStatusBadges is the status badges' store, cache, job and trigger.
const AreaStatusBadges Area = "status-badges"

// KindStatusBadges is the job and the task that keep the kept badges current (R-API-087).
const KindStatusBadges = "status-badges"

// The figures of the badges (R-API-087, Q-API-484).
const (
	// statusBadgeSchedule is the reconciliation: every hour, so that a change no trigger heard (a demand crossing into overdue, a
	// signal lost) shows within an hour.
	statusBadgeSchedule = "23 * * * *"
	// statusBadgeDebounce takes the signals of one change in one run, as the catalogue's builder does.
	statusBadgeDebounce = 5 * time.Second
	// statusBadgeEntries bounds a replica's cache: an entry is three pictures of about 2 KB each and their documents, so the
	// cache holds at most about 30 MB; the addresses in use are a few hundred in a large installation.
	statusBadgeEntries = 4096
	// statusBadgeSafetyTTL bounds an entry's age should an invalidation be missed (R-ARCH-018).
	statusBadgeSafetyTTL = 10 * time.Minute
	// statusBadgeRefusals bounds a replica's cache of the addresses that named nothing public: an entry is the address's hash of 32 bytes,
	// about 200 with what the cache keeps beside it, so the cache holds at most about 3.3 MB whatever a caller sends (Q-API-633); a name
	// asked for again within statusbadge.NotFoundFor costs nothing while fewer than this many others were refused since.
	statusBadgeRefusals = 16384
)

// statusBadgesArea is what the management API's handler of the address takes.
type statusBadgesArea struct{ services v1.StatusBadgeServices }

// statusBadgeRuntime is what the job's handler runs with, set by the step and read late, as the catalogue's.
type statusBadgeRuntime struct {
	store *badgestore.Store
	// read builds the job's readers once, by the endpoint's name (badgeReaders).
	read func() (map[string]http.Handler, error)
}

// wireStatusBadges builds the store; on a replica that serves the management API the cache of kept addresses and the one of refused
// addresses, which the change area status_badge empties; on a replica that claims jobs the job's runtime and its trigger, which starts it on the changes that start the
// public catalogue's builder, while some address is kept.
func (a *App) wireStatusBadges(_ context.Context, in infra, co coordArea) (statusBadgesArea, error) {
	if err := requireInputs(AreaStatusBadges, given("database", in.db)); err != nil {
		return statusBadgesArea{}, err
	}
	store := badgestore.New(in.db, in.changes)
	out := statusBadgesArea{services: v1.StatusBadgeServices{Store: store, Writes: in.sys}}
	role := a.id.Role
	if role != config.RoleWorker && co.caches != nil {
		out.services.Cache = cache.Register(co.caches, "status_badge", cache.Options[badgestore.Key, badgestore.Pictures]{
			MaxEntries: statusBadgeEntries, SafetyTTL: statusBadgeSafetyTTL, Areas: []string{cluster.AreaStatusBadge},
		})
		out.services.Refusals = cache.Register(co.caches, "status_badge_refusal", cache.Options[[sha256.Size]byte, struct{}]{
			MaxEntries: statusBadgeRefusals, SafetyTTL: statusbadge.NotFoundFor, Areas: []string{cluster.AreaStatusBadge},
		})
	}
	if role != config.RoleWorker && role != config.RoleAll {
		return out, nil
	}
	a.badges.set(statusBadgeRuntime{store: store, read: sync.OnceValues(a.badgeReaders)})
	if co.queue == nil {
		return out, nil
	}
	t := &catalogueTrigger{
		signals: co.signals, log: a.log, name: "status_badge_trigger", what: "the status badges' job",
		active: func(ctx context.Context) bool {
			held, err := store.Held(ctx)
			return err == nil && held
		},
		enqueue: func(ctx context.Context) error {
			_, err := co.queue.EnqueueNow(ctx, jobs.EnqueueSpec{Kind: KindStatusBadges, Delay: statusBadgeDebounce})
			return err
		},
	}
	if co.caches != nil {
		t.register(co.caches)
	}
	return out, a.startComponent(context.Background(), t)
}

// registerStatusBadgeJobs registers the job and its task (R-API-087): one run at a time in the installation, the reconciliation every
// hour.
func (a *App) registerStatusBadgeJobs(r *jobs.Registry) {
	r.RegisterKind(KindStatusBadges, jobs.KindSpec{
		Queue: "default", DedupMode: jobs.Coalesce, MaxAttempts: 3,
		Handler: a.badges.handler("the status badges' job", func(ctx context.Context, rt statusBadgeRuntime, run *jobs.Run) error {
			rep, err := rt.refresh(ctx)
			if rerr := run.SetResult(map[string]any{"kept": rep.kept, "changed": rep.changed, "deleted": rep.deleted, "failed": rep.failed}); rerr != nil && err == nil {
				err = rerr
			}
			return err
		}),
	})
	task := jobs.TaskSpec{Schedule: statusBadgeSchedule}
	if c, ok := a.cfg.Maintenance.Tasks[KindStatusBadges]; ok && c.Schedule != "" {
		task.Schedule, task.Disabled = c.Schedule, !c.Enabled
	}
	r.RegisterTask(KindStatusBadges, task)
}

// badgeReport is what a run did.
type badgeReport struct{ kept, changed, deleted, failed int }

// refresh reads every kept address live on its endpoint, as its first request did, and writes the ones whose pictures moved, in one
// transaction that notifies status_badge; an address that names nothing public there any more is deleted. An address whose read failed
// is left as it is and counted; the run fails after the others are written, so the queue tries it again.
func (rt statusBadgeRuntime) refresh(ctx context.Context) (badgeReport, error) {
	kept, err := rt.store.Keys(ctx)
	if err != nil {
		return badgeReport{}, err
	}
	readers, err := rt.read()
	if err != nil {
		return badgeReport{}, err
	}
	changes, failures := badgeChanges(kept, func(k badgestore.Kept) ([]statusbadge.State, error) { return liveBadge(ctx, readers, k) })
	rep := badgeReport{kept: len(kept), failed: len(failures)}
	rep.changed, rep.deleted, err = rt.store.Apply(ctx, changes)
	return rep, errors.Join(append(failures, err)...)
}

// badgeChanges are the writes of a run: an address whose pictures, drawn now of its states read now, differ from the kept fingerprint is
// rewritten, one that names nothing public is deleted, an unchanged one is not written at all; a failed read leaves its address as it is.
func badgeChanges(kept []badgestore.Kept, read func(badgestore.Kept) ([]statusbadge.State, error)) ([]badgestore.Change, []error) {
	var changes []badgestore.Change
	var failures []error
	for _, k := range kept {
		states, err := read(k)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if len(states) > 0 && badgestore.Fingerprint(states) == k.Fingerprint {
			continue
		}
		changes = append(changes, badgestore.Change{Key: k.Key, States: states})
	}
	return changes, failures
}

// liveBadge asks the address in process on its endpoint with the job's sink (v1.WithBadgeSink): the states the anonymous reads answer
// there now, none for an address that names nothing public there and for an endpoint that is not configured any more or serves no badge.
// Each address is a step of the run: what its read charges is given back with its states.
func liveBadge(ctx context.Context, readers map[string]http.Handler, k badgestore.Kept) ([]statusbadge.State, error) {
	h, ok := readers[k.Endpoint]
	if !ok {
		return nil, nil
	}
	ctx, end := workmem.Scope(ctx)
	defer end()
	var states []statusbadge.State
	req, err := http.NewRequestWithContext(v1.WithBadgeSink(ctx, &states), http.MethodGet, v1.BadgeTarget(k.Project, k.Repository, k.Subject, k.Version), nil)
	if err != nil {
		return nil, err
	}
	req.RemoteAddr = catalogueLoopback + ":1"
	w := &answerWriter{h: http.Header{}}
	h.ServeHTTP(w, req)
	if w.status != http.StatusNoContent {
		return nil, errors.New("the status badges' job: " + k.Project + "/" + k.Repository + " " + k.Subject + " answered " + http.StatusText(w.status) + ": " + w.b.String())
	}
	return states, nil
}

// badgeReaders builds the job's readers by the endpoint's name: the management API's handlers on a router of each configured endpoint that
// serves the family api, behind a chain that resolves the client and nothing else (no limit, no request log, every caller anonymous), as
// the public catalogue's renderer is built. Every request a reader serves is its endpoint's anonymous caller's, so the endpoint's
// exposure rules and its rule for anonymous requests decide it. The endpoints are the configuration's, whichever process serves them.
func (a *App) badgeReaders() (map[string]http.Handler, error) {
	doc, err := a.apiDocument()
	if err != nil {
		return nil, err
	}
	api := v1.New(a.apiOptions(doc, v1.BastionServices{}, nil, nil))
	out := map[string]http.Handler{}
	for _, e := range a.cfg.Server.ResolveEndpoints() {
		if !e.Serves(config.SurfaceAPI) {
			continue
		}
		if out[e.Name], err = a.badgeReader(api, e); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// badgeReader is the reader of one endpoint over the management API's handlers.
func (a *App) badgeReader(api *v1.Server, e config.ResolvedEndpoint) (http.Handler, error) {
	ep, err := httpserver.NewEndpoint(e, a.cfg.Server.AdditionalBaseURLs, httpserver.ForRoleFamilies(config.RoleFamilies(config.RoleAPI)))
	if err != nil {
		return nil, err
	}
	var additional []string
	if e.Default {
		additional = a.cfg.Server.AdditionalBaseURLs
	}
	resolver, err := httpserver.NewResolver([]string{catalogueLoopback + "/32"}, e.BaseURL, additional, httpserver.ForEndpoint(ep))
	if err != nil {
		return nil, err
	}
	router := httpserver.NewEndpointRouter(ep)
	api.Register(router)
	statement := a.cfg.Database.RequestStatementTimeout
	chain := httpserver.Chain{
		Router: router, Log: a.log, Endpoint: ep, Resolver: resolver,
		RequestContext: func(ctx context.Context) context.Context { return meta.WithStatementTimeout(ctx, statement) },
	}
	base, err := url.Parse(e.BaseURL)
	if err != nil {
		return nil, err
	}
	h := chain.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = base.Host
		h.ServeHTTP(w, r)
	}), nil
}
