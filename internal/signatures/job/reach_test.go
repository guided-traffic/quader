package job

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/store"
	"github.com/guided-traffic/quader/internal/signatures/trust"
)

// reachStore is the fake store of a run for a project that reaches the repositories 3 and 5: it notes the steps of the run in order, and
// each repository attaches the signatures attached names.
type reachStore struct {
	*fakeStore
	steps    []string
	attached map[int64][]int64
}

func (r *reachStore) ReachedRepositories(_ context.Context, project string) ([]int64, error) {
	r.steps = append(r.steps, "repositories of "+project)
	return []int64{3, 5}, nil
}

func (r *reachStore) AwaitChecks(_ context.Context, repo int64, _ int) error {
	r.steps = append(r.steps, fmt.Sprintf("await %d", repo))
	return nil
}

func (r *reachStore) RecheckReached(_ context.Context, project string) error {
	r.steps = append(r.steps, "recheck "+project)
	return nil
}

func (r *reachStore) TrustReachBatch(_ context.Context, _ meta.Tx, project string, repo, after, epoch int64, _ int) ([]trust.Signature, error) {
	r.steps = append(r.steps, fmt.Sprintf("batch %s %d %d", project, repo, epoch))
	var out []trust.Signature
	for _, id := range r.attached[repo] {
		if id > after {
			out = append(out, r.sigs[id])
		}
	}
	return out, nil
}

// TestR_SIG_012_ARunForAProject: signature-trust with the arguments of a project works the repositories the project reaches, after the checks
// that write a verdict there now and, where it was asked to, after the refuted signatures were asked again; without arguments it
// recomputes every row, and a project without an anchor of its own ends the run. What the slice leaves, and what a moved anchor epoch
// rolled back, goes to another run for the project that does not ask the refuted ones again. Unit, milliseconds.
func TestR_SIG_012_ARunForAProject(t *testing.T) {
	key, anchor := ecdsaAnchor(t, 11, anchors.ScopeProject)
	all := []string{"repositories of web", "await 3", "await 5", "batch web 3 4", "batch web 5 4"}
	now := t0
	for _, c := range []struct {
		name  string
		args  string
		epoch int64
		slice time.Duration
		steps []string
		rows  int
		again []string
	}{
		{name: "the members listed", args: `{"project":"web"}`, epoch: 4, steps: all, rows: 4},
		{name: "a repository moved in", args: `{"project":"web","refuted":true}`, epoch: 4, steps: slices.Insert(slices.Clone(all), 3, "recheck web"), rows: 4},
		{name: "a project without an anchor", args: `{"project":"docs","refuted":true}`, epoch: 4},
		{name: "the slice ended", args: `{"project":"web","refuted":true}`, epoch: 4, slice: time.Second, steps: []string{"repositories of web", "await 3", "await 5", "recheck web"}, again: []string{"web false"}},
		{name: "the epoch moved", args: `{"project":"web"}`, epoch: 5, steps: all[:4], again: []string{"web false"}},
		{name: "every row", args: `{}`, epoch: 4, rows: 4},
		{name: "no arguments", epoch: 4, rows: 4},
	} {
		f := &reachStore{fakeStore: newFake(), attached: map[int64][]int64{3: {7}, 5: {8}}}
		f.epoch = c.epoch
		f.material = store.TrustMaterial{Epoch: 4, ProjectAnchors: true, Anchors: []store.ScopedAnchor{{Anchor: anchor, Project: "web"}}}
		for _, id := range []int64{7, 8} {
			f.sigs[id], f.reach[id] = noKey(t, id, key, fmt.Sprint(id)), []string{"web"}
		}
		var again []string
		now = t0
		j := newJob(t, f.fakeStore, Options{
			RunSlice: c.slice, Now: func() time.Time { now = now.Add(time.Second); return now },
			EnqueueTrustReach: func(_ context.Context, _ meta.Tx, project string, refuted bool) error {
				again = append(again, fmt.Sprint(project, " ", refuted))
				return nil
			},
		})
		j.o.Store, j.o.DB = f, rollback{f.fakeStore}
		if err := j.RunTrustStep(context.Background(), &nopRun{}, json.RawMessage(c.args)); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !slices.Equal(f.steps, c.steps) || len(f.trustRows) != c.rows || !slices.Equal(again, c.again) {
			t.Errorf("%s: steps %q, %d rows, continued by %q; want %q, %d rows, %q", c.name, f.steps, len(f.trustRows), again, c.steps, c.rows, c.again)
		}
	}
	var bad *json.SyntaxError
	if err := newJob(t, newFake(), Options{}).RunTrustStep(context.Background(), &nopRun{}, json.RawMessage(`{`)); !errors.As(err, &bad) {
		t.Errorf("arguments that do not parse: %v, want a syntax error", err)
	}
}

// TestR_SIG_012_OneRunWaitsPerProject: the runs for a project share one key, and the waiting one asks the refuted signatures again when any
// request did. Unit, milliseconds.
func TestR_SIG_012_OneRunWaitsPerProject(t *testing.T) {
	for _, c := range []struct {
		waiting string
		refuted bool
		want    string
		changed bool
	}{
		{`{"project":"web"}`, false, `{"project":"web"}`, false},
		{`{"project":"web"}`, true, `{"project":"web","refuted":true}`, true},
		{`{"project":"web","refuted":true}`, false, `{"project":"web","refuted":true}`, false},
		{`{"project":"web","refuted":true}`, true, `{"project":"web","refuted":true}`, false},
	} {
		spec := trustReachSpec(TrustReach{Project: "web", Refuted: c.refuted})
		if spec.DedupKey != "signature-trust/web" {
			t.Errorf("the key is %q, want signature-trust/web", spec.DedupKey)
		}
		if got, changed := spec.MergeArgs(json.RawMessage(c.waiting)); string(got) != c.want || changed != c.changed {
			t.Errorf("refuted %v into %s: %s, changed %v; want %s, %v", c.refuted, c.waiting, got, changed, c.want, c.changed)
		}
	}
}
