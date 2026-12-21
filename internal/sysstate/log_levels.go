package sysstate

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
)

// The temporary log-level override (R-OPS-012, Q-OPS-482): stored under the system_state key log_level_override, noted in the change
// area cache with the kind log_levels in the transaction that writes it, and put in force by every replica's [LogLevelFollower],
// which reads the key again on that note, on a flush of the area and at its safety period, and reverts it locally at its expiry.

// KeyLogLevelOverride is the system_state key of the override; LogLevelsKind the payload kind of its change in the area cache.
const (
	KeyLogLevelOverride = "log_level_override"
	LogLevelsKind       = "log_levels"
)

// LogLevelReload is the follower's safety period: a lost note is read again after it.
const LogLevelReload = time.Minute

// LogLevelOverride is the stored override: the level of each named component until ExpiresAt, and who set it when.
type LogLevelOverride struct {
	Levels    map[string]string `json:"levels"`
	ExpiresAt time.Time         `json:"expiresAt"`
	SetAt     time.Time         `json:"setAt"`
	SetBy     string            `json:"setBy,omitempty"`
}

// LogLevelInput is the request of [Store.SetLogLevelOverride]: the levels and the duration in Go's form ("15m", "1h30m").
type LogLevelInput struct {
	Levels   map[string]string
	Duration string
}

// LogLevelOverride returns the stored override from PostgreSQL (R-API-052), and false when none is stored or its expiry has passed.
func (s *Store) LogLevelOverride(ctx context.Context) (LogLevelOverride, bool, error) {
	var o LogLevelOverride
	var found bool
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		o, found, err = readLogLevels(ctx, q.New(db))
		return err
	})
	if err != nil {
		return LogLevelOverride{}, false, fmt.Errorf("reading the log-level override: %w", err)
	}
	return o, found && o.ExpiresAt.After(s.o.Now()), nil
}

func readLogLevels(ctx context.Context, qs *q.Queries) (LogLevelOverride, bool, error) {
	var o LogLevelOverride
	rows, err := qs.SystemStateRead(ctx, KeyLogLevelOverride)
	if err != nil || len(rows) != 1 {
		return o, false, err
	}
	if err := json.Unmarshal([]byte(rows[0]), &o); err != nil {
		return o, false, fmt.Errorf("system_state %s is not a log-level override: %w", KeyLogLevelOverride, err)
	}
	return o, true, nil
}

// SetLogLevelOverride validates and stores an override that replaces the active one, writes system.log_levels_changed and notes
// the change in one transaction. The expiry is the database's clock plus the duration, so every replica reverts it at the same
// instant whatever its own clock says of the start.
func (s *Store) SetLogLevelOverride(ctx context.Context, c Caller, in LogLevelInput) (LogLevelOverride, error) {
	d, err := time.ParseDuration(strings.TrimSpace(in.Duration))
	if err != nil {
		return LogLevelOverride{}, fieldErrors([]errs.FieldError{
			errs.InvalidValue("/duration", errs.ReasonDuration, `The duration is written like "15m" or "1h30m".`),
		})
	}
	if err := overrideFaults(in.Levels, d, s.o.LogOverrideMax); err != nil {
		return LogLevelOverride{}, err
	}
	var out LogLevelOverride
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		now, err := dbNow(ctx, tx)
		if err != nil {
			return err
		}
		out = LogLevelOverride{Levels: copyLevels(in.Levels), ExpiresAt: now.Add(d), SetAt: now, SetBy: c.Actor.Name}
		if err := write(ctx, qs, KeyLogLevelOverride, out, c.Actor.ID); err != nil {
			return err
		}
		if err := s.o.Notifier.Notify(tx, cluster.AreaCache, ChangeVersion, map[string]string{"kind": LogLevelsKind}); err != nil {
			return err
		}
		return s.o.Recorder.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventLogLevelsChanged, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
			Subject: audit.Subject{Kind: "system", Name: "log_levels"},
			Details: mustJSON(map[string]any{"levels": out.Levels, "expires_at": out.ExpiresAt.Format(time.RFC3339Nano)}),
		})
	})
	if err != nil {
		return LogLevelOverride{}, err
	}
	return out, nil
}

// ClearLogLevelOverride removes the stored override, writes system.log_levels_changed and notes the change in one transaction. An
// override that is not in force (none stored, or past its expiry) is removed without an event; the answer is the same.
func (s *Store) ClearLogLevelOverride(ctx context.Context, c Caller) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		cur, found, err := readLogLevels(ctx, qs)
		if err != nil || !found {
			return err
		}
		if _, err := qs.SystemStateDelete(ctx, KeyLogLevelOverride); err != nil {
			return err
		}
		if err := s.o.Notifier.Notify(tx, cluster.AreaCache, ChangeVersion, map[string]string{"kind": LogLevelsKind}); err != nil {
			return err
		}
		now, err := dbNow(ctx, tx)
		if err != nil || !cur.ExpiresAt.After(now) {
			return err
		}
		return s.o.Recorder.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventLogLevelsChanged, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
			Subject: audit.Subject{Kind: "system", Name: "log_levels"},
			Details: mustJSON(map[string]any{"levels": map[string]string{}, "expires_at": nil}),
		})
	})
}

