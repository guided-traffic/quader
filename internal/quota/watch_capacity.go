package quota

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// watchCapacity records a transition of the capacity guard's state once (R-STOR-029): storage.capacity.warning,
// storage.capacity.limit_reached or storage.capacity.cleared, with a log line, a warning at or above the warning level. The state a run
// last recorded is the system_state key storage_capacity_state (warning, limit or none; none while never written); the run whose swap
// of it from the state it read changes the row writes the event, so two runs at once record nothing twice. Without a stated capacity
// the state is none.
func (s *Service) watchCapacity(ctx context.Context, res *WatchResult) error {
	c, err := s.Capacity(ctx)
	if err != nil {
		return err
	}
	state := c.State()
	res.Capacity = state
	next := state
	if next == CapacityOK {
		next = CapacityNone
	}
	var prev string
	if err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).CapacityStateRecorded(ctx)
		if len(rows) == 1 {
			prev = rows[0]
		}
		return err
	}); err != nil {
		return err
	}
	if prev == "" {
		prev = CapacityNone
	}
	if prev == next {
		return nil
	}
	done, err := s.capacityTransition(ctx, c, prev, next)
	if err != nil || !done {
		return err
	}
	res.CapacityChanged = true
	args := []any{"state", state, "capacity_bytes", c.Bytes, "used_bytes", c.Used, "warn_percent", c.WarnPercent, "limit_percent", c.LimitPercent}
	switch next {
	case CapacityWarning:
		s.o.Log.Warn("the stored bytes reached the storage's warning level: mirror passes, syncs and bulk downloads add nothing", args...)
	case CapacityLimit:
		s.o.Log.Warn("the stored bytes reached the storage's refusal level: uploads and new cache fills are refused", args...)
	default:
		s.o.Log.Info("the stored bytes are below the storage's warning level again", args...)
	}
	return nil
}

// capacityTransition swaps the recorded state from prev to next and records its event in one transaction; false when another run
// did it first.
func (s *Service) capacityTransition(ctx context.Context, c Capacity, prev, next string) (bool, error) {
	done := false
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		n, err := qs.CapacityStateSwap(ctx, q.CapacityStateSwapParams{Next: next, Prev: prev})
		if err != nil || n == 0 {
			return err
		}
		typ, outcome := audit.EventStorageCapacityCleared, audit.Success
		switch next {
		case CapacityWarning:
			typ, outcome = audit.EventStorageCapacityWarning, audit.Warning
		case CapacityLimit:
			typ, outcome = audit.EventStorageCapacityLimitReached, audit.Warning
		}
		details, err := json.Marshal(capacityDetails(c, next))
		if err != nil {
			return err
		}
		if err := s.o.Audit.RecordTx(ctx, tx, audit.Event{
			Type: typ, Outcome: outcome, Actor: audit.Actor{Kind: "system", Name: "worker"},
			Subject: audit.Subject{Kind: "system", Name: "storage"}, Details: details,
		}); err != nil {
			return err
		}
		done = true
		return nil
	})
	return done, err
}

// capacityDetails are the data of a capacity event: the capacity, the stored bytes, the levels and the bytes of the level reached.
func capacityDetails(c Capacity, level string) map[string]any {
	d := map[string]any{"capacityBytes": c.Bytes, "usedBytes": c.Used, "warnPercent": c.WarnPercent, "limitPercent": c.LimitPercent}
	switch level {
	case CapacityWarning:
		d["levelBytes"] = c.WarnBytes()
	case CapacityLimit:
		d["levelBytes"] = c.LimitBytes()
	}
	return d
}
