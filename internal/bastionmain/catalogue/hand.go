package catalogue

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"
)

// The units in hand (R-BAS-105, Q-BAS-182340): a run names the units its workers render in its checkpoint. An attempt that returns, also one
// whose worker is stopped, leaves none there; one that does not return leaves the units it ended at, and the next one does not render them.

// Checkpoint is what an attempt of a run leaves to the next one; a job's run is one.
type Checkpoint interface {
	LoadCheckpoint(v any) (bool, error)
	SaveCheckpoint(ctx context.Context, v any) error
}

// handSaveFor bounds the write of the units in hand of a run that is stopped.
const handSaveFor = 5 * time.Second

// errWorkerEnded is the failure of a unit that was in hand when an attempt of the run ended without returning.
var errWorkerEnded = errors.New("the worker that rendered the unit ended before it was done")

// unitRef names a unit of a registration's catalogue.
type unitRef struct {
	Bastion string `json:"bastion"`
	Unit    string `json:"unit"`
}

// inHand is the checkpoint.
type inHand struct {
	Units []unitRef `json:"units"`
}

// hand keeps the units in hand of one attempt.
type hand struct {
	cp  Checkpoint
	log *slog.Logger
	mu  sync.Mutex
	// left are the units an earlier attempt ended at, until this one settles them; now those its workers render.
	left, now map[unitRef]bool
}

// takeUp reads what an earlier attempt left; a run without a checkpoint (nil) has none and keeps none.
func takeUp(cp Checkpoint, log *slog.Logger) *hand {
	h := &hand{cp: cp, log: log, left: map[unitRef]bool{}, now: map[unitRef]bool{}}
	if cp == nil {
		return h
	}
	var was inHand
	if _, err := cp.LoadCheckpoint(&was); err != nil {
		log.Warn("the checkpoint of the public catalogue's builder does not read; the run starts without it", "error", err)
		return h
	}
	for _, u := range was.Units {
		h.left[u] = true
	}
	return h
}

// take names a unit before its render.
func (h *hand) take(ctx context.Context, u unitRef) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.now[u] = true
	h.save(ctx)
}

// put takes a unit whose render returned out of hand. The next write says so: another take's, or rest's. An attempt that finds one named
// whose render was done knows it by its fingerprint (units).
func (h *hand) put(u unitRef) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.now, u)
}

// rest writes that the run's workers have returned, also those of a run that is stopped.
func (h *hand) rest(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), handSaveFor)
	defer cancel()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.save(ctx)
}

// settle forgets what an earlier attempt left of a registration: its failures are kept with the units.
func (h *hand) settle(ctx context.Context, bastion string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	before := len(h.left)
	maps.DeleteFunc(h.left, func(u unitRef, _ bool) bool { return u.Bastion == bastion })
	if len(h.left) != before {
		h.save(ctx)
	}
}

// save writes the units in hand; h.mu is held. Where it fails the run goes on: an attempt after it may meet a unit again.
func (h *hand) save(ctx context.Context) {
	if h.cp == nil {
		return
	}
	units := slices.AppendSeq(slices.Collect(maps.Keys(h.left)), maps.Keys(h.now))
	if err := h.cp.SaveCheckpoint(ctx, inHand{Units: units}); err != nil && ctx.Err() == nil {
		h.log.Warn("the units in hand of the public catalogue's builder were not kept", "error", err)
	}
}

// apart takes out of tasks the units an earlier attempt ended at (ended), and those whose last failure was that (alone): each of these is
// rendered with no other unit in hand, so that one that ends the worker again is the only one named.
func (r *run) apart(tasks []task) (rest, alone, ended []task) {
	r.hand.mu.Lock()
	defer r.hand.mu.Unlock()
	for _, t := range tasks {
		switch {
		case r.hand.left[unitRef{r.reg.ID, t.unit}]:
			ended = append(ended, t)
		case t.retry != nil && t.retry.Reason == ReasonWorkerEnded:
			alone = append(alone, t)
		default:
			rest = append(rest, t)
		}
	}
	return rest, alone, ended
}

// leftBehind keeps the failure of the units an earlier attempt ended at; none of them is rendered in this run.
func (r *run) leftBehind(ctx context.Context, ended []task, kept map[string]Unit, refs map[string][]string) error {
	for _, t := range ended {
		if err := r.notRendered(ctx, t, kept, refs, errWorkerEnded); err != nil {
			return err
		}
	}
	r.hand.settle(ctx, r.reg.ID)
	return nil
}
