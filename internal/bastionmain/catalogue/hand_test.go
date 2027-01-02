package catalogue_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue/cataloguetest"
)

// What a run leaves out after an attempt that did not return, and that one which was stopped leaves nothing out (R-BAS-105). No worker ends:
// an attempt whose worker ended is one that waits in a read until the test is over, with a checkpoint that takes nothing more.

// jobRow is the checkpoint of a job's row, as its attempts write it.
type jobRow struct {
	mu         sync.Mutex
	checkpoint []byte
}

// named are the units the checkpoint names.
func (j *jobRow) named(t *testing.T) []string {
	t.Helper()
	j.mu.Lock()
	defer j.mu.Unlock()
	var cp struct {
		Units []struct{ Bastion, Unit string }
	}
	if len(j.checkpoint) > 0 {
		if err := json.Unmarshal(j.checkpoint, &cp); err != nil {
			t.Error(err)
		}
	}
	out := []string{}
	for _, u := range cp.Units {
		if u.Bastion != regID {
			t.Errorf("the checkpoint names the registration %q", u.Bastion)
		}
		out = append(out, u.Unit)
	}
	slices.Sort(out)
	return out
}

// attempt is the checkpoint as one attempt has it; one that ended writes nothing more.
type attempt struct {
	job   *jobRow
	ended bool
}

func (a *attempt) LoadCheckpoint(v any) (bool, error) {
	a.job.mu.Lock()
	defer a.job.mu.Unlock()
	if len(a.job.checkpoint) == 0 {
		return false, nil
	}
	return true, json.Unmarshal(a.job.checkpoint, v)
}

func (a *attempt) SaveCheckpoint(ctx context.Context, v any) error {
	a.job.mu.Lock()
	defer a.job.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if a.ended {
		return errors.New("the attempt ended")
	}
	b, err := json.Marshal(v)
	a.job.checkpoint = b
	return err
}

func (a *attempt) end() {
	a.job.mu.Lock()
	defer a.job.mu.Unlock()
	a.ended = true
}

// waitingAPI is fakeAPI whose reads below the packages of stuck wait until their context ends; each is told to reached first.
type waitingAPI struct {
	*fakeAPI
	mu      sync.Mutex
	stuck   []string
	reached chan string
	// during runs at every read of a package's list of versions.
	during func()
}

func (a *waitingAPI) Get(ctx context.Context, bastion, base, target string) (catalogue.Answer, error) {
	a.mu.Lock()
	stuck, during := a.stuck, a.during
	a.mu.Unlock()
	for _, id := range stuck {
		if strings.HasPrefix(target, "/api/v1/packages/"+id+"/versions?") {
			a.reached <- id
			<-ctx.Done()
			return catalogue.Answer{}, ctx.Err()
		}
	}
	if during != nil && strings.Contains(target, "/versions?") {
		during()
	}
	return a.fakeAPI.Get(ctx, bastion, base, target)
}

// handWorld is a registration's catalogue of four units, three packages and a repository's files, that two workers build.
type handWorld struct {
	api   *waitingAPI
	store *cataloguetest.Memory
	now   time.Time
	lost  map[string]int
}

func newHandWorld() *handWorld {
	w := &handWorld{
		api: &waitingAPI{fakeAPI: newFake(), reached: make(chan string, 4)}, store: cataloguetest.New(),
		now: time.Date(2026, 12, 1, 14, 5, 0, 0, time.UTC), lost: map[string]int{},
	}
	w.api.copies = 3
	return w
}

// run runs one attempt with the checkpoint cp.
func (w *handWorld) run(ctx context.Context, cp catalogue.Checkpoint) (catalogue.Report, error) {
	now := w.now
	return catalogue.New(catalogue.Options{
		Store: w.store, Renderer: w.api, Main: []string{mainOrigin}, Workers: 2, Now: func() time.Time { return now },
		Losses: func(_ string, failed map[string]int, _ int) {
			for reason, n := range failed {
				w.lost[reason] += n
			}
		},
	}).Run(ctx, []catalogue.Registration{reg(true, true)}, cp)
}

// endAt is an attempt of job whose worker ends with the packages stuck in hand, after the other units are written.
func (w *handWorld) endAt(t *testing.T, job *jobRow, stuck ...string) {
	t.Helper()
	w.api.mu.Lock()
	w.api.stuck = stuck
	w.api.mu.Unlock()
	a := &attempt{job: job}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = w.run(ctx, a)
	}()
	for range stuck {
		<-w.api.reached
	}
	for deadline := time.Now().Add(10 * time.Second); len(stuck) == 1; time.Sleep(time.Millisecond) { // the other worker writes the rest
		if units, err := w.store.Units(ctx, regID); err != nil || len(units) == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the other units were not written")
		}
	}
	a.end()
	cancel()
	<-done
	w.lost = map[string]int{}
	w.api.mu.Lock()
	w.api.stuck = nil
	w.api.mu.Unlock()
}

func (w *handWorld) failure(t *testing.T, unit string) *catalogue.Failure {
	t.Helper()
	units, err := w.store.Units(t.Context(), regID)
	if err != nil {
		t.Fatal(err)
	}
	return units[unit].Failure
}

