package sysstate

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The slots of the long queues (architecture.md R-ARCH-016, Q-HA-583, Q-ARCH-1485): how many downloads, mirror passes, index runs and
// contents reads each worker runs at once, chosen by an instance administrator between 1 and the maximum of the configuration. The
// choice is stored under the system_state key worker_slots, noted in the change area cache with the kind worker_slots in the
// transaction that writes it, and put in force by every worker's [WorkerSlotsFollower]. A queue the choice does not name runs its
// maximum, so a maximum raised later applies.

// KeyWorkerSlots is the system_state key of the choice; WorkerSlotsKind the payload kind of its change in the area cache.
const (
	KeyWorkerSlots  = "worker_slots"
	WorkerSlotsKind = "worker_slots"
)

// WorkerSlotsReload is the follower's safety period; a failed read is repeated after workerSlotsRetry.
const (
	WorkerSlotsReload = time.Minute
	workerSlotsRetry  = 5 * time.Second
)

// WorkerSlots returns the stored choice, by queue, from PostgreSQL (R-API-052); empty while none is stored.
func (s *Store) WorkerSlots(ctx context.Context) (map[string]int, error) {
	var out map[string]int
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		out, err = readWorkerSlots(ctx, q.New(db))
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("reading the chosen worker slots: %w", err)
	}
	return out, nil
}

func readWorkerSlots(ctx context.Context, qs *q.Queries) (map[string]int, error) {
	out := map[string]int{}
	rows, err := qs.SystemStateRead(ctx, KeyWorkerSlots)
	if err != nil || len(rows) != 1 {
		return out, err
	}
	if err := json.Unmarshal([]byte(rows[0]), &out); err != nil {
		return nil, fmt.Errorf("system_state %s is not a choice of worker slots: %w", KeyWorkerSlots, err)
	}
	return out, nil
}

// SetWorkerSlots validates and stores the choice, which replaces the one before, writes system.worker_slots_changed and notes the
// change in one transaction. most is the greatest maximum per long queue among the workers: a number outside 1 to it is refused at
// its pointer, and the maximum itself is stored as no choice, so the queue follows a maximum raised later. The choice in force
// already changes nothing and writes no event.
func (s *Store) SetWorkerSlots(ctx context.Context, c Caller, in, most map[string]int) (map[string]int, error) {
	if err := workerSlotFaults(in, most); err != nil {
		return nil, err
	}
	next := make(map[string]int, len(in))
	for name, n := range in {
		if n < most[name] {
			next[name] = n
		}
	}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		cur, err := readWorkerSlots(ctx, qs)
		if err != nil {
			return err
		}
		if maps.Equal(cur, next) {
			return nil
		}
		if err := write(ctx, qs, KeyWorkerSlots, next, c.Actor.ID); err != nil {
			return err
		}
		if err := s.o.Notifier.Notify(tx, cluster.AreaCache, ChangeVersion, map[string]string{"kind": WorkerSlotsKind}); err != nil {
			return err
		}
		return s.o.Recorder.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventWorkerSlotsChanged, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
			Subject: audit.Subject{Kind: "system", Name: "worker_slots"},
			Details: mustJSON(map[string]any{"from": cur, "to": next}),
		})
	})
	if err != nil {
		return nil, err
	}
	return next, nil
}

// workerSlotFaults are the field errors of a choice, each at its pointer.
func workerSlotFaults(in, most map[string]int) error {
	var fields []errs.FieldError
	for _, name := range slices.Sorted(maps.Keys(in)) {
		at := "/slots/" + pointerToken(name)
		switch m := most[name]; {
		case !slices.Contains(config.LongQueues(), name):
			fields = append(fields, errs.FieldError{
				Pointer: at, Code: "unknown_queue",
				Detail: "The slots are chosen for " + strings.Join(config.LongQueues(), ", ") + ".",
			})
		case m < 1:
			fields = append(fields, errs.FieldError{Pointer: at, Code: "out_of_range", Detail: "No worker runs this queue, so there is nothing to choose."})
		case in[name] < 1 || in[name] > m:
			fields = append(fields, errs.FieldError{
				Pointer: at, Code: "out_of_range",
				Detail: fmt.Sprintf("The number lies between 1 and %d, the most slots a worker is configured with.", m),
			})
		}
	}
	return fieldErrors(fields)
}

