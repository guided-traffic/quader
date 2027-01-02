package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/api/bastionmark"
	"github.com/guided-traffic/quader/internal/api/edge"
	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
)

// The wiring of the main installation's side of the quader Bastion (docs/developer/bastion.md, R-BAS-004 to
// R-BAS-017). The contract work wires nothing but the seams' places: the chain stage of the default endpoint,
// which is empty until the work packages fill it.
//
// Each work package edits its own marked block, and only that one, and adds the fields it needs to App in
// its own block of app.go:
//
//   - package 1 (registrations, the bst token type): builds the bastionmain.TokenAuthenticator;
//   - package 2 (interface handlers, recognition): the Recognize stage and the interface services;
//   - package 3 (marking, write probe): builds the bastionmain.ShapeResolver (package 2's check uses it) and
//     the Mark stage.

// bastionStage returns the Bastion stage of an endpoint's chain (httpserver.Chain.Bastion): only the default
// endpoint serves the Bastion interface and recognizes Bastion requests (R-BAS-005), so every other endpoint
// gets none.
func (a *App) bastionStage(rt *endpointRuntime) (func(http.Handler) http.Handler, error) {
	if !rt.cfg.Default {
		return nil, nil
	}
	st, err := a.bastionStages(rt)
	if err != nil {
		return nil, err
	}
	return st.Chain(), nil
}

// bastionStages assembles the two stages. A stage whose package is not built is nil, and a nil stage is
// skipped, so a main installation without the Bastion work in this build behaves as before.
func (a *App) bastionStages(rt *endpointRuntime) (bastionmain.Stages, error) {
	var st bastionmain.Stages
	// >>> package 2
	snap := a.bastionSnapshot()
	snap.WarnOverlap(prefixesOf(rt.cfg.TrustedProxies))
	forwarded, err := a.bastionForwarded(rt, snap.Egress)
	if err != nil {
		return st, err
	}
	// A hard disable cuts the Bastion's forwards in flight on this replica as soon as the snapshot holds it (R-BAS-133).
	inflight := a.bastionInFlight()
	if snap != nil {
		snap.OnHardDisabled(func(id string) { inflight.Cancel(id) })
	}
	st.Recognize = a.bastionRecognize(rt.ep, forwarded, snap, inflight)
	// <<< package 2

	// >>> package 3
	if shapes := a.bastionShapes(); shapes != nil {
		st.Mark = bastionmark.New(bastionmark.Options{
			Shapes: shapes, Metrics: a.bastionMetrics(), Log: a.log.With("component", "bastion"), Limits: a.bastionSubjectLimits(),
			HopMark: &a.hop, Watch: a.bastionWatch(), Distributes: a.distributesThrough,
		}).Stage()
	}
	// <<< package 3
	return st, nil
}

// >>> package 1

// bastionRegistrations builds the registration service behind /api/v1/bastions (R-BAS-004). It is nil on a
// replica that has no identity area (a worker), whose API operations then answer 503.
func (a *App) bastionRegistrations() *bastionmain.Registrations {
	return a.registrationsOver(part[infra](a.parts), part[identityArea](a.parts))
}

// registrationsOver builds the registration service over the given parts, nil without the database or the token service.
func (a *App) registrationsOver(in infra, id identityArea) *bastionmain.Registrations {
	if in.db == nil || id.tokens == nil {
		return nil
	}
	return bastionmain.NewRegistrations(bastionmain.RegistrationOptions{
		DB: in.db, Notifier: in.changes, Recorder: in.rec, Tokens: id.tokens, Max: a.cfg.Bastions.MaxRegistrations,
		DeclaredSecrets: DeclaredBastionSecrets(a.cfg),
	})
}

// DeclaredBastionSecrets names, by registration, the Secret of each token bastions.declared declares (R-BAS-127), for the mark the API
// shows; nil without a declaration.
func DeclaredBastionSecrets(cfg *config.Config) map[string]string {
	if len(cfg.Bastions.Declared) == 0 {
		return nil
	}
	out := make(map[string]string, len(cfg.Bastions.Declared))
	for name, d := range cfg.Bastions.Declared {
		out[name] = d.SecretName
	}
	return out
}

// bastionAuthenticator builds the bastionmain.TokenAuthenticator over the token service (R-BAS-005): the
// recognition stage of package 2 validates a Bastion token with it. It is nil where the token service is not
// built.
func (a *App) bastionAuthenticator() bastionmain.TokenAuthenticator {
	id := part[identityArea](a.parts)
	if id.tokens == nil {
		return nil
	}
	return bastionmain.NewAuthenticator(id.tokens)
}

