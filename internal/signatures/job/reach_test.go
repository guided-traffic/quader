package job

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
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
// rolled back, goes to another run for the project that neither waits for the checks nor asks the refuted ones again. Unit, milliseconds.
func TestR_SIG_012_ARunForAProject(t *testing.T) {
	key, anchor := ecdsaAnchor(t, 11, anchors.ScopeProject)
	all := []string{"repositories of web", "await 3", "await 5", "batch web 3 4", "batch web 5 4"}
	goesOn := []TrustReach{{Project: "web", Awaited: true}}
	now := t0
	for _, c := range []struct {
		name  string
		args  string
		epoch int64
		slice time.Duration
		steps []string
		rows  int
		again []TrustReach
	}{
		{name: "the members listed", args: `{"project":"web"}`, epoch: 4, steps: all, rows: 4},
		{name: "a repository moved in", args: `{"project":"web","refuted":true}`, epoch: 4, steps: slices.Insert(slices.Clone(all), 3, "recheck web"), rows: 4},
		{name: "a project without an anchor", args: `{"project":"docs","refuted":true}`, epoch: 4},
		{name: "the slice ended", args: `{"project":"web","refuted":true}`, epoch: 4, slice: time.Second, steps: []string{"repositories of web", "await 3", "await 5", "recheck web"}, again: goesOn},
		{name: "what the slice left", args: `{"project":"web","awaited":true}`, epoch: 4, steps: []string{"repositories of web", "batch web 3 4", "batch web 5 4"}, rows: 4},
		{name: "the epoch moved", args: `{"project":"web"}`, epoch: 5, steps: all[:4], again: goesOn},
		{name: "every row", args: `{}`, epoch: 4, rows: 4},
		{name: "no arguments", epoch: 4, rows: 4},
	} {
		f := &reachStore{fakeStore: newFake(), attached: map[int64][]int64{3: {7}, 5: {8}}}
		f.epoch = c.epoch
		f.material = store.TrustMaterial{Epoch: 4, ProjectAnchors: true, Anchors: []store.ScopedAnchor{{Anchor: anchor, Project: "web"}}}
		for _, id := range []int64{7, 8} {
			f.sigs[id], f.reach[id] = noKey(t, id, key, fmt.Sprint(id)), []string{"web"}
		}
		var again []TrustReach
		now = t0
		j := newJob(t, f.fakeStore, Options{
			RunSlice: c.slice, Now: func() time.Time { now = now.Add(time.Second); return now },
			EnqueueTrustReach: func(_ context.Context, _ meta.Tx, a TrustReach) error {
				again = append(again, a)
				return nil
			},
		})
		j.o.Store, j.o.DB = f, rollback{f.fakeStore}
		if err := j.RunTrustStep(context.Background(), &nopRun{}, json.RawMessage(c.args)); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !slices.Equal(f.steps, c.steps) || len(f.trustRows) != c.rows || !slices.Equal(again, c.again) {
			t.Errorf("%s: steps %q, %d rows, continued by %+v; want %q, %d rows, %+v", c.name, f.steps, len(f.trustRows), again, c.steps, c.rows, c.again)
		}
	}
	var bad *json.SyntaxError
	if err := newJob(t, newFake(), Options{}).RunTrustStep(context.Background(), &nopRun{}, json.RawMessage(`{`)); !errors.As(err, &bad) {
		t.Errorf("arguments that do not parse: %v, want a syntax error", err)
	}
}

// TestR_SIG_012_OneRunWaitsPerProject: the runs for a project share one key. The waiting one asks the refuted signatures again when any
// request did, and waits for the checks unless it goes on for a run that did and nothing else was asked for. Unit, milliseconds.
func TestR_SIG_012_OneRunWaitsPerProject(t *testing.T) {
	for _, c := range []struct {
		waiting string
		asked   TrustReach
		want    string
		changed bool
	}{
		{`{"project":"web"}`, TrustReach{}, `{"project":"web"}`, false},
		{`{"project":"web"}`, TrustReach{Refuted: true}, `{"project":"web","refuted":true}`, true},
		{`{"project":"web","refuted":true}`, TrustReach{}, `{"project":"web","refuted":true}`, false},
		{`{"project":"web","refuted":true}`, TrustReach{Refuted: true}, `{"project":"web","refuted":true}`, false},
		{`{"project":"web","awaited":true}`, TrustReach{}, `{"project":"web"}`, true},
		{`{"project":"web"}`, TrustReach{Awaited: true}, `{"project":"web"}`, false},
		{`{"project":"web","awaited":true}`, TrustReach{Awaited: true}, `{"project":"web","awaited":true}`, false},
		{`{`, TrustReach{Awaited: true}, `{"project":"web"}`, true},
	} {
		c.asked.Project = "web"
		spec := trustReachSpec(c.asked)
		if spec.DedupKey != "signature-trust/web" {
			t.Errorf("the key is %q, want signature-trust/web", spec.DedupKey)
		}
		if got, changed := spec.MergeArgs(json.RawMessage(c.waiting)); string(got) != c.want || changed != c.changed {
			t.Errorf("%+v into %s: %s, changed %v; want %s, %v", c.asked, c.waiting, got, changed, c.want, c.changed)
		}
	}
}

// goneStore is a store whose first hold of a batch does not find the signature gone: it was removed, or lost its state, meanwhile.
type goneStore struct {
	*fakeStore
	gone int64
}

