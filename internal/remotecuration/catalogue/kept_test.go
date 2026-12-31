package catalogue

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_008_AKeptDocumentIsReadOnceAndRevalidated holds the catalogue's kept documents to Q-CUR-296: the first call reads the document
// without validators and keeps what the format parsed; a call within the period sends nothing; after it the document is read with the
// validators of the kept form, a 304 keeps the form without parsing it again and a 200 replaces it; a 404 forgets it; a form above a
// quarter of cache_bytes, or any with cache_bytes 0, is answered and not kept; calls that find a read running wait for it. A fake read
// in process; milliseconds, documents of a few bytes.
func TestR_CUR_008_AKeptDocumentIsReadOnceAndRevalidated(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	type upstream struct {
		sent    []discover.Validators
		answer  discover.KeepAnswer
		parses  int
		keeper  *keptDocuments
		now     time.Time
		setting Settings
	}
	newUpstream := func(st Settings) *upstream {
		u := &upstream{now: t0, setting: st}
		u.keeper = newKeptDocuments(func() time.Time { return u.now }, func() Settings { return u.setting })
		return u
	}
	keep := func(u *upstream) (any, bool, error) {
		return u.keeper.Keep(ctx, "7\x00https://charts.example/\x00index.yaml\x00", func(_ context.Context, v discover.Validators) (discover.KeepAnswer, error) {
			u.sent = append(u.sent, v)
			return u.answer, nil
		}, func(_ context.Context, doc []byte) (any, int64, error) {
			u.parses++
			return string(doc), int64(len(doc)), nil
		})
	}
	first := discover.Validators{ETag: `"1"`, LastModified: "Fri, 18 Dec 2026 22:56:06 GMT"}

	t.Run("R-CUR-008 read once, then within the period from the kept form, then revalidated", func(t *testing.T) {
		u := newUpstream(defaults())
		u.answer = discover.KeepAnswer{Doc: []byte("one"), Found: true, Validators: first}
		for range 2 {
			if v, found, err := keep(u); err != nil || !found || v != "one" {
				t.Fatalf("Keep = %v %v %v, want the parsed form", v, found, err)
			}
		}
		if len(u.sent) != 1 || u.sent[0] != (discover.Validators{}) || u.parses != 1 {
			t.Fatalf("two calls within the period sent %+v and parsed %d times, want one read without validators", u.sent, u.parses)
		}
		u.now = t0.Add(301 * time.Second)
		u.answer = discover.KeepAnswer{Found: true, Unchanged: true}
		if v, found, err := keep(u); err != nil || !found || v != "one" || len(u.sent) != 2 || u.sent[1] != first || u.parses != 1 {
			t.Fatalf("after the period: %v %v %v, sent %+v, %d parses; want the kept form, one conditional read and no parse", v, found, err, u.sent, u.parses)
		}
		if _, _, _ = keep(u); len(u.sent) != 2 {
			t.Fatalf("a 304 did not start a new period: sent %+v", u.sent)
		}
		u.now = t0.Add(602 * time.Second)
		second := discover.Validators{ETag: `"2"`}
		u.answer = discover.KeepAnswer{Doc: []byte("two"), Found: true, Validators: second}
		if v, _, err := keep(u); err != nil || v != "two" || u.parses != 2 {
			t.Fatalf("a changed document: %v %v, %d parses; want it parsed again", v, err, u.parses)
		}
		u.now = t0.Add(903 * time.Second)
		u.answer = discover.KeepAnswer{}
		if v, found, err := keep(u); err != nil || found || v != nil || u.sent[3] != second {
			t.Fatalf("a document gone: %v %v %v, sent %+v; want not found after a read with the second validators", v, found, err, u.sent)
		}
		u.answer = discover.KeepAnswer{Doc: []byte("three"), Found: true}
		if _, _, err := keep(u); err != nil || u.sent[4] != (discover.Validators{}) {
			t.Fatalf("after a 404 the read sent %+v, %v; want no validators", u.sent[4], err)
		}
	})

	t.Run("R-CUR-008 a form above a quarter of the bytes, or with no bytes, is answered and not kept", func(t *testing.T) {
		for _, bytes := range []int64{64, 0} {
			st := defaults()
			st.CacheBytes = bytes
			u := newUpstream(st)
			u.answer = discover.KeepAnswer{Doc: []byte("a form of more than sixteen bytes"), Found: true, Validators: first}
			for range 2 {
				if v, found, err := keep(u); err != nil || !found || v != "a form of more than sixteen bytes" {
					t.Fatalf("cache_bytes %d: %v %v %v", bytes, v, found, err)
				}
			}
			if len(u.sent) != 2 || u.sent[1] != (discover.Validators{}) {
				t.Errorf("cache_bytes %d: sent %+v, want two reads without validators", bytes, u.sent)
			}
		}
	})

	t.Run("R-CUR-008 calls that find a read running wait for it", func(t *testing.T) {
		k := newKeptDocuments(func() time.Time { return t0 }, defaults)
		release := make(chan struct{})
		var reads atomic.Int32
		read := func(context.Context, discover.Validators) (discover.KeepAnswer, error) {
			reads.Add(1)
			<-release
			return discover.KeepAnswer{Doc: []byte("one"), Found: true}, nil
		}
		parse := func(_ context.Context, doc []byte) (any, int64, error) { return string(doc), 3, nil }
		var wg sync.WaitGroup
		got := make([]any, 5)
		for i := range got {
			wg.Go(func() { got[i], _, _ = k.Keep(ctx, "key", read, parse) })
		}
		time.Sleep(20 * time.Millisecond)
		close(release)
		wg.Wait()
		for i, v := range got {
			if v != "one" {
				t.Errorf("call %d got %v", i, v)
			}
		}
		if n := reads.Load(); n != 1 {
			t.Errorf("five calls read %d times, want once", n)
		}
	})
}