// <<< package 1
// >>> package 3

// bastionShapes returns the ShapeResolver over the decision point (R-BAS-012): the Mark stage asks it for the
// caller's shape on the addressed repository and the check operation for a credential it has validated. A
// replica without the authorization area has none.
func (a *App) bastionShapes() bastionmain.ShapeResolver {
	eng := part[authzArea](a.parts).engine
	if eng == nil {
		return nil
	}
	return bastionmain.NewShapeResolver(eng)
}

// bastionMetrics returns the metrics of the main installation's side, registered once: the Mark stage counts
// the forwarded requests on the value the interface handlers count the interface requests on.
func (a *App) bastionMetrics() *bastionmain.Metrics {
	a.bastionMxOnce.Do(func() {
		m, err := bastionmain.NewMetrics(a.tele.metrics.Registry())
		if err != nil {
			a.log.Error("the Bastion metrics could not be registered", "error", err)
			return
		}
		a.bastionMx = m
	})
	return a.bastionMx
}

// <<< package 3

// >>> package 2

// bastionRecognize is the Recognize stage (R-BAS-008, R-BAS-009): its refusals are problem details of the
// management API on every path, written with the request's ID and logger. The source of a Bastion token is the
// request as stage 5 resolved it, before the Bastion's forwarded headers count (R-BAS-017); the snapshot names the networks
// of each registration (Q-BAS-430) and its disable (R-BAS-133), whose hard way cancels the forwards inflight holds. A path of a family
// the endpoint does not serve is neither an interface call nor a forward the stage lets through (R-ARCH-005).
func (a *App) bastionRecognize(ep *httpserver.Endpoint, forwarded func(*http.Request) context.Context, snap *bastionmain.RegistrationSnapshot, inflight *bastionmain.InFlight) func(http.Handler) http.Handler {
	var serves func(string) bool
	if ep != nil {
		serves = ep.ServesRequest
	}
	return bastionmain.Recognize(bastionmain.RecognizeOptions{
		Tokens: a.bastionAuthenticator(), Metrics: a.bastionMetrics(), Throttle: a.bastionThrottle(bastionmain.ThrottleScope), Egress: snap.Egress,
		Disabled: snap.Disabled, InFlight: inflight, Serves: serves,
		Formats: a.bastionFormats, Binding: a.bastionBinding, Watch: a.bastionWatch(),
		Source: func(r *http.Request) (string, string) {
			src := caller.SourceFrom(r.Context())
			return src.ClientAddr, src.UserAgent
		},
		Forwarded: forwarded,
		Problem: func(w http.ResponseWriter, r *http.Request, err error) {
			errs.Write(w, r, err, httpserver.RequestID(r.Context()), httpserver.Logger(r.Context()))
		},
	})
}

// bastionForwarded is the re-derivation of the forwarded headers of a recognized Bastion request (R-BAS-017,
// Q-BAS-334, Q-BAS-430): when the address that reached this installation - stage 5's client address, after the main
// installation's own ingress in server.trusted_proxies - lies in the networks of the request's own registration
// (Recognition.FromEgress), the request is resolved again with those networks trusted as well, so the caller's address the
// Bastion forwards and the Bastion's host count for this request and no other. A recognized request from any other address,
// and every request of a registration that lists no network, keeps what stage 5 resolved, and its request line carries
// bastion_egress "unlisted", or "none" where the registration lists no network. egress returns a registration's networks.
func (a *App) bastionForwarded(rt *endpointRuntime, egress func(string) []netip.Prefix) (func(*http.Request) context.Context, error) {
	res, err := httpserver.NewResolver(rt.cfg.TrustedProxies, rt.cfg.BaseURL, a.cfg.Server.AdditionalBaseURLs,
		httpserver.WithForwardedHeader(httpserver.ForwardedHeader(a.cfg.Server.ForwardedHeader)), httpserver.ForEndpoint(rt.ep))
	if err != nil {
		return nil, fmt.Errorf("the re-derivation of a Bastion's forwarded headers: %w", err)
	}
	return func(r *http.Request) context.Context {
		ctx := r.Context()
		rec, ok := bastionmain.RecognitionFrom(ctx)
		if !ok {
			return ctx
		}
		if !rec.FromEgress {
			// Not one of the registration's networks: what the request forwards does not count, and the line says so.
			observability.RequestInfoFrom(ctx).SetField("bastion_egress", rec.Egress())
			return ctx
		}
		info := res.AlsoTrusting(egress(rec.BastionID)).Resolve(r)
		if !rt.ep.ChecksHost() && info.BaseURL != rt.cfg.BaseURL {
			// An endpoint without a host set binds by the request's own host (R-EP-006), which for a Bastion's forward is the main
			// installation's; the Bastion's host is the one of the response base URL the request resolved to, and its binding is
			// the one the request reaches and the handshake names (R-BAS-057, Q-BAS-178).
			if u, err := url.Parse(info.BaseURL); err == nil && u.Hostname() != "" {
				info.RootRepository = rt.ep.HostRoot(u.Hostname())
			}
		}
		annotate(r, info)
		return httpserver.WithResolved(ctx, info)
	}, nil
}