// TestR_BAS_105_AUnitThatEndedAWorkerIsLeftOut: after an attempt that did not return, the next one renders every unit but the one in hand
// then, writes the indexes and ends; the unit counts as failed with a reason of its own and is tried again after the first step, not before
// it, also when it changes. Units whose render was done are not taken for it. Unit, milliseconds.
func TestR_BAS_105_AUnitThatEndedAWorkerIsLeftOut(t *testing.T) {
	const heavy = pkgID + "1"
	w, job := newHandWorld(), &jobRow{}
	w.endAt(t, job, heavy)
	if !slices.Contains(job.named(t), heavy) || w.store.Raw(regID)["index/0"] != nil {
		t.Fatalf("the attempt that ended names %q and left an index: %v", job.named(t), w.store.Raw(regID)["index/0"] != nil)
	}

	rep, err := w.run(t.Context(), &attempt{job: job})
	if err != nil || rep.Failed != 1 || rep.Withheld != 1 || rep.Rendered != 0 || !rep.Next.Equal(w.now.Add(time.Minute)) || w.lost["worker_ended"] != 1 {
		t.Errorf("the attempt after it: %+v, lost %v: %v", rep, w.lost, err)
	}
	docs := w.store.Raw(regID)
	if docs["index/0"] == nil || docs["state"] == nil || docs["packages/"+heavy] != nil || docs["packages/"+pkgID] == nil {
		t.Errorf("the catalogue holds %q", keys(docs))
	}
	want := catalogue.Subject{Kind: catalogue.SubjectPackage, Format: "npm", Name: "left-pad", Key: "left-pad"}
	if f := w.failure(t, heavy); f == nil || f.Reason != catalogue.ReasonWorkerEnded || f.Attempts != 1 || f.Target != "" || f.Subject != want {
		t.Errorf("the failure kept: %+v", f)
	}
	for _, unit := range []string{pkgID, pkgID + "2", "files/acme/files"} {
		if f := w.failure(t, unit); f != nil {
			t.Errorf("%s counts as failed: %+v", unit, f)
		}
	}
	if named := job.named(t); len(named) != 0 {
		t.Errorf("after the run the checkpoint names %q", named)
	}

	w.store.Packages[leftPad] = catalogue.Facts{Content: "changed"} // the three packages have one name here
	w.now = w.now.Add(59 * time.Second)
	if rep, err := w.run(t.Context(), &attempt{job: &jobRow{}}); err != nil || rep.Waiting != 1 || rep.Rendered != 2 {
		t.Errorf("a change before the first step: %+v: %v", rep, err)
	}
	w.now = w.now.Add(time.Second)
	if rep, err := w.run(t.Context(), &attempt{job: &jobRow{}}); err != nil || rep.Rendered != 1 || w.failure(t, heavy) != nil {
		t.Errorf("at the first step: %+v, %+v: %v", rep, w.failure(t, heavy), err)
	}
}

// TestR_BAS_105_UnitsThatEndedAWorkerAreTriedOneAtATime: of two units in hand when an attempt ended either may be the one that ended it, so
// each is tried again with nothing else in hand, and one that ends the worker again is the only one left out. Unit, milliseconds.
func TestR_BAS_105_UnitsThatEndedAWorkerAreTriedOneAtATime(t *testing.T) {
	w, job := newHandWorld(), &jobRow{}
	w.endAt(t, job, pkgID, pkgID+"1")
	if rep, err := w.run(t.Context(), &attempt{job: job}); err != nil || rep.Failed != 2 || w.lost["worker_ended"] != 2 {
		t.Fatalf("the attempt after it: %+v: %v", rep, err)
	}
	w.now = w.now.Add(time.Minute)
	job = &jobRow{}
	var seen [][]string
	w.api.during = func() { seen = append(seen, job.named(t)) }
	if rep, err := w.run(t.Context(), &attempt{job: job}); err != nil || rep.Failed != 0 {
		t.Errorf("the next attempt: %+v: %v", rep, err)
	}
	if len(seen) != 2 || !slices.Equal(seen[0], []string{pkgID}) || !slices.Equal(seen[1], []string{pkgID + "1"}) {
		t.Errorf("in hand at the two renders: %q, want each unit alone", seen)
	}
}

// TestR_BAS_105_AStoppedWorkerLeavesNoUnitOut: a run whose worker is stopped (a rollout, a node drain) returns with its units unfinished, and
// none of them counts as one that ended it: the next attempt renders them. Unit, milliseconds.
func TestR_BAS_105_AStoppedWorkerLeavesNoUnitOut(t *testing.T) {
	w, job := newHandWorld(), &jobRow{}
	w.api.stuck = []string{pkgID, pkgID + "1"}
	ctx, stop := context.WithCancel(t.Context())
	go func() {
		<-w.api.reached
		<-w.api.reached
		if named := job.named(t); !slices.Equal(named, w.api.stuck) {
			t.Errorf("in hand at the stop: %q", named)
		}
		stop()
	}()
	if _, err := w.run(ctx, &attempt{job: job}); !errors.Is(err, context.Canceled) {
		t.Errorf("the stopped run: %v", err)
	}
	if named := job.named(t); len(named) != 0 {
		t.Errorf("the stopped run leaves %q in hand", named)
	}
	w.api.stuck = nil
	rep, err := w.run(t.Context(), &attempt{job: job})
	if err != nil || rep.Failed+rep.Waiting != 0 || w.failure(t, pkgID) != nil || w.store.Raw(regID)["packages/"+pkgID] == nil || w.lost["worker_ended"] != 0 {
		t.Errorf("the run after it: %+v, lost %v: %v", rep, w.lost, err)
	}
}
