package mirror

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// indexLister is a scripted discover.IndexLister over the fake lister: each index lists names whose plan is the lister's.
type indexLister struct {
	*fakeLister
	indexes []string
	names   map[string][]string
	notes   []string
	// read runs when an index is read; its error is the call's.
	read func(ctx context.Context, ix string) error
	// gets makes the read of an index send a request to an address of its upstream.
	gets bool

	mu    sync.Mutex
	reads []string
}

func (l *indexLister) MirrorIndexes(context.Context, discover.Upstream) (discover.Indexes, error) {
	out := discover.Indexes{Notes: l.notes}
	for _, ix := range l.indexes {
		out.List = append(out.List, discover.Index(ix))
	}
	return out, nil
}

func (l *indexLister) MirrorReadIndex(ctx context.Context, up discover.Upstream, ix discover.Index) (string, error) {
	if l.gets {
		if _, err := up.Get(ctx, up.Base().JoinPath(string(ix)), "", 0); err != nil {
			return "", err
		}
	}
	l.mu.Lock()
	l.reads = append(l.reads, string(ix))
	l.mu.Unlock()
	if l.read != nil {
		return "", l.read(ctx, string(ix))
	}
	return "", nil
}

func (l *indexLister) MirrorIndexNames(_ context.Context, _ discover.Upstream, ix discover.Index, after string, limit int) ([]string, error) {
	var out []string
	for _, n := range l.names[string(ix)] {
		if n > after && len(out) < limit {
			out = append(out, n)
		}
	}
	return out, nil
}

func (l *indexLister) MirrorIndexPlan(_ context.Context, _ discover.Upstream, _ discover.Index, name string) (discover.Plan, error) {
	l.fakeLister.mu.Lock()
	defer l.fakeLister.mu.Unlock()
	return l.plans[name], nil
}

// indexRig is a mirror of three indexes, one package each; the pages of names list all of them.
func indexRig(t *testing.T, settings string) (*rig, *indexLister) {
	t.Helper()
	g := newRig(t, nil, settings)
	g.lister.methods = []discover.Method{discover.MethodListing}
	l := &indexLister{fakeLister: g.lister, indexes: []string{"one", "two", "three"}, names: map[string][]string{"one": {"a"}, "two": {"b"}, "three": {"c"}}}
	g.host.indexed = l
	for _, n := range []string{"a", "b", "c"} {
		g.plan(n, "2.0.0", "1.0.0")
	}
	g.names("a", "b", "c")
	return g, l
}

// waitStored waits until the host holds a file.
func waitStored(t *testing.T, g *rig, path string) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !slices.Contains(g.host.stored(), path); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Errorf("%s is not stored: %v", path, g.host.stored())
			return
		}
	}
}

