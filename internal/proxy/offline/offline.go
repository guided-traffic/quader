// Package offline is the global offline mode of remote repositories (repositories-and-proxy.md R-REPO-031): the configuration key
// proxy.global_offline and the runtime switch of the table proxy_offline_switch, which an administrator turns on and off through
// /api/v1/system/proxy-offline. Either one on stops every remote repository's upstream traffic, as its own offline mode does
// (R-REPO-030); the configuration's key cannot be switched off at run time.
//
// The [Switch] is the one door to the table and the replica's view of it: the remote engine, the mirror passes and the upstream test
// ask [Switch.On] per request, which reads memory. A change commits with a note in the change area upstream_state, so every replica
// reads the row again within the propagation bound of R-ARCH-018 (2 s), through PostgreSQL's change log when Valkey is stopped; a
// replica also reads it once a minute in case a note is lost.
//
// The moment a replica puts the switch in force is its epoch: [Switch.Cut] ends then, and with it every upstream exchange the remote
// engine runs under it, so a fetch already sent stores nothing that arrives afterwards (Q-REPO-606). Read-only maintenance with cache
// filling switched off ends the same epoch through [Switch.Hold] (R-OPS-024, Q-OPS-495).
package offline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/panics"
)

// Reload is the safety period of the replica's copy: a lost note is read again after it.
const Reload = time.Minute

// MaxReasonRunes bounds the reason an administrator gives (Q-REPO-577).
const MaxReasonRunes = 500

// CacheName is the registered name under which the copy follows the change area upstream_state.
const CacheName = "proxy_offline_switch"

// payloadVersion is the payload version of the change area upstream_state; payloadKey marks a note of the switch, which the remote
// engine's state cache, the other reader of the area, leaves alone ([IsSwitchChange]).
const (
	payloadVersion = 1
	payloadKey     = "offline"
)

// IsSwitchChange reports whether a payload of the change area upstream_state is a note of the switch rather than of one repository's
// upstream state.
func IsSwitchChange(payload json.RawMessage) bool {
	var p map[string]json.RawMessage
	if json.Unmarshal(payload, &p) != nil {
		return false
	}
	_, ok := p[payloadKey]
	return ok
}

// DB is the database the switch uses: transactions with the change-log and audit hooks, and reads with the retry of R-ARCH-019.
// *postgres.DB implements it.
type DB interface {
	meta.Runner
	Read(ctx context.Context, fn func(q.DBTX) error) error
}

// Notifier attaches a change of a change area to the writing transaction (R-ARCH-018). *cluster.Changes implements it.
type Notifier interface {
	Notify(tx meta.Tx, area string, version int, payload any) error
}

// Options configure [New].
type Options struct {
	DB      DB
	Changes Notifier
	Audit   audit.Recorder
	// Caches registers the copy on the change area upstream_state; nil reads the row only at the safety period.
	Caches *cache.Registry
	// Configured is proxy.global_offline: on, every remote repository is offline whatever the runtime switch says.
	Configured bool
	Log        *slog.Logger
}

// State is the runtime switch as stored.
type State struct {
	Enabled  bool
	Reason   string
	Revision int64
	// ChangedAt and ChangedBy are the last change; ChangedBy is "<kind>:<name>" of the principal, empty for the journal's replay and
	// for a principal that no longer exists.
	ChangedAt time.Time
	ChangedBy string
}

// ErrSwitchedOn is the cause with which [Switch.Cut] ends: the global offline mode took hold on this replica.
var ErrSwitchedOn = errors.New("the global offline switch turned on")

// ErrHeld is the cause with which [Switch.Cut] ends when a hold took hold while the switch is off: read-only maintenance with cache
// filling switched off (R-OPS-024, Q-OPS-495).
var ErrHeld = errors.New("read-only maintenance without cache filling took hold")