// prefixesOf reads a list of addresses and networks as validated configuration holds them; an entry that is neither is left out.
func prefixesOf(entries []string) []netip.Prefix {
	var out []netip.Prefix
	for _, e := range entries {
		if p, err := netip.ParsePrefix(e); err == nil {
			out = append(out, p.Masked())
		} else if a, err := netip.ParseAddr(e); err == nil {
			out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
		}
	}
	return out
}

// LimiterBastionDownloadEvents is the limiter of R-ARCH-034 the download events of a Bastion registration are
// charged to, in units of config.DownloadEventsPerUnit events, the registration as the bucket (R-BAS-016,
// Q-BAS-117).
const LimiterBastionDownloadEvents = "bastion.download_events"

// bastionEventBudget charges a batch of download events to its registration, its events rounded up to whole
// units; nil on a replica without the limiter.
func (a *App) bastionEventBudget() bastionmain.EventBudget {
	lim := part[limitsArea](a.parts).bastionEvents
	if lim == nil {
		return nil
	}
	dl := a.cfg.Bastions.Downloads
	return func(ctx context.Context, bastionID string, events int) (bool, time.Duration) {
		v := lim.TakeNAt(ctx, "bastion:"+bastionID, dl.Units(events), httpserver.InfoFrom(ctx).Received)
		return v.Allowed, v.RetryAfter
	}
}

// downloadUnitOf names the unit of an item a Bastion reports it served (operations-and-observability.md R-OPS-054), as the
// main installation's own download event of the item names it: the repository's format classifies the path and declares the unit.
// A repository this replica does not know, or one of a format it has not, names none.
func (a *App) downloadUnitOf(ctx context.Context, repo, path string) (pkg, version, key string) {
	repos := part[repositoryArea](a.parts).reader
	name, err := qname.ParseRepo(repo)
	if repos == nil || err != nil {
		return "", "", ""
	}
	r, err := repos.ByName(ctx, name)
	if err != nil {
		return "", "", ""
	}
	f, ok := formats.Lookup(r.Format)
	if !ok {
		return "", "", ""
	}
	u := formathost.UnitOf(f, path, "")
	return u.Package, u.Version, u.Key
}

// bastionThrottle builds the failed-credential throttle of the request's client address for a Bastion token, with
// the budget scope names: the limiter and the exempt addresses of the authentication stage (R-AUTH-038). A replica
// without the limiter (the shell profile) has none.
func (a *App) bastionThrottle(scope string) func(*http.Request) bastionmain.Throttle {
	lim := part[limitsArea](a.parts).failures
	if lim == nil {
		return nil
	}
	exempt := a.cfg.Auth.RateLimit.ExemptPrefixes()
	return func(r *http.Request) bastionmain.Throttle {
		// A nil token.Throttle converts to a nil bastionmain.Throttle: no typed nil.
		return auth.NewAddressThrottle(lim, clientAddr(r), exempt, scope)
	}
}