// WorkerSlotsApplier puts a choice in force on the replica and reports whether it changed anything; *jobs.Worker implements it.
type WorkerSlotsApplier interface {
	SetSlots(chosen map[string]int) bool
	Slots() map[string]int
}

// WorkerSlotsFollowerOptions configure [NewWorkerSlotsFollower].
type WorkerSlotsFollowerOptions struct {
	Store   *Store
	Applier WorkerSlotsApplier
	// Caches is the replica's cache registry: a note of the kind worker_slots in the area cache, and a flush of the area, read the key
	// again. A nil registry reads it only at the safety period.
	Caches *cache.Registry
	Log    *slog.Logger
}

// WorkerSlotsFollower keeps a worker's slots on the stored choice (R-ARCH-016, Q-ARCH-1485): it reads the key at start, before the
// worker claims its first job, on every note of its kind and at its safety period.
type WorkerSlotsFollower struct {
	o    WorkerSlotsFollowerOptions
	kick chan struct{}

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewWorkerSlotsFollower builds the follower and registers its cache on o.Caches.
func NewWorkerSlotsFollower(o WorkerSlotsFollowerOptions) *WorkerSlotsFollower {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	f := &WorkerSlotsFollower{o: o, kick: make(chan struct{}, 1)}
	if o.Caches != nil {
		cache.Register(o.Caches, "worker_slots", cache.Options[struct{}, struct{}]{
			MaxEntries: 1, SafetyTTL: WorkerSlotsReload, Areas: []string{cluster.AreaCache},
			OnChange: func(_ *cache.Cache[struct{}, struct{}], _ string, _ int, payload json.RawMessage) {
				var p struct {
					Kind string `json:"kind"`
				}
				// The area carries the notes of the other settings too; a payload this follower cannot read is read as its own, because
				// reading the key once more is always safe.
				if err := json.Unmarshal(payload, &p); err != nil || p.Kind == WorkerSlotsKind || p.Kind == "" {
					f.Reload()
				}
			},
			OnFlush: func(string) { f.Reload() },
		})
	}
	return f
}

// Reload asks the loop to read the key now.
func (f *WorkerSlotsFollower) Reload() {
	select {
	case f.kick <- struct{}{}:
	default:
	}
}

// Name implements the composition root's Component.
func (f *WorkerSlotsFollower) Name() string { return "worker-slots" }

// Start reads the key once and runs the loop. A first read that fails does not stop the worker: it runs its maximum, which its
// memory limit holds, until the read repeated a few seconds later succeeds.
func (f *WorkerSlotsFollower) Start(ctx context.Context) error {
	ok := f.Load(ctx)
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	f.cancel = cancel
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		for {
			wait := WorkerSlotsReload
			if !ok {
				wait = workerSlotsRetry
			}
			t := time.NewTimer(wait)
			select {
			case <-lctx.Done():
				t.Stop()
				return
			case <-t.C:
			case <-f.kick:
				t.Stop()
			}
			ok = f.Load(lctx)
		}
	}()
	return nil
}

// Stop ends the loop.
func (f *WorkerSlotsFollower) Stop(context.Context) error {
	if f.cancel != nil {
		f.cancel()
	}
	f.wg.Wait()
	return nil
}

// Load reads the key and puts it in force; a change is logged once, at info. It reports whether the read succeeded; a failed read
// keeps what is in force.
func (f *WorkerSlotsFollower) Load(ctx context.Context) bool {
	lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	chosen, err := f.o.Store.WorkerSlots(lctx)
	if err != nil {
		if ctx.Err() == nil {
			f.o.Log.Warn("the chosen worker slots were not read; the slots in force stay", "error", err)
		}
		return false
	}
	if f.o.Applier.SetSlots(chosen) {
		f.o.Log.Info("worker slots in force", "slots", f.o.Applier.Slots())
	}
	return true
}
