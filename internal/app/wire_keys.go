package app

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/offline"
	"github.com/guided-traffic/quader/internal/releasecheck"
	"github.com/guided-traffic/quader/internal/secrets"
	"github.com/guided-traffic/quader/internal/sysstate"
)

// wireKeys loads the key ring and builds the outbound factory (R-ARCH-024 step
// 5, which runs first because it is a configuration check and cheap). A missing
// or malformed key ring stops the process (R-ARCH-021). The outbound factory
// reports a configuration error through Err; it holds the first readiness back
// instead of stopping the process.
func (a *App) wireKeys(context.Context) (keysArea, error) {
	cfg := a.cfg
	ring, err := secrets.Load(cfg.Secrets)
	if err != nil {
		return keysArea{}, err
	}
	paging, err := listPaging(cfg.API, ring)
	if err != nil {
		return keysArea{}, err
	}
	readSets, err := ring.Derive(formathost.ReadSetKeyInfo, formathost.ReadSetKeySize)
	if err != nil {
		return keysArea{}, err
	}
	opts := []outbound.Option{
		outbound.WithTracer(a.tele.tracer), outbound.WithMetrics(outbound.NewMetrics(a.tele.metrics)),
		outbound.WithUpstreamLog(a.log), outbound.WithVersion(a.versionString()),
		outbound.WithLogger(a.log), outbound.WithTLSMetrics(a.tele.tls), outbound.WithHopMark(&a.hop),
	}
	if len(a.o.DialOverride) > 0 {
		opts = append(opts, outbound.WithDialOverride(a.o.DialOverride))
	}
	out := outbound.New(cfg.Proxy.Outbound, opts...)
	a.health.AddReadiness("outbound", func(context.Context) error { return out.Err() }, true)
	return keysArea{ring: ring, paging: paging, readSets: readSets, out: out}, nil
}

// listPaging is the paging of every list of this replica, its cursors sealed with keys of the ring (R-API-010).
func listPaging(cfg config.API, ring *secrets.KeyRing) (edge.Paging, error) {
	seal, err := ring.Derive(edge.CursorSealInfo, edge.CursorKeySize)
	if err != nil {
		return edge.Paging{}, err
	}
	nonce, err := ring.Derive(edge.CursorNonceInfo, edge.CursorKeySize)
	if err != nil {
		return edge.Paging{}, err
	}
	return edge.NewPaging(cfg, seal, nonce)
}