// bastionServices are the services of the interface operations of the default endpoint (R-BAS-010,
// R-BAS-011, R-BAS-015, R-BAS-016); a replica without a database, and every other endpoint, has none.
func (a *App) bastionServices(rt *endpointRuntime) v1.BastionServices {
	in, id := part[infra](a.parts), part[identityArea](a.parts)
	if !rt.cfg.Default || in.db == nil || id.settings == nil {
		return v1.BastionServices{}
	}
	cfg := a.cfg
	rec := a.auditRecorder()
	contacts := bastionmain.NewContacts(bastionmain.ContactOptions{DB: in.db, Audit: rec, Signals: contactSignals(in.signals), Log: a.log})
	return v1.BastionServices{
		Config: cfg.Bastions, Release: buildVersion(), BaseURL: cfg.Server.BaseURL,
		AnonymousReads: func(_ context.Context, bastionID string) bool {
			return rt.cfg.Anonymous && a.anonymousReadsThrough(bastionID)
		},
		Authenticate: a.bastionCheckStage(rt),
		Shapes:       a.bastionShapes(),
		Feed: bastionmain.NewFeed(bastionmain.FeedOptions{
			DB: in.db, Lookback: cfg.Bastions.Feed.Lookback, MaxPage: cfg.Bastions.Feed.MaxPage, Endpoint: rt.cfg.Name, Log: a.log,
		}),
		Contacts:    contacts,
		Deployments: contacts.Deployments,
		Downloads: bastionmain.NewIntake(bastionmain.IntakeOptions{
			DB: in.db, Audit: rec, MaxBatch: cfg.Bastions.Downloads.MaxBatch, MaxAge: cfg.Bastions.Downloads.MaxAge, Record: cfg.Audit.RecordDownloads,
			Events: a.bastionEventBudget(), Unit: a.downloadUnitOf, Usage: a.bastionUsage(), Links: a.bastionLinkUses(),
			Spooled: bastionmain.NewSpooledLedger(in.db), Batches: in.db, Served: in.db,
		}),
		// The handshake's format table (R-BAS-057) and the binding of the Bastion's host as the match of /v2/ reads it.
		Formats:         handshakeFormats(a.bastionFormats(), rt.cfg.Anonymous),
		BoundRepository: a.bastionBoundRepository(),
		Configuration:   a.bastionConfiguration(),
		// The public catalogue the builder keeps (R-BAS-101, wire_bastion_catalogue.go).
		Catalogue: catalogue.NewDB(in.db),
		SwitchedOff: func(rec bastionmain.Recognition, sw bastionmain.OffSwitch) {
			a.bastionMetrics().CountRefusal(rec.Bastion, bastionmain.RefusedSwitchedOff)
			a.bastionWatch().SwitchedOff(rec, sw)
		},
		CheckCredential: a.bastionWatch().CheckCredential,
		AnonymousCheck:  a.bastionWatch().AnonymousCheck,
		Checked:         a.bastionWatch().Checked,
		SubjectLimits:   a.bastionSubjectLimits(),
		Holds:           a.bastionHolds(),
	}
}

// recordBoundHosts records the default endpoint's host_roots when this replica starts with others than the database holds, with the
// event whose settings entry makes every Bastion ask for the handshake that names the binding of its host (R-BAS-057, Q-BAS-579).
// A replica without a client listener serves no Bastion. A failed write does not stop the start: the Bastions then learn the binding
// at their next handshake, and the next replica that starts records it.
func (a *App) recordBoundHosts(ctx context.Context) {
	in := part[infra](a.parts)
	if !a.sub.ClientListener || in.db == nil {
		return
	}
	for _, rt := range a.eps {
		if !rt.cfg.Default {
			continue
		}
		changed, err := bastionmain.RecordBoundHosts(ctx, bastionmain.BoundHostsOptions{
			DB: in.db, Recorder: a.auditRecorder(), Actor: authz.ConfigurationActor(), Endpoint: rt.cfg.Name, Roots: rt.cfg.HostRoots,
		})
		switch {
		case err != nil:
			a.log.Warn("the host_roots of the default endpoint could not be compared with the recorded ones; a Bastion learns its binding at its next handshake",
				"endpoint", rt.cfg.Name, "error", err)
		case changed:
			a.log.Info("the host_roots of the default endpoint changed; every Bastion asks for the handshake within one feed poll", "endpoint", rt.cfg.Name)
		}
	}
}

// bastionWatch is the replica's watch of the signs of the Bastions (R-BAS-9350), built once: nil on a replica without a client listener
// or a database, which serves no Bastion, and a nil watch notes nothing.
func (a *App) bastionWatch() *bastionmain.Watch {
	a.bastionWatcherOnce.Do(func() {
		in := part[infra](a.parts)
		if !a.sub.ClientListener || in.db == nil {
			return
		}
		o := bastionmain.WatchOptions{
			Signs: bastionmain.NewSigns(in.db, a.auditRecorder()), OffSince: a.bastionSnapshot().OffSince, Limits: a.bastionSnapshot().Limits, Changed: a.bastionSnapshot().Changed, Log: a.log.With("component", "bastion"),
			Known: bastionmain.ReplicasKnown(in.db), InFlight: a.bastionInFlight(), Windows: kv.NewWindowStore(in.vk),
			Replicas: func(ctx context.Context) (out []cluster.ReplicaInfo, err error) {
				err = in.db.Read(ctx, func(tx q.DBTX) error {
					out, err = cluster.ListReplicas(ctx, tx, a.cfg.System)
					return err
				})
				return out, err
			},
		}
		if id := part[identityArea](a.parts); id.tokens != nil {
			o.Tokens = bastionmain.NewAuthenticator(id.tokens)
		}
		a.bastionWatcher = bastionmain.NewWatch(o)
	})
	return a.bastionWatcher
}