// keepLender lends upstreams that record whether the call was lent the keeper, and whether it was lent as withheld.
type keepLender struct {
	mu              sync.Mutex
	keeps, withheld []bool
}

func (l *keepLender) Lend(_ context.Context, _ Target, o Lend) (discover.Upstream, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.keeps, l.withheld = append(l.keeps, o.Keep != nil), append(l.withheld, o.Withheld)
	return &fakeUpstream{spend: o.Spend}, nil
}

// TestR_CUR_008_ACallTheGuardWithholdsIsLentNoKeptDocument: a lookup the search guard withholds answers from what the repository holds,
// so it is lent no keeper, whose forms are the upstream's answers (Q-CUR-296), and marked as withheld, so that no note of a folder answers it
// (Q-CUR-18550); a lookup the guard passes is lent the engine's. A fake format
// and a fake upstream in process; milliseconds, no data.
func TestR_CUR_008_ACallTheGuardWithholdsIsLentNoKeptDocument(t *testing.T) {
	ctx := context.Background()
	tgt := Target{RepoID: 7, Repo: "it/helm-remote", Format: "helm", Upstream: "https://charts.example/"}
	l := &keepLender{}
	e, err := New(Options{
		Catalogues: func(string) (discover.Catalogue, bool) { return &fakeCatalogue{}, true },
		Lender:     l, Settings: defaults, Now: time.Now,
		Withheld: func(_ context.Context, _ int64, term string) (bool, error) { return term == "secret-chart", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Package(ctx, tgt, "secret-chart", discover.VersionsRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Package(ctx, tgt, "podinfo", discover.VersionsRequest{}); err != nil {
		t.Fatal(err)
	}
	if len(l.keeps) != 2 || l.keeps[0] || !l.keeps[1] {
		t.Errorf("the calls were lent a keeper %v, want the withheld lookup none and the passed one the engine's", l.keeps)
	}
	if !slices.Equal(l.withheld, []bool{true, false}) {
		t.Errorf("the calls were lent as withheld %v, want the withheld lookup alone", l.withheld)
	}
}

// TestR_CUR_008_AGatheredListIsKeptAndReadOnWhereItStopped holds the keeper's lists to Q-CUR-299: a whole list is answered within the
// period without a step; a step the budget stops keeps its part, and the next step goes on from it; after the period the list is read
// again from its first page, and while that read is stopped the list's last whole form is answered beside the error; a list the
// upstream no longer has is forgotten. A fake list of pages in process; microseconds, a few bytes.
func TestR_CUR_008_AGatheredListIsKeptAndReadOnWhereItStopped(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	now := t0
	k := newKeptDocuments(func() time.Time { return now }, defaults)
	stop := errs.E(errs.RateLimited, errs.CodeCatalogueBudgetExhausted, "the budget is spent")
	const pages = 5
	var froms []int // the pages each step found read
	budget, found := 0, true
	step := func(_ context.Context, from any) (discover.Gathered, error) {
		read, _ := from.([]int)
		froms = append(froms, len(read))
		if !found {
			return discover.Gathered{}, nil
		}
		read = slices.Clip(read)
		for len(read) < pages {
			if budget == 0 {
				return discover.Gathered{V: read, Size: int64(len(read)), Found: len(read) > 0}, stop
			}
			budget--
			read = append(read, len(read)+1)
		}
		return discover.Gathered{V: read, Size: pages, Whole: true, Found: true}, nil
	}
	gather := func() (discover.Gathered, error) {
		return k.Gather(ctx, "7\x00https://ghcr.io/\x00gather\x00oci-tags\x00a/b", step)
	}

	budget = 2
	if g, err := gather(); code(err) != errs.CodeCatalogueBudgetExhausted || g.Whole || len(g.V.([]int)) != 2 {
		t.Fatalf("a read the budget stops: %+v %v, want its part of 2 pages and the budget's error", g, err)
	}
	budget = 10
	if g, err := gather(); err != nil || !g.Whole || len(g.V.([]int)) != pages || budget != 7 {
		t.Fatalf("the next read: %+v %v with %d of 10 left, want it whole after 3 more pages", g, err, budget)
	}
	if g, err := gather(); err != nil || !g.Whole || len(froms) != 2 {
		t.Fatalf("within the period: %+v %v after %d steps, want the whole form and no step", g, err, len(froms))
	}
	now = t0.Add(301 * time.Second)
	budget = 1
	if g, err := gather(); code(err) != errs.CodeCatalogueBudgetExhausted || !g.Whole || len(g.V.([]int)) != pages || froms[2] != 0 {
		t.Fatalf("a stopped read after the period: %+v %v, steps from %v; want the last whole form, read again from the first page", g, err, froms)
	}
	budget = 10
	if g, err := gather(); err != nil || !g.Whole || froms[3] != 1 || budget != 6 {
		t.Fatalf("its next read: %+v %v, steps from %v; want it to go on at the second page", g, err, froms)
	}
	now = t0.Add(602 * time.Second)
	found = false
	if g, err := gather(); err != nil || g.Found {
		t.Fatalf("a list gone: %+v %v, want not found", g, err)
	}
	found = true
	if _, _ = gather(); froms[len(froms)-1] != 0 {
		t.Fatalf("after a list was gone the read started at page %d, want the first", froms[len(froms)-1]+1)
	}
}

// TestR_CUR_008_AReadThatPanicsLeavesItsKeyFree: a read of a document or a step of a list that panics ends for whoever waits for it, who
// reads for itself, and for the next call of the key; the panic stays its own call's. In process, channels only; milliseconds.
func TestR_CUR_008_AReadThatPanicsLeavesItsKeyFree(t *testing.T) {
	calls := map[string]func(k *keptDocuments, ctx context.Context, work func()) error{
		"a document": func(k *keptDocuments, ctx context.Context, work func()) error {
			_, _, err := k.Keep(ctx, "key", func(context.Context, discover.Validators) (discover.KeepAnswer, error) {
				work()
				return discover.KeepAnswer{Doc: []byte("one"), Found: true}, nil
			}, func(_ context.Context, doc []byte) (any, int64, error) { return string(doc), 3, nil })
			return err
		},
		"a list": func(k *keptDocuments, ctx context.Context, work func()) error {
			_, err := k.Gather(ctx, "key", func(context.Context, any) (discover.Gathered, error) {
				work()
				return discover.Gathered{V: 1, Size: 1, Whole: true, Found: true}, nil
			})
			return err
		},
	}
	for name, call := range calls {
		t.Run("R-CUR-008 "+name, func(t *testing.T) {
			k := newKeptDocuments(time.Now, defaults)
			leads, asks := make(chan struct{}), make(chan struct{})
			waiter := make(chan error, 1)
			go func() {
				<-leads
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				close(asks)
				waiter <- call(k, ctx, func() {})
			}()
			func() {
				defer func() {
					if p := recover(); p != "a bug" {
						t.Errorf("the call that panicked: %v, want its panic", p)
					}
				}()
				_ = call(k, context.Background(), func() { close(leads); <-asks; panic("a bug") })
			}()
			if err := <-waiter; err != nil {
				t.Errorf("the call beside it: %v, want an answer of its own", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := call(k, ctx, func() {}); err != nil {
				t.Errorf("the next call: %v, want an answer", err)
			}
		})
	}
}