// TestR_REPO_053_ThePackagesOfAReadIndexAreStoredWhileTheNextOneIsRead: the pass stores the packages of the first index while it reads
// the second, and of the second while it reads the third; what depends on every index waits for the last: no name is pending and no page
// of names is asked for before it. The sweep then finds the early files present, sends no second fill, and its counts are those of a pass
// without a head start. Milliseconds, three packages of two versions.
func TestR_REPO_053_ThePackagesOfAReadIndexAreStoredWhileTheNextOneIsRead(t *testing.T) {
	g, l := indexRig(t, `{"concurrency":2}`)
	l.notes = []string{"suite_unavailable: testing"}
	l.read = func(_ context.Context, ix string) error {
		if before := map[string]string{"two": "a", "three": "b"}[ix]; before != "" {
			waitStored(t, g, before+"/-/1.0.0.tgz")
		}
		if n := g.store.names(rigRepoID); len(n) != 0 {
			t.Errorf("names are pending while index %s is read: %v", ix, n)
		}
		g.lister.mu.Lock()
		defer g.lister.mu.Unlock()
		if g.lister.namesCalls != 0 {
			t.Errorf("a page of names was asked for while index %s is read", ix)
		}
		return nil
	}
	res, err := g.run()
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, "the order of the reads", l.reads, "one", "two", "three")
	mustContain(t, "the progress", g.store.progress, "0/3", "1/3", "2/3", "0/0")
	mustEqual(t, "packages", res.get("packages"), any(float64(3)))
	mustEqual(t, "itemsStored", res.get("itemsStored"), any(float64(6)))
	mustEqual(t, "bytesStored", res.get("bytesStored"), any(float64(600)))
	mustEqual(t, "discoveryComplete", res.get("discoveryComplete"), any(false))
	mustEqual(t, "the note", strings.Contains(string(g.store.lastPass[rigRepoID]), "suite_unavailable: testing"), true)
	for path, n := range g.host.perPath {
		if n != 1 {
			t.Errorf("%s was filled %d times", path, n)
		}
	}
	n, err := g.reg.Gather()
	if err != nil || !slices.ContainsFunc(n, func(f *dto.MetricFamily) bool { return f.GetName() == MetricFirstItem && len(f.GetMetric()) == 1 }) {
		t.Errorf("the time to the first artifact is not recorded: %v", err)
	}
}

// TestR_REPO_053_AFailureOfTheHeadStartIsLeftToTheSweep: a file that fails while the indexes are read is no failed attempt; the sweep asks
// for it again and its failure is the one that counts. Milliseconds.
func TestR_REPO_053_AFailureOfTheHeadStartIsLeftToTheSweep(t *testing.T) {
	g, l := indexRig(t, `{"concurrency":2}`)
	tried := make(chan struct{})
	g.host.fill = func(it discover.Item, call int) (FillResult, error) {
		if strings.HasPrefix(it.Path, "a/") && call == 1 {
			if it.Version == "1.0.0" {
				close(tried)
			}
			return FillResult{}, errors.New("reset")
		}
		return FillResult{Bytes: it.Size}, nil
	}
	l.read = func(_ context.Context, ix string) error {
		if ix == "two" {
			<-tried
		}
		return nil
	}
	res, err := g.run()
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, "outcome", res.get("outcome"), any(OutcomeComplete))
	mustEqual(t, "packagesFailed", res.get("packagesFailed"), any(float64(0)))
	mustEqual(t, "itemsStored", res.get("itemsStored"), any(float64(6)))
	if slices.Contains(g.store.writes, "failed") {
		t.Errorf("the head start recorded a failure: %v", g.store.writes)
	}
}

// TestR_REPO_053_APassStoppedWhileItReadsItsIndexesKeepsWhatItStored: a pause ends the read of the index in progress through its context,
// the pass stays with the files it stored and their count, and its next attempt makes the step again and completes it. Milliseconds.
//
// The pause waits until the read of index two is in progress: set earlier, the reader meets it before that read, and the read that
// waits for the pause's end would then be the next attempt's, which no pause ends (unit run 50990511706 hung there).
func TestR_REPO_053_APassStoppedWhileItReadsItsIndexesKeepsWhatItStored(t *testing.T) {
	g, l := indexRig(t, `{"concurrency":1}`)
	l.names["one"] = []string{"a", "b"}
	reading := make(chan struct{})
	g.host.fill = func(it discover.Item, _ int) (FillResult, error) {
		if it.Path == "a/-/1.0.0.tgz" {
			select {
			case <-reading:
			case <-time.After(10 * time.Second):
				t.Error("index two is not read while the package a is stored")
			}
			g.update(nil, `{"concurrency":1,"paused":true}`) // met before the package b
		}
		return FillResult{Bytes: it.Size}, nil
	}
	first := true
	l.read = func(ctx context.Context, ix string) error {
		if ix != "two" || !first {
			return nil
		}
		first = false
		close(reading)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Second):
			t.Error("the pause did not end the read of index two")
			return errors.New("not ended by the pause")
		}
	}
	if _, err := g.run(); err != nil {
		t.Fatal(err)
	}
	st := g.store.state(rigRepoID)
	if st.PassStartedAt.IsZero() || st.PassItemsStored != 2 || st.PassNames != 0 {
		t.Fatalf("after the pause: %+v", st)
	}
	g.host.fill = nil
	g.update(nil, `{"concurrency":1}`)
	res, err := g.run()
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, "itemsStored of the whole pass", res.get("itemsStored"), any(float64(6)))
	mustContain(t, "the reads", l.reads, "one", "two", "one", "two", "three")
}