// bastionInFlight is the replica's set of the Bastions' forwards in flight, made once: the default endpoint tracks them, a hard disable
// cuts them (R-BAS-133) and the watch counts them.
func (a *App) bastionInFlight() *bastionmain.InFlight {
	a.bastionFlightsOnce.Do(func() { a.bastionFlights = bastionmain.NewInFlight() })
	return a.bastionFlights
}

// bastionSigns are the signs of the registrations (R-BAS-9350), nil without a database.
func (a *App) bastionSigns() v1.BastionSigns {
	if db := a.database(); db != nil {
		return bastionmain.NewSigns(db, a.auditRecorder())
	}
	return nil
}

// registerBastionSignGauge adds quader_bastion_sign_open to the gauges read from PostgreSQL on every replica with the main pool.
func (a *App) registerBastionSignGauge() {
	if db := a.database(); db != nil {
		a.tele.metrics.DBGauges().Add(bastionmain.NewSigns(db, a.auditRecorder()).GaugeSource())
	}
}

// bastionTokenPresented hands a Bastion token that an ordinary request presented as its credential to the watch (R-BAS-9350). It leaves
// out what a Bastion with a wrong address or route sends: a call below the interface's paths at an endpoint or a role that does not serve
// them, and a path no route claims. The credential of a check is judged by the check itself.
func (a *App) bastionTokenPresented(r *http.Request, raw string) {
	if rec, ok := bastionmain.RecognitionFrom(r.Context()); ok && rec.Route {
		return
	}
	if r.Pattern == "" || r.Pattern == httpserver.CatchAllPattern || bastionmain.InterfacePath(r.URL) {
		return
	}
	src := caller.SourceFrom(r.Context())
	req := bastionmain.AuthRequest{ClientAddr: src.ClientAddr, UserAgent: src.UserAgent}
	if throttle := a.bastionThrottle(bastionmain.ElsewhereScope); throttle != nil {
		req.Throttle = throttle(r)
	}
	a.bastionWatch().TokenElsewhere(bastionmain.Presented{Token: raw, Request: req, Route: r.Pattern, Method: r.Method})
}

// startEndpointAccess starts the component that tells the Bastions when a rollout narrowed whom the default endpoint answers
// (R-BAS-012): a replica with a client listener and a database that serves the default endpoint has one.
func (a *App) startEndpointAccess(ctx context.Context) error {
	in := part[infra](a.parts)
	if !a.sub.ClientListener || in.db == nil {
		return nil
	}
	for _, rt := range a.eps {
		if !rt.cfg.Default {
			continue
		}
		return a.startComponent(ctx, &endpointAccessComponent{log: a.log, record: bastionmain.NewEndpointAccessRecord(bastionmain.EndpointAccessOptions{
			DB: in.db, Recorder: a.auditRecorder(), Actor: authz.ConfigurationActor(), Endpoint: rt.cfg.Name,
			Access: bastionmain.EndpointAccessOf(rt.cfg, a.cfg.Auth.Clients.Basic.Enabled, a.cfg.OCI, part[authArea](a.parts).registry.KeyIDs()),
		})})
	}
	return nil
}

// endpointAccessBound is the longest the record of a stop may hold up the close phase: the other buffers are written after it.
const endpointAccessBound = 500 * time.Millisecond

// endpointAccessComponent records at the start and at the stop of a replica whom its default endpoint answers. Start runs before the
// client listener opens, so no answer of the new configuration is older than its entry; Flush runs when every client listener has
// returned and the database is still open (R-ARCH-024 step 6), so no answer of the old one is younger. Neither fails the start or the
// shutdown: without the record a Bastion keeps an answer for bastion.answers.period (bastion.md H-385).
type endpointAccessComponent struct {
	log    *slog.Logger
	record interface {
		Start(ctx context.Context) (changed bool, err error)
		Stop(ctx context.Context) (recorded bool, err error)
	}
}

var (
	_ Component = (*endpointAccessComponent)(nil)
	_ Flusher   = (*endpointAccessComponent)(nil)
)

func (c *endpointAccessComponent) Name() string { return "endpoint-access" }

