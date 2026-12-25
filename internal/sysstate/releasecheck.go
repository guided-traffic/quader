package sysstate

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/releasecheck"
)

// The system_state keys of the look-up of the newest released version (R-OPS-1080): the administrator's switch and the outcome of the
// last attempt.
const (
	KeyReleaseCheck       = "release_check"
	KeyReleaseCheckResult = "release_check_result"
)

// ReleaseCheck is the switch in force: the one the configuration declares (system.release_check, Declared), else the one an
// administrator stored, else [config.FactoryReleaseCheck]; with the outcome of the last attempt, the zero value before the first.
type ReleaseCheck struct {
	Enabled  bool
	Declared bool
	Result   releasecheck.Result
}

type storedReleaseCheck struct {
	Enabled *bool `json:"enabled"`
}

type storedReleaseResult struct {
	CheckedAt  time.Time `json:"checkedAt"`
	By         string    `json:"by"`
	Reason     string    `json:"reason,omitempty"`
	Status     int       `json:"status,omitempty"`
	Version    string    `json:"version,omitempty"`
	ReleasedAt time.Time `json:"releasedAt,omitzero"`
}

// ReleaseCheck reads the switch and the last outcome from PostgreSQL (R-API-052).
func (s *Store) ReleaseCheck(ctx context.Context) (ReleaseCheck, error) {
	var out ReleaseCheck
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		stored, err := readReleaseSwitch(ctx, qs)
		if err != nil {
			return err
		}
		out.Enabled, out.Declared = s.releaseSwitch(stored)
		var r storedReleaseResult
		if err := readKey(ctx, qs, KeyReleaseCheckResult, &r); err != nil {
			return err
		}
		out.Result = releasecheck.Result{
			CheckedAt: r.CheckedAt, By: r.By, Reason: r.Reason, Status: r.Status,
			Newest: releasecheck.Release{Version: r.Version, At: r.ReleasedAt},
		}
		return nil
	})
	if err != nil {
		return ReleaseCheck{}, fmt.Errorf("reading the release check: %w", err)
	}
	return out, nil
}

// ReleaseCheckEnabled implements releasecheck.Store.
func (s *Store) ReleaseCheckEnabled(ctx context.Context) (bool, error) {
	c, err := s.ReleaseCheck(ctx)
	return c.Enabled, err
}

// releaseSwitch is the switch in force over the stored one: the configuration's declaration wins (R-API-037).
func (s *Store) releaseSwitch(stored bool) (enabled, declared bool) {
	if s.o.DeclaredReleaseCheck != "" {
		return s.o.DeclaredReleaseCheck == config.ReleaseCheckDaily, true
	}
	return stored, false
}

func readReleaseSwitch(ctx context.Context, qs *q.Queries) (bool, error) {
	var v storedReleaseCheck
	if err := readKey(ctx, qs, KeyReleaseCheck, &v); err != nil {
		return false, err
	}
	if v.Enabled == nil {
		return config.FactoryReleaseCheck == config.ReleaseCheckDaily, nil
	}
	return *v.Enabled, nil
}

// readKey reads one key into v, which stays as it is while the key was never written.
func readKey(ctx context.Context, qs *q.Queries, key string, v any) error {
	rows, err := qs.SystemStateRead(ctx, key)
	if err != nil || len(rows) != 1 {
		return err
	}
	if err := json.Unmarshal([]byte(rows[0]), v); err != nil {
		return fmt.Errorf("system_state %s does not read: %w", key, err)
	}
	return nil
}

// SetReleaseCheck stores the switch and writes system.release_check_changed in one transaction; switched on, it also enqueues a check,
// so that the answer does not wait for the next day. A switch the configuration declares answers 409 managed_by_config and nothing
// changes. Setting the stored switch changes nothing and writes no event.
func (s *Store) SetReleaseCheck(ctx context.Context, c Caller, enabled bool) (ReleaseCheck, error) {
	if s.o.DeclaredReleaseCheck != "" {
		return ReleaseCheck{}, errs.E(errs.Conflict, errs.CodeManagedByConfig,
			"The check for newer versions is declared in the configuration (system.release_check, the Helm value config.system.release_check) and is changed there.")
	}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		cur, err := readReleaseSwitch(ctx, qs)
		if err != nil || cur == enabled {
			return err
		}
		if err := write(ctx, qs, KeyReleaseCheck, storedReleaseCheck{Enabled: &enabled}, c.Actor.ID); err != nil {
			return err
		}
		if enabled && s.o.WakeReleaseCheck != nil {
			if err := s.o.WakeReleaseCheck(ctx, tx); err != nil {
				return err
			}
		}
		return s.o.Recorder.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventReleaseCheckChanged, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
			Subject: audit.Subject{Kind: "system", Name: "release_check"},
			Details: mustJSON(map[string]any{"from": cur, "to": enabled}),
		})
	})
	if err != nil {
		return ReleaseCheck{}, err
	}
	return s.ReleaseCheck(ctx)
}

// StoreReleaseCheck implements releasecheck.Store: the outcome of an attempt replaces the one before; a failed one keeps the newest
// version an earlier attempt found.
func (s *Store) StoreReleaseCheck(ctx context.Context, r releasecheck.Result) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		next := storedReleaseResult{
			CheckedAt: r.CheckedAt, By: r.By, Reason: r.Reason, Status: r.Status, Version: r.Newest.Version, ReleasedAt: r.Newest.At,
		}
		if r.Reason != "" {
			var before storedReleaseResult
			if err := readKey(ctx, qs, KeyReleaseCheckResult, &before); err != nil {
				return err
			}
			next.Version, next.ReleasedAt = before.Version, before.ReleasedAt
		}
		return write(ctx, qs, KeyReleaseCheckResult, next, "")
	})
}

// WakeReleaseCheckOf enqueues a check when the last one was made by another version of Quader: the first start after an upgrade asks
// again, because the newest version it knows may be older than the running one. A database without an outcome gets its first check from
// the scheduler's first tick.
func (s *Store) WakeReleaseCheckOf(ctx context.Context, running string) error {
	c, err := s.ReleaseCheck(ctx)
	if err != nil || !c.Enabled || c.Result.By == "" || c.Result.By == running || s.o.WakeReleaseCheck == nil {
		return err
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error { return s.o.WakeReleaseCheck(ctx, tx) })
}