// TestR_REPO_051_AVersionBoundWaitsForEveryIndex: which versions the bound keeps shows only when every index is read, so nothing is stored
// before. Milliseconds.
func TestR_REPO_051_AVersionBoundWaitsForEveryIndex(t *testing.T) {
	g, l := indexRig(t, `{"concurrency":2,"maxVersionsPerPackage":1}`)
	l.read = func(_ context.Context, ix string) error {
		if ix != "one" {
			time.Sleep(5 * time.Millisecond)
		}
		if got := g.host.stored(); len(got) != 0 {
			t.Errorf("stored while index %s is read: %v", ix, got)
		}
		return nil
	}
	res, err := g.run()
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, "itemsStored", res.get("itemsStored"), any(float64(3)))
}

// steadyLedger counts what is held at once, own what of it the run holds itself and not a step of it; a pass charges it from several
// goroutines.
type steadyLedger struct{ held, own atomic.Int64 }

func (l *steadyLedger) ChargeWork(_ context.Context, n int64) (func(), error) {
	l.held.Add(n)
	l.own.Add(n)
	return func() { l.held.Add(-n); l.own.Add(-n) }, nil
}

func (l *steadyLedger) ChargeScope() (workmem.Charger, func()) { return ledgerStep{l}, func() {} }

// ledgerStep is a step of a [steadyLedger]; what it holds is given back by whoever charged it.
type ledgerStep struct{ of *steadyLedger }

func (s ledgerStep) ChargeWork(_ context.Context, n int64) (func(), error) {
	s.of.held.Add(n)
	return func() { s.of.held.Add(-n) }, nil
}

func (s ledgerStep) ChargeScope() (workmem.Charger, func()) { return s, func() {} }

// TestR_ARCH_005_TheIndexStepHoldsWhatItReadLast (Q-ARCH-192350): the answer an index is read from stays charged after its request ended,
// while the index is parsed, the next request gives it back, and the end of the step the last; the run itself holds none of it, since the
// head start's steps run beside. Milliseconds, three indexes; a charge is a number.
func TestR_ARCH_005_TheIndexStepHoldsWhatItReadLast(t *testing.T) {
	g, l := indexRig(t, `{"concurrency":2}`)
	ledger := &steadyLedger{}
	g.host.answer = func(ctx context.Context) error {
		if n := ledger.held.Load(); n != 0 {
			t.Errorf("%d bytes held while the next answer is waited for", n)
		}
		return workmem.Hold(ctx, 10)
	}
	l.gets = true
	l.read = func(_ context.Context, ix string) error {
		if n, own := ledger.held.Load(), ledger.own.Load(); n != 10 || own != 0 {
			t.Errorf("%d bytes held while index %s is parsed, %d by the run itself; want its 10 and 0", n, ix, own)
		}
		return nil
	}
	args, _ := json.Marshal(PassArgs{Repository: qr("npm-mirror"), RepositoryID: rigRepoID})
	if err := g.eng.RunPass(workmem.With(t.Context(), ledger), "00000000-0000-0000-0000-000000000001", args, &result{}); err != nil {
		t.Fatal(err)
	}
	if n := ledger.held.Load(); n != 0 || len(l.reads) != 3 {
		t.Errorf("%d bytes held after the pass of %v", n, l.reads)
	}
}