func (c *endpointAccessComponent) Start(ctx context.Context) error {
	changed, err := c.record.Start(ctx)
	switch {
	case err != nil:
		c.log.Warn("whom the default endpoint answers could not be compared with the recorded values; if this start narrows it, a Bastion keeps its permission answers until they expire",
			"error", err)
	case changed:
		c.log.Info("whom the default endpoint answers changed; every Bastion learns a narrowing within one feed poll")
	}
	return nil
}

func (c *endpointAccessComponent) Flush(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, endpointAccessBound)
	defer cancel()
	done := make(chan struct{})
	go func() { // a write that ignores its context is left behind, so the bound holds
		defer close(done)
		recorded, err := c.record.Stop(ctx)
		switch {
		case err != nil:
			c.log.Warn("the stop of this replica could not be compared with whom the default endpoint answers now; if a rollout narrowed it, a Bastion keeps this replica's permission answers until they expire",
				"error", err)
		case recorded:
			c.log.Info("this replica answered more than the default endpoint does now; every Bastion asks again within one feed poll")
		}
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
	return nil
}

func (c *endpointAccessComponent) Stop(context.Context) error { return nil }

// bastionLinkUses counts the downloads through links a Bastion served from its cache for the links' publishers (R-BAS-139); nil
// without the links' service.
func (a *App) bastionLinkUses() interface{ NoteUse(id string) } {
	links := part[identityArea](a.parts).links
	if links == nil {
		return nil // a nil *filelinks.Service in the interface would be a counter that is not nil
	}
	return links
}

// bastionUsage is what the intake stores the usage and the state of a Bastion's batch with (R-LIM-045): the replica's usage buffer,
// the repositories by their qualified names, the rules of the registration's place from the snapshot, and the database for the
// replica's state.
func (a *App) bastionUsage() bastionmain.UsageOptions {
	in, dl := part[infra](a.parts), part[downloadLimitsArea](a.parts)
	o := bastionmain.UsageOptions{RuleFigures: a.bastionSnapshot().RuleFigures}
	if in.db != nil {
		o.Writer = in.db
	}
	if dl.usage != nil {
		o.Sink = dl.usage
	}
	if repos := part[repositoryArea](a.parts).reader; repos != nil {
		o.Repository = func(ctx context.Context, name qname.Repo) (int64, bool) {
			r, err := repos.ByName(ctx, name)
			if err != nil {
				return 0, false
			}
			id, err := strconv.ParseInt(r.ID, 10, 64)
			return id, err == nil
		}
	}
	return o
}

// bastionSubjectLimits names what a Bastion charges a signed-in caller against (R-BAS-096, Q-BAS-328, Q-LIM-302): the caller's subject
// of the download limits, derived from the principal as a request of the main installation derives it, and the rule the replica's
// index resolves for it at the registration's place, its administrator decided on the installed authorization index. It reads no
// database. nil on a replica without the download limits.
func (a *App) bastionSubjectLimits() func(context.Context, caller.Principal, string) *iface.SubjectLimits {
	dl := part[downloadLimitsArea](a.parts)
	if dl.index == nil {
		return nil
	}
	callerOf := a.bastionLimitsCaller()
	return func(ctx context.Context, p caller.Principal, bastionID string) *iface.SubjectLimits {
		if p.Anonymous {
			return nil
		}
		subj, ok := limits.SubjectOf(callerOf(ctx, p))
		if !ok {
			return nil
		}
		return bastionmain.SubjectLimits(dl.index.get(), subj, bastionID)
	}
}

// bastionHolds is what the Bastion check asks before it renews a signed-in caller's answers (bastion.md Q-BAS-554): whether the
// main installation's stage 7 would refuse the caller's next request to one of the repositories now, by its block (R-LIM-025) or
// a request figure, and the longest wait. It counts nothing (Engine.Holds). nil on a replica without the download limits.
func (a *App) bastionHolds() func(context.Context, caller.Principal, []qname.Repo) (time.Duration, bool) {
	dl := part[downloadLimitsArea](a.parts)
	if dl.engine == nil {
		return nil
	}
	callerOf := a.bastionLimitsCaller()
	return func(ctx context.Context, p caller.Principal, repos []qname.Repo) (time.Duration, bool) {
		caller := callerOf(ctx, p)
		var longest time.Duration
		held := false
		for _, repo := range repos {
			if wait, ok := dl.engine.Holds(ctx, caller, repo); ok {
				held, longest = true, max(longest, wait)
			}
		}
		return longest, held
	}
}