// Switch is the store of the runtime switch and the replica's copy of it.
type Switch struct {
	o    Options
	on   atomic.Bool
	kick chan struct{}

	// emu orders a change of on or held with the epoch: Cut never hands out a live epoch while the switch or a hold is in force.
	emu sync.Mutex
	// held is a hold of the epoch by another mode in which every remote serves only what it caches ([Switch.Hold]).
	held     bool
	epoch    context.Context
	endEpoch context.CancelCauseFunc

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New builds the switch; [Switch.Start] reads the row for the first time.
func New(o Options) *Switch {
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	s := &Switch{o: o, kick: make(chan struct{}, 1)}
	s.epoch, s.endEpoch = context.WithCancelCause(context.Background())
	s.settle() // the configuration's key holds for the replica's life: no epoch of it is ever live
	if o.Caches != nil {
		cache.Register(o.Caches, CacheName, cache.Options[struct{}, struct{}]{
			MaxEntries: 1, SafetyTTL: Reload, Areas: []string{cluster.AreaUpstreamState},
			OnChange: func(_ *cache.Cache[struct{}, struct{}], _ string, _ int, payload json.RawMessage) {
				if IsSwitchChange(payload) {
					s.Reload()
				}
			},
			OnFlush: func(string) { s.Reload() },
		})
	}
	return s
}

// On reports whether every remote repository is offline now: the configuration's key or the runtime switch. It reads memory. A nil
// switch is off.
func (s *Switch) On() bool {
	return s != nil && (s.o.Configured || s.on.Load())
}

// Cut is the epoch of the mode as this replica holds it: a context that ends, with the cause [ErrSwitchedOn] (or [ErrHeld]), at the
// moment the switch or a hold next takes hold here, and that has ended already while either is in force. An upstream exchange that
// runs under it ends at that moment, and a fill that sees it ended stores nothing (Q-REPO-606, Q-OPS-495). A nil switch's never ends.
func (s *Switch) Cut() context.Context {
	if s == nil {
		return context.Background()
	}
	s.emu.Lock()
	defer s.emu.Unlock()
	return s.epoch
}

// Hold puts a hold of the epoch in force on this replica, or releases it: read-only maintenance with cache filling switched off, in
// which every remote serves only what it caches as in the global offline mode (R-OPS-024). Holding ends the epoch as switching on
// does; releasing begins a new one unless the switch is in force (Q-OPS-495). It reports whether the hold changed. A nil switch has
// no epoch to hold.
func (s *Switch) Hold(on bool) bool {
	if s == nil {
		return false
	}
	s.emu.Lock()
	defer s.emu.Unlock()
	changed := s.held != on
	s.held = on
	s.settle()
	return changed
}

// settle ends the epoch while the switch or a hold is in force and begins a new one when neither is. It runs under emu.
func (s *Switch) settle() {
	in := s.o.Configured || s.on.Load() || s.held
	switch {
	case in && s.epoch.Err() == nil:
		cause := ErrSwitchedOn
		if !s.o.Configured && !s.on.Load() {
			cause = ErrHeld
		}
		s.endEpoch(cause)
	case !in && s.epoch.Err() != nil:
		s.epoch, s.endEpoch = context.WithCancelCause(context.Background())
	}
}

// Configured reports proxy.global_offline of this replica's configuration.
func (s *Switch) Configured() bool { return s != nil && s.o.Configured }

// Runtime reports the runtime switch as this replica holds it.
func (s *Switch) Runtime() bool { return s != nil && s.on.Load() }

// Reload asks the loop to read the row now.
func (s *Switch) Reload() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// Name implements the composition root's Component.
func (s *Switch) Name() string { return "proxy-offline-switch" }

// Start reads the row once and runs the loop. A first read that fails fails the start: a replica that does not know whether an
// administrator stopped all upstream traffic must not send any.
func (s *Switch) Start(ctx context.Context) error {
	if err := s.load(ctx); err != nil {
		return fmt.Errorf("proxy offline switch: the first read failed: %w", err)
	}
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.cancel = cancel
	s.wg.Add(1)
	panics.Go(s.o.Log, "the global offline switch's reload loop", func() {
		defer s.wg.Done()
		t := time.NewTicker(Reload)
		defer t.Stop()
		for {
			select {
			case <-lctx.Done():
				return
			case <-t.C:
			case <-s.kick:
			}
			if err := s.load(lctx); err != nil && lctx.Err() == nil {
				s.o.Log.Warn("the global offline switch was not read; the replica keeps its last state", "on", s.on.Load(), "error", err)
			}
		}
	}, nil)
	return nil
}

// Stop ends the loop.
func (s *Switch) Stop(context.Context) error {
	if s.cancel != nil {
		s.cancel()
	}
	s.wg.Wait()
	return nil
}

// load reads the row into the copy.
func (s *Switch) load(ctx context.Context) error {
	lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	st, err := s.Read(lctx)
	if err != nil {
		return err
	}
	s.apply(st.Enabled)
	return nil
}

// apply puts the runtime switch in force on this replica and logs a transition. Turning on ends the epoch, and with it the exchanges
// that run under it; turning off begins a new one, unless the configuration's key or a hold is in force.
func (s *Switch) apply(enabled bool) {
	s.emu.Lock()
	changed := s.on.Swap(enabled) != enabled
	s.settle()
	s.emu.Unlock()
	if !changed {
		return
	}
	if enabled {
		s.o.Log.Warn("the global offline switch is on: no remote repository contacts its upstream")
		return
	}
	s.o.Log.Info("the global offline switch is off", "configured", s.o.Configured)
}

// Read returns the row from PostgreSQL, never from the copy: the management API answers a read that shows a write of another
// replica at once (R-API-052).
func (s *Switch) Read(ctx context.Context) (State, error) {
	var st State
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		r, err := q.New(db).ProxyOfflineSwitch(ctx)
		if err != nil {
			return err
		}
		st = State{Enabled: r.Enabled, Reason: r.Reason, Revision: r.Revision, ChangedAt: r.UpdatedAt.Time.UTC(), ChangedBy: r.UpdatedByName}
		return nil
	})
	if err != nil {
		return State{}, fmt.Errorf("reading the global offline switch: %w", err)
	}
	return st, nil
}