// wireInfra bundles the results of the infrastructure steps into the one value
// the domain steps take. A member that is nil stops the start-up naming it.
func (a *App) wireInfra(ctx context.Context, keys keysArea, pg postgresArea, au auditArea, bl blobArea, co coordArea) (infra, error) {
	in := infra{
		db: pg.db, facts: pg.facts, changes: co.changes, caches: co.caches, signals: co.signals, queue: co.queue,
		blobs: bl.store, vk: co.vk, ring: keys.ring, readSets: keys.readSets, out: keys.out, rec: au.rec,
	}
	if err := requireInputs(AreaInfra,
		given("database", in.db), given("change log", in.changes), given("cache registry", in.caches), given("signals", in.signals),
		given("job queue", in.queue), given("blob store", in.blobs), given("valkey client", in.vk), given("key ring", in.ring), given("read set keys", in.readSets),
		given("outbound factory", in.out), given("audit recorder", in.rec)); err != nil {
		return infra{}, err
	}
	listenStorageKeys(bl, co)
	in.sys = sysstate.New(sysstate.Options{
		DB: in.db, Notifier: in.changes, Recorder: in.rec, Cache: in.caches, Fresh: in.changes, Bound: a.cfg.Auth.RevocationBound,
		LogOverrideMax: a.cfg.Log.OverrideMaxDuration, DeclaredTheme: a.cfg.UI.DefaultTheme,
		DeclaredReleaseCheck: a.cfg.System.ReleaseCheck, WakeReleaseCheck: releasecheck.Wake,
	})
	// The global offline switch is read before any area that contacts an upstream is built: a replica that cannot read it does not
	// start (R-REPO-031).
	in.offline = offline.New(offline.Options{
		DB: in.db, Changes: in.changes, Audit: in.rec, Caches: in.caches, Configured: a.cfg.Proxy.GlobalOffline,
		Log: a.log.With("component", "proxy"),
	})
	if err := a.startComponent(ctx, in.offline); err != nil {
		return infra{}, err
	}
	// Read-only maintenance with cache filling switched off ends the same epoch as the switch: the fetches running are cut the moment
	// the poll delivers the mode (R-OPS-024, Q-OPS-495).
	if err := a.startComponent(ctx, sysstate.NewMaintenanceFollower(sysstate.MaintenanceFollowerOptions{
		Store: in.sys, Hold: in.offline.Hold, Caches: in.caches, Log: a.log.With("component", "proxy"),
	})); err != nil {
		return infra{}, err
	}
	// The contact address for the registries that ask for one: the request path reads the follower's copy and never the database
	// (R-REPO-11280).
	in.contact = sysstate.NewUpstreamContactFollower(sysstate.UpstreamContactFollowerOptions{
		Store: in.sys, Caches: in.caches, Log: a.log.With("component", "proxy"),
	})
	if err := a.startComponent(ctx, in.contact); err != nil {
		return infra{}, err
	}
	// A worker runs as many jobs of each long queue as the instance administrator chose, and follows a change without a restart
	// (R-ARCH-016, Q-ARCH-1485).
	if co.worker != nil {
		if err := a.startComponent(ctx, sysstate.NewWorkerSlotsFollower(sysstate.WorkerSlotsFollowerOptions{
			Store: in.sys, Applier: co.worker, Caches: in.caches, Log: a.log.With("component", "jobs"),
		})); err != nil {
			return infra{}, err
		}
		a.wireReleaseCheck(ctx, in)
	}
	// The exported accessors of the replica (Blobs, Queue, Caches, Changes, Signals)
	// and the scheduler's read-only check read these; wireInfra is their only writer.
	a.mu.Lock()
	a.signals, a.changes, a.caches, a.queue, a.blobs, a.sys = co.signals, co.changes, co.caches, co.queue, bl.store, in.sys
	a.mu.Unlock()
	return in, nil
}

// readOnlyMode reports whether the installation is in read-only maintenance mode (R-OPS-024), and whether the replica knows it yet,
// for the scheduler. The store is built by wireInfra, after the worker; the answer is read when it is asked. The scheduler asks on
// the lease manager's goroutine from its first tick, while the wiring still writes a.parts, so the store is read under the
// replica's lock, never from a.parts. Before wireInfra hands the store over the mode is not known, and the scheduler holds its
// mutating tasks back. An error reading the mode is no reason to skip a task.
func (a *App) readOnlyMode(ctx context.Context) (readOnly, known bool) {
	a.mu.Lock()
	sys := a.sys
	a.mu.Unlock()
	if sys == nil {
		return false, false
	}
	m, err := sys.Maintenance(ctx)
	return err == nil && m.ReadOnly(), true
}

// globalOffline is the global offline mode as the mirror passes and the upstream test ask it: the configuration's key or the runtime
// switch (R-REPO-031). A replica built without the switch (a unit test's infra) has the configuration's key alone.
func (a *App) globalOffline(in infra) func() bool {
	if in.offline == nil {
		return func() bool { return a.cfg.Proxy.GlobalOffline }
	}
	return in.offline.On
}

// offlineCut is proxy.Options.OfflineCut: the epoch of the runtime switch on this replica, which ends the upstream exchanges running
// when the switch takes hold (Q-REPO-606), or when read-only maintenance with cache filling switched off does, the condition of
// offlineForMaintenance (Q-OPS-495). A replica built without the switch has none; its configuration's key never changes.
func (a *App) offlineCut(in infra) func() context.Context {
	if in.offline == nil {
		return nil
	}
	return in.offline.Cut
}

// offlineForMaintenance is proxy.Options.GlobalOffline: the global offline mode (globalOffline), or read-only maintenance mode with
// cache filling switched off (R-OPS-024: "remote repositories serve only what they already cache, as in global offline mode").
func (a *App) offlineForMaintenance(in infra) func() bool {
	global, sys := a.globalOffline(in), in.sys
	return func() bool {
		if global() {
			return true
		}
		if sys == nil {
			return false
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		m, err := sys.Maintenance(ctx)
		return err == nil && m.ReadOnly() && !m.CacheFill
	}
}