// bastionLimitsCaller derives the caller of the download limits from a principal the Bastion check authenticated, as a request of
// the main installation derives it: an administrator by the installed authorization index.
func (a *App) bastionLimitsCaller() func(context.Context, caller.Principal) limits.Caller {
	az := part[authzArea](a.parts)
	return func(ctx context.Context, p caller.Principal) limits.Caller {
		admin := false
		if az.engine != nil {
			idx := az.engine.Index()
			admin = idx != nil && idx.HoldsAdmin(edge.SubjectOf(caller.WithPrincipal(ctx, p)))
		}
		return httplimit.CallerOfPrincipal(ctx, p, admin)
	}
}

// bastionConfiguration answers a registration's configuration for the handshake and the catalogue routes (R-BAS-093, Q-BAS-320):
// from the replica's snapshot of the registrations, which reads a registration's revision and the rules of its place in one
// statement and follows every change within the bound of R-ARCH-018; a registration the snapshot does not hold yet (created within
// that bound) is read from the database, the snapshot's one statement again. A row whose configuration does not hold the Bastion's
// rules answers 500, never a guess. nil where the replica has no database.
func (a *App) bastionConfiguration() func(context.Context, bastionmain.Recognition) (iface.Configuration, error) {
	db := part[infra](a.parts).db
	if db == nil {
		return nil
	}
	snap := a.bastionSnapshot()
	return func(ctx context.Context, rec bastionmain.Recognition) (iface.Configuration, error) {
		c, ok, err := snap.Configuration(rec.BastionID)
		if !ok {
			c, ok, err = bastionmain.ReadConfiguration(ctx, db, rec.BastionID)
		}
		switch {
		case err != nil:
			return iface.Configuration{}, errs.Wrap(err, "bastion.configuration")
		case !ok:
			return iface.Configuration{}, errs.E(errs.NotFound, errs.CodeNotFound, "The Bastion registration does not exist.")
		}
		// The test's switches gui, docs and hideRepositories, when it set them (Options.BastionSwitches); the stored ones otherwise.
		c.Switches = a.bastionSwitches(rec.Bastion, c.Switches)
		display, err := a.bastionDisplay(ctx)
		if err != nil {
			return iface.Configuration{}, errs.Wrap(err, "bastion.configuration")
		}
		c.Display = display
		c.TokenAsPassword = a.cfg.Auth.Clients.Basic.Enabled
		return c, nil
	}
}

// bastionDisplay is the configuration's display (R-BAS-128): the installation's language (ui.default_locale, R-UI-001), which is
// configuration alone and reaches a Bastion with its next handshake after the rollout, at most a minute later; and the installation's
// default form of a time (R-UI-251) and its theme (R-UI-294), read from the replica's copy of the system state, which follows a change within the bound of R-ARCH-018. A replica
// without the store (a test without a database) names the factory form and the theme the configuration declares, else the factory
// theme. A change of one of these two reaches every Bastion as a settings entry of the feed (system.time_format_changed,
// system.theme_changed), which makes it handshake again.
func (a *App) bastionDisplay(ctx context.Context) (iface.Display, error) {
	locale := a.cfg.UI.InstallationLocale()
	sys := part[infra](a.parts).sys
	if sys == nil {
		theme := iface.FactoryTheme
		if declared := a.cfg.UI.DefaultTheme; declared != "" {
			theme = declared
		}
		return iface.Display{TimeFormat: iface.FactoryTimeFormat, Theme: theme, DefaultLocale: locale}, nil
	}
	st, err := sys.Get(ctx)
	if err != nil {
		return iface.Display{}, err
	}
	return iface.Display{TimeFormat: st.TimeFormat.TimeFormat, Theme: st.Theme.Theme, DefaultLocale: locale}, nil
}

// bastionSnapshot is the replica's snapshot of the Bastion registrations: the switches of the handover per blob (R-BAS-071),
// which the handshake reports, and the networks each Bastion connects from (R-BAS-017), which the recognition reads. Every role with
// a client listener builds it with the area of the signed links; elsewhere it is a nil snapshot, whose On says false and whose Egress
// names no network for every registration.
func (a *App) bastionSnapshot() *bastionmain.RegistrationSnapshot {
	return part[downloadLinksArea](a.parts).bastions
}