// overrideFaults turns the faults of observability.ValidateOverride into the field errors of a 400, each at its pointer.
func overrideFaults(levels map[string]string, d, max time.Duration) error {
	faults := observability.ValidateOverride(levels, d, max)
	fields := make([]errs.FieldError, 0, len(faults))
	for _, f := range faults {
		switch {
		case f.Component != "":
			at := "/levels/" + pointerToken(f.Component)
			if !observability.RegisteredComponent(f.Component) {
				fields = append(fields, errs.FieldError{Pointer: at, Code: "unknown_component", Detail: f.Detail})
				continue
			}
			fields = append(fields, errs.NotOneOf(at, observability.Levels()...).Saying(f.Detail))
		case len(levels) == 0:
			fields = append(fields, errs.Required("/levels", f.Detail))
			levels = map[string]string{"": ""} // the duration's fault below is told from this one
		default:
			fields = append(fields, errs.Between("/duration", int64(time.Minute/time.Second), int64(max/time.Second), errs.UnitSeconds).Saying(f.Detail))
		}
	}
	return fieldErrors(fields)
}

// pointerToken escapes a member name for a JSON pointer (RFC 6901).
func pointerToken(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}

func copyLevels(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// dbNow is the transaction's time on the database's clock, the one clock every replica shares.
func dbNow(ctx context.Context, tx meta.Tx) (time.Time, error) {
	ptx, err := queries(tx)
	if err != nil {
		return time.Time{}, err
	}
	ts, err := ptx.DatabaseNow(ctx)
	if err != nil {
		return time.Time{}, err
	}
	return ts.Time.UTC().Truncate(time.Millisecond), nil
}

// LogLevelApplier puts an override in force on the replica; *observability.Logging implements it.
type LogLevelApplier interface {
	ApplyOverride(observability.Override) bool
	ClearOverride() bool
}

// LogLevelFollowerOptions configure [NewLogLevelFollower].
type LogLevelFollowerOptions struct {
	Store   *Store
	Applier LogLevelApplier
	// Caches is the replica's cache registry: a note of the kind log_levels in the area cache, and a flush of the area, read the key
	// again. A nil registry reads it only at the safety period.
	Caches *cache.Registry
	Log    *slog.Logger
}

// LogLevelFollower keeps the replica's levels on the stored override (R-OPS-012): it reads the key at start, on every note of its
// kind and at its safety period, and puts what it read in force; the expiry itself is reverted by the replica's logging, locally.
type LogLevelFollower struct {
	o    LogLevelFollowerOptions
	kick chan struct{}

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewLogLevelFollower builds the follower and registers its cache on o.Caches.
func NewLogLevelFollower(o LogLevelFollowerOptions) *LogLevelFollower {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	f := &LogLevelFollower{o: o, kick: make(chan struct{}, 1)}
	if o.Caches != nil {
		cache.Register(o.Caches, "log_level_override", cache.Options[struct{}, struct{}]{
			MaxEntries: 1, SafetyTTL: LogLevelReload, Areas: []string{cluster.AreaCache},
			OnChange: func(_ *cache.Cache[struct{}, struct{}], _ string, _ int, payload json.RawMessage) {
				var p struct {
					Kind string `json:"kind"`
				}
				// The area carries the notes of the other settings too; a payload this follower cannot read is read as its own, because
				// reading the key once more is always safe.
				if err := json.Unmarshal(payload, &p); err != nil || p.Kind == LogLevelsKind || p.Kind == "" {
					f.Reload()
				}
			},
			OnFlush: func(string) { f.Reload() },
		})
	}
	return f
}

// Reload asks the loop to read the key now.
func (f *LogLevelFollower) Reload() {
	select {
	case f.kick <- struct{}{}:
	default:
	}
}

// Name implements the composition root's Component.
func (f *LogLevelFollower) Name() string { return "log-level-override" }

// Start reads the key once and runs the loop. A first read that fails does not stop the replica: the override is a diagnostic, the
// configured levels stay in force, and the loop reads again at its safety period.
func (f *LogLevelFollower) Start(ctx context.Context) error {
	f.Load(ctx)
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	f.cancel = cancel
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		t := time.NewTicker(LogLevelReload)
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
	}()
	return nil
}

// Stop ends the loop.
func (f *LogLevelFollower) Stop(context.Context) error {
	if f.cancel != nil {
		f.cancel()
	}
	f.wg.Wait()
	return nil
}

// Load reads the key and puts it in force: an override in force replaces the replica's, none (or one past its expiry) clears it.
// Each change is logged once, at info, so an operator sees on every replica when the override began and ended there. A failed read
// keeps what is in force.
func (f *LogLevelFollower) Load(ctx context.Context) {
	lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	o, ok, err := f.o.Store.LogLevelOverride(lctx)
	switch {
	case err != nil:
		if ctx.Err() == nil {
			f.o.Log.Warn("the log-level override was not read; the levels in force stay", "error", err)
		}
	case ok && f.o.Applier.ApplyOverride(observability.Override{Levels: o.Levels, ExpiresAt: o.ExpiresAt}):
		f.o.Log.Info("log-level override in force", "levels", o.Levels, "expires_at", o.ExpiresAt.UTC().Format(time.RFC3339), "set_by", o.SetBy)
	case !ok && f.o.Applier.ClearOverride():
		f.o.Log.Info("log-level override ended; the configured levels apply")
	}
}