func (g *goneStore) HoldTrust(ctx context.Context, tx meta.Tx, ids []int64) (map[int64]time.Time, error) {
	out, err := g.fakeStore.HoldTrust(ctx, tx, ids)
	delete(out, g.gone)
	g.gone = 0
	return out, err
}

// TestR_SIG_012_ASignatureThatWentLeavesTheBatch: a signature of a batch that went before the batch held it gets no row, and the others get
// theirs in the same transaction, judged once. Unit, milliseconds.
func TestR_SIG_012_ASignatureThatWentLeavesTheBatch(t *testing.T) {
	key, _ := ecdsaAnchor(t, 11, anchors.ScopeInstallation)
	g := &goneStore{fakeStore: newFake(), gone: 8}
	for _, id := range []int64{7, 8, 9} {
		g.sigs[id] = noKey(t, id, key, fmt.Sprint(id))
	}
	j := newJob(t, g.fakeStore, Options{})
	j.o.Store, j.o.DB = g, rollback{g.fakeStore}
	if err := j.RunTrust(context.Background(), &nopRun{}); err != nil {
		t.Fatal(err)
	}
	var got []int64
	for _, r := range g.trustRows {
		got = append(got, r.SignatureID)
	}
	if !slices.Equal(got, []int64{7, 9}) || len(g.batches) != 2 {
		t.Errorf("rows of %v after %d batches, want those of 7 and 9 after one of the missing and one of the older rows", got, len(g.batches))
	}
}

// TestR_SIG_020_ABlockOfAProjectsKeyCountsInEveryScope: a key of a project's anchor that verifies a signature adds its SHA-256 to the
// signature's identifiers, and its keyid where that names the same SHA-256; a block of one of them blocks the signature in every scope the
// same run judges it in, as the next run would from the stored identifiers. Any other keyid of a project's anchor joins nothing and matches
// no block, in no scope; the installation's anchors name their keys as they are written. Unit, milliseconds.
func TestR_SIG_020_ABlockOfAProjectsKeyCountsInEveryScope(t *testing.T) {
	key, project := ecdsaAnchor(t, 11, anchors.ScopeProject)
	sum := project.Parsed.Public[0].SHA256
	raw, err := hex.DecodeString(sum)
	if err != nil {
		t.Fatal(err)
	}
	ownID := "SHA256:" + base64.RawStdEncoding.EncodeToString(raw)
	signed := noKey(t, 1, key, "m")
	digest := sha256.Sum256([]byte("m"))
	signed.SignedDigest, signed.KeyIDs, signed.Evidence.Key.KeyID = digest[:], nil, ""
	named := func(a anchors.Anchor, id int64, scope, keyID string) anchors.Anchor {
		a.ID, a.Scope, a.Parsed = id, scope, &anchors.Parsed{Public: slices.Clone(a.Parsed.Public)}
		a.Parsed.Public[0].KeyID = keyID
		return a
	}
	inst := func(keyID string) []store.ScopedAnchor {
		return []store.ScopedAnchor{{Anchor: named(project, 10, anchors.ScopeInstallation, keyID)}}
	}
	for _, c := range []struct {
		name  string
		state signatures.State
		held  []store.ScopedAnchor
		// keyID is the keyid of the project's anchor, block the identifier blocked.
		keyID, block string
		want, ids    []string
	}{
		{"the key's own keyid, a valid signature the installation knows", signatures.StateValid, inst(""), ownID, ownID, []string{"blocked", "blocked"}, []string{ownID, sum}},
		{"the key's own keyid, one no key was known for", signatures.StateNoKey, inst(""), ownID, ownID, []string{"blocked", "blocked"}, []string{ownID, sum}},
		{"the key's own keyid, one the project's key alone verifies", signatures.StateNoKey, nil, ownID, ownID, []string{"blocked", "blocked"}, []string{ownID, sum}},
		{"another keyid, one the project's key alone verifies", signatures.StateNoKey, nil, testKeyID, testKeyID, []string{"untrusted", "internal"}, []string{sum}},
		{"another keyid, a valid signature the installation knows", signatures.StateValid, inst(""), testKeyID, testKeyID, []string{"internal", "internal"}, []string{sum}},
		{"another keyid, the key's hash blocked", signatures.StateNoKey, nil, testKeyID, sum, []string{"blocked", "blocked"}, []string{sum}},
		{"another keyid the installation's anchor writes too", signatures.StateNoKey, inst(testKeyID), testKeyID, testKeyID, []string{"blocked", "blocked"}, []string{testKeyID, sum}},
		{"a block of another key", signatures.StateValid, inst(""), ownID, "SHA256:other", []string{"internal", "internal"}, []string{ownID, sum}},
	} {
		sc := buildScopes(store.TrustMaterial{
			Epoch: 4, ProjectAnchors: true,
			Anchors: append(c.held, store.ScopedAnchor{Anchor: named(project, 11, anchors.ScopeProject, c.keyID), Project: "web"}),
			Blocks:  []trust.Block{{ID: 3, Kind: trust.BlockKeyID, Value: c.block}},
		}, scheme.Limits{}, slog.New(slog.DiscardHandler))
		signed.State = c.state
		d := decide(signed, sc, []string{"web"})
		var got []string
		for _, r := range d.rows {
			got = append(got, r.State)
		}
		slices.Sort(d.keyIDs)
		slices.Sort(c.ids)
		if !slices.Equal(got, c.want) || !slices.Equal(d.keyIDs, c.ids) {
			t.Errorf("%s: the rows are %q with the identifiers %q, want %q with %q", c.name, got, d.keyIDs, c.want, c.ids)
		}
	}
}