// bastionCheckStage is the authentication stage the check runs a caller's credential through (R-BAS-011, Q-BAS-66): the
// default endpoint's stage with its rules, recording nothing in the request log (Q-BAS-119), except that the check's own
// paths count as served whatever this process's role serves. The check hands a credential to the stage on a package path
// (/api/bastion-check) or, for a registry token, below the registry root (/v2/bastion-check, R-BAS-052), so that it is
// decided as the Bastion's forward of the caller's request is decided by a replica that serves the package families; on a
// replica of the role api, which serves the interface but not those families, the rule of Q-ARCH-302 would otherwise read
// the path as unknown, and the stage verifies a registry token only on a path below /v2/.
// Its refusal of a credential the installation does not know is marked with bastionmain.ErrCredentialUnknown (R-BAS-9350).
func (a *App) bastionCheckStage(rt *endpointRuntime) func(*http.Request) (caller.Principal, error) {
	rules := a.credentialRules(rt)
	rules.Served = nil // every family is served: the check's paths are no routes of this process
	stage := a.authStage().stage
	return withMinEpoch(func(r *http.Request) (caller.Principal, error) {
		unknown, asked := false, rules
		asked.Unknown = func(*http.Request) { unknown = true }
		res, err := stage.Authenticate(r, asked)
		if err != nil {
			if unknown {
				err = errors.Join(bastionmain.ErrCredentialUnknown, err)
			}
			return caller.Principal{}, err
		}
		return principalFromResult(res), nil
	})
}

// bastionBoundRepository is the dispatcher's reading of the binding of a request's host root, which the handshake names as the
// Bastion's bound repository and its format (R-BAS-057, Q-BAS-563): for /v2/ as its match reads it (dispatch.Dispatcher
// .RegistryBinding: a repository of the registry root's format or of one that declares BoundRegistry, R-EP-022), else for each
// format that declares bound paths as its bound path reads it (dispatch.Dispatcher.BoundRepository, R-EP-006). A binding to a
// repository of any other format is none, as the main installation serves nothing of it at the host's root. Nil on a replica
// without a format host.
func (a *App) bastionBoundRepository() func(*http.Request) (qname.Repo, string, bool, error) {
	disp := part[formatHostArea](a.parts).disp
	if disp == nil {
		return nil
	}
	return func(r *http.Request) (qname.Repo, string, bool, error) {
		repo, f, bound, err := disp.RegistryBinding(r)
		if err != nil || bound {
			return repo, formatID(f), bound, err
		}
		seen := map[formats.Format]bool{}
		for _, p := range disp.BoundPaths() {
			f := disp.BoundPathFormat(p)
			if f == nil || seen[f] {
				continue
			}
			seen[f] = true
			if repo, bound, err := disp.BoundRepository(r, f); err != nil || bound {
				return repo, formatID(f), bound, err
			}
		}
		return qname.Repo{}, "", false, nil
	}
}

// bastionFormats is the format table of the handshake (R-BAS-057), which the recognition judges a forward by as well (R-BAS-014).
func (a *App) bastionFormats() iface.HandshakeFormats {
	a.bastionFmtOnce.Do(func() { a.bastionFmt = v1.BastionFormatTable(formats.List()) })
	return a.bastionFmt
}

// handshakeFormats is the table as the handshake names it: on an endpoint that admits no request without a credential without the
// constant routes, which that endpoint answers 401 itself (Q-REPO-724), so that a Bastion answers them no wider (Q-BAS-151980).
func handshakeFormats(table iface.HandshakeFormats, anonymous bool) iface.HandshakeFormats {
	if anonymous {
		return table
	}
	out := slices.Clone(table)
	for i := range out {
		out[i].ConstantRoutes = []iface.ConstantRoute{}
	}
	return out
}

// bastionBinding is the binding of the host a forward reached, by the reading the handshake names it with (R-BAS-014); none on a replica
// without a format host. The dispatcher is read per request: the endpoints' chains are built before the format host's area.
func (a *App) bastionBinding(r *http.Request) (forwardable.Binding, error) {
	bound := a.bastionBoundRepository()
	if bound == nil {
		return forwardable.Binding{}, nil
	}
	repo, format, ok, err := bound(r)
	if err != nil || !ok {
		return forwardable.Binding{}, err
	}
	return forwardable.Bind(repo.String(), format, a.bastionFormats()), nil
}

// formatID is the ID of a format, "" for none.
func formatID(f formats.Format) string {
	if f == nil {
		return ""
	}
	return string(f.Descriptor().ID)
}

// <<< package 2

// contactSignals is the signal path of the contact recorder: none on a replica without one (no typed nil).
func contactSignals(s *cluster.Signals) bastionmain.Signaler {
	if s == nil {
		return nil
	}
	return s
}