// Input is a change of the runtime switch.
type Input struct {
	Enabled bool
	Reason  string
	// Revision is the revision the change was prepared against: errs.AnyRevision for If-Match: *.
	Revision int64
}

// Check validates a change before any read: the reason's length, and that the configuration's key is not switched off at run time
// (409 offline_by_configuration).
func (s *Switch) Check(in Input) error {
	if n := utf8.RuneCountInString(strings.TrimSpace(in.Reason)); n > MaxReasonRunes {
		return errs.E(errs.Invalid, errs.CodeValidation, "The request is invalid.", errs.WithFields(errs.AtMost("/reason", MaxReasonRunes, errs.UnitCharacters)))
	}
	if !in.Enabled && s.o.Configured {
		return errs.E(errs.Conflict, errs.CodeOfflineByConfiguration,
			"proxy.global_offline is on in the configuration; the runtime switch cannot lift it. Remove the key from the configuration first.")
	}
	return nil
}

// Entry is the journal entry of proxy.global_offline_changed that switched the mode on; the replay switches it on again (Q-REPO-578).
type Entry struct {
	Enabled bool   `json:"enabled"`
	Reason  string `json:"reason"`
}

// Set stores a change under its revision, writes proxy.global_offline_changed and notes the change in one transaction (a stale
// revision is errs.Stale, the 412 of If-Match). A change that changes nothing writes nothing and keeps the revision. The replica that
// writes puts the change in force at once; the others follow the note. It returns the row as stored.
func (s *Switch) Set(ctx context.Context, actor audit.Actor, source audit.Source, in Input) (State, error) {
	if err := s.Check(in); err != nil {
		return State{}, err
	}
	reason := strings.TrimSpace(in.Reason)
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		cur, err := postgres.TakeRows(ctx, postgres.ChangeWait(postgres.WaitedForOfflineSwitch, "The global offline switch is being changed"), func() (q.ProxyOfflineSwitchForUpdateRow, error) {
			return qs.ProxyOfflineSwitchForUpdate(ctx)
		})
		if err != nil {
			return err
		}
		rev := in.Revision
		if rev == errs.AnyRevision {
			rev = cur.Revision
		}
		if rev != cur.Revision {
			return errs.Stale("The global offline switch", cur.Revision)
		}
		if cur.Enabled == in.Enabled && cur.Reason == reason {
			return nil
		}
		n, err := qs.UpdateProxyOfflineSwitch(ctx, q.UpdateProxyOfflineSwitchParams{Enabled: in.Enabled, Reason: reason, Actor: actor.ID, Revision: rev})
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.Stale("The global offline switch", cur.Revision)
		}
		if s.o.Changes != nil {
			if err := s.o.Changes.Notify(tx, cluster.AreaUpstreamState, payloadVersion, map[string]bool{payloadKey: in.Enabled}); err != nil {
				return err
			}
		}
		ev := audit.Event{
			Type: audit.EventProxyGlobalOfflineChanged, Outcome: audit.Success, Actor: actor, Source: source,
			Subject: audit.Subject{Kind: "system", Name: "proxy_offline"},
			Details: marshal(map[string]any{"from": cur.Enabled, "to": in.Enabled, "reason": reason}),
		}
		if !cur.Enabled && in.Enabled {
			ev.Journal = marshal(Entry{Enabled: true, Reason: reason}) // switching on narrows; switching off widens (Q-REPO-578)
		}
		return s.o.Audit.RecordTx(ctx, tx, ev)
	})
	if err != nil {
		return State{}, err
	}
	s.apply(in.Enabled)
	return s.Read(ctx)
}

var errForeignTx = errors.New("offline: not a PostgreSQL transaction")

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

func marshal(v any) json.RawMessage {
	b, _ := json.Marshal(v) // maps and structs of strings and booleans always marshal
	return b
}

// The replay of a switch turned on (Q-REPO-578): a restore to t brings the row back as it was at t, and the replay switches the mode
// on again when it was switched on after t, so a restore never ends a stop of all upstream traffic unnoticed. Switching off is not
// journaled. It writes no audit event (Q-AUTHZ-232); every replica follows the note.
func init() {
	journal.Register(journal.Handler{Domain: "proxy", Events: []string{audit.EventProxyGlobalOfflineChanged}, Apply: replaySwitchOn})
}

func replaySwitchOn(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	var e Entry
	if !o.Into(&e) || !e.Enabled || utf8.RuneCountInString(e.Reason) > MaxReasonRunes {
		return o.Malformed("is not an entry that switched the global offline mode on"), nil
	}
	qs, err := queries(tx)
	if err != nil {
		return journal.Result{}, err
	}
	n, err := qs.EnableProxyOfflineSwitch(ctx, e.Reason)
	if err != nil {
		return journal.Result{}, err
	}
	if n == 0 {
		return o.Result(journal.AlreadyInEffect, "proxyOffline.enabled"), nil
	}
	if err := env.Notify(tx, cluster.AreaUpstreamState, payloadVersion, map[string]bool{payloadKey: true}); err != nil {
		return journal.Result{}, err
	}
	return o.Result(journal.Applied, "proxyOffline.enabled"), nil
}
