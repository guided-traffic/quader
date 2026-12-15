package sysstate

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/panics"
)

// MaintenanceReload is the maintenance follower's safety period, the store copy's default: a lost note is read again after it.
const MaintenanceReload = 30 * time.Second

// StateReader reads the settings from PostgreSQL; [*Store] implements it.
type StateReader interface {
	Read(ctx context.Context) (State, error)
}

// MaintenanceFollowerOptions configure [NewMaintenanceFollower].
type MaintenanceFollowerOptions struct {
	Store StateReader
	// Hold is told whether read-only maintenance with cache filling switched off is in force, after every read; it reports whether
	// that changed on the replica. The global offline switch's Hold, which ends the epoch of the upstream fetches running
	// (Q-OPS-495).
	Hold func(on bool) bool
	// Caches is the replica's cache registry: a note of the kind system_state in the area cache, and a flush of the area, read the
	// settings again. A nil registry reads them only at the safety period.
	Caches *cache.Registry
	Log    *slog.Logger
}

// MaintenanceFollower puts the remotes' share of read-only maintenance in force on the replica the moment the poll delivers it: it
// reads the settings at start, on every note of their kind and at its safety period, and holds the epoch of the upstream fetches
// while the mode is read-only with cache filling switched off (R-OPS-024, Q-OPS-495). It reads PostgreSQL, not the store's copy: the
// note flushes that copy in the same poll, in an order the follower does not know.
type MaintenanceFollower struct {
	o    MaintenanceFollowerOptions
	kick chan struct{}

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewMaintenanceFollower builds the follower and registers its cache on o.Caches.
func NewMaintenanceFollower(o MaintenanceFollowerOptions) *MaintenanceFollower {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	f := &MaintenanceFollower{o: o, kick: make(chan struct{}, 1)}
	if o.Caches != nil {
		cache.Register(o.Caches, "maintenance_follower", cache.Options[struct{}, struct{}]{
			MaxEntries: 1, SafetyTTL: MaintenanceReload, Areas: []string{cluster.AreaCache},
			OnChange: func(_ *cache.Cache[struct{}, struct{}], _ string, _ int, payload json.RawMessage) {
				var p struct {
					Kind string `json:"kind"`
				}
				// The area carries the notes of other caches too; a payload the follower cannot read is read as its own, because reading
				// the settings once more is always safe.
				if err := json.Unmarshal(payload, &p); err != nil || p.Kind == ChangeKind || p.Kind == "" {
					f.Reload()
				}
			},
			OnFlush: func(string) { f.Reload() },
		})
	}
	return f
}

// Reload asks the loop to read the settings now.
func (f *MaintenanceFollower) Reload() {
	select {
	case f.kick <- struct{}{}:
	default:
	}
}

// Name implements the composition root's Component.
func (f *MaintenanceFollower) Name() string { return "maintenance-follower" }

// Start reads the settings once and runs the loop. A first read that fails does not stop the replica: the requests themselves ask
// the mode, so a remote serves only what it caches from the first request on; the loop reads again at its safety period.
func (f *MaintenanceFollower) Start(ctx context.Context) error {
	f.Load(ctx)
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	f.cancel = cancel
	f.wg.Add(1)
	panics.Go(f.o.Log, "the maintenance follower's reload loop", func() {
		defer f.wg.Done()
		t := time.NewTicker(MaintenanceReload)
		defer t.Stop()
		for {
			select {
			case <-lctx.Done():
				return
			case <-t.C:
			case <-f.kick:
			}
			f.Load(lctx)
		}
	}, nil)
	return nil
}

// Stop ends the loop.
func (f *MaintenanceFollower) Stop(context.Context) error {
	if f.cancel != nil {
		f.cancel()
	}
	f.wg.Wait()
	return nil
}

// Load reads the settings and holds the epoch while the mode is read-only with cache filling switched off. Each change is logged
// once, so an operator sees on every replica when the running fetches were cut. A failed read keeps what is in force.
func (f *MaintenanceFollower) Load(ctx context.Context) {
	lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	st, err := f.o.Store.Read(lctx)
	if err != nil {
		if ctx.Err() == nil {
			f.o.Log.Warn("the maintenance mode was not read; the replica keeps its last state", "error", err)
		}
		return
	}
	m := st.Maintenance
	on := m.ReadOnly() && !m.CacheFill
	if !f.o.Hold(on) {
		return
	}
	if on {
		f.o.Log.Warn("read-only maintenance without cache filling is in force: the upstream fetches running were cut")
		return
	}
	f.o.Log.Info("remote repositories fetch from their upstreams again", "mode", m.Mode, "cache_fill", m.CacheFill)
}
