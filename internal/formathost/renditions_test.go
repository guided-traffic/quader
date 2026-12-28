package formathost

import (
	"bytes"
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_ARCH_012_ARenditionInFlightIsRenderedOnce holds Load of the rendition cache to Q-ARCH-1360: concurrent Loads of one key wait for
// the first render and share its document, which is stored when it fits an eighth of the budget and shared without being stored when it
// does not; an error is shared and not stored; a waiter whose leader's context ended renders under its own; a panicking render fails its
// waiters and panics in its own caller. A cache of no budget joins as well. Microseconds to milliseconds, documents of a few bytes to
// 1,100 bytes.
func TestR_ARCH_012_ARenditionInFlightIsRenderedOnce(t *testing.T) {
	ctx := context.Background()
	k := formats.RenditionKey{Repo: formats.RepoRef{ID: 1, Name: qr("k")}, Package: "p", Variant: "cut", Endpoint: "customers"}
	// joined starts n Loads of k whose render blocks until all n wait, and returns their documents and errors and the renders run.
	joined := func(t *testing.T, rc formats.RenditionCache, n int, doc []byte, err error) ([][]byte, []error, int32) {
		t.Helper()
		var renders atomic.Int32
		release := make(chan struct{})
		docs, fails := make([][]byte, n), make([]error, n)
		var wg sync.WaitGroup
		started := make(chan struct{}, n)
		for i := range n {
			wg.Go(func() {
				started <- struct{}{}
				docs[i], fails[i] = rc.Load(ctx, k, func(context.Context) ([]byte, error) {
					renders.Add(1)
					<-release
					return doc, err
				})
			})
		}
		for range n {
			<-started
		}
		waitFlights(t, rc, k, n-1)
		close(release)
		wg.Wait()
		return docs, fails, renders.Load()
	}

	rc, err := NewRenditionCache(reg2(t), 8_000)
	if err != nil {
		t.Fatal(err)
	}
	docs, errs1, renders := joined(t, rc, 8, []byte("the cut"), nil)
	for i := range docs {
		if errs1[i] != nil || string(docs[i]) != "the cut" {
			t.Fatalf("Load %d: %q %v", i, docs[i], errs1[i])
		}
	}
	if renders != 1 {
		t.Fatalf("eight concurrent Loads rendered %d times, want once", renders)
	}
	if b, ok := rc.Get(k); !ok || string(b) != "the cut" {
		t.Fatal("the shared document is not stored")
	}

	k = formats.RenditionKey{Repo: k.Repo, Package: "p", Variant: "big", Endpoint: "customers"}
	docs, _, renders = joined(t, rc, 4, bytes.Repeat([]byte("x"), 1_100), nil)
	if renders != 1 || len(docs[3]) != 1_100 {
		t.Fatalf("a document above the bound: %d renders, a waiter got %d bytes", renders, len(docs[3]))
	}
	if _, ok := rc.Get(k); ok {
		t.Fatal("a document above an eighth of the budget is stored")
	}

	k = formats.RenditionKey{Repo: k.Repo, Package: "p", Variant: "failing"}
	_, errs2, renders := joined(t, rc, 3, nil, errs.NotFoundBecause("no generation"))
	if renders != 1 || errs.KindOf(errs2[2]) != errs.NotFound {
		t.Fatalf("a failed render: %d renders, a waiter got %v", renders, errs2[2])
	}
	if _, ok := rc.Get(k); ok {
		t.Fatal("an error is stored")
	}

	// The leader's context ends: the waiter renders under its own.
	k = formats.RenditionKey{Repo: k.Repo, Package: "p", Variant: "cancelled"}
	lctx, cancel := context.WithCancel(ctx)
	inLeader := make(chan struct{})
	leaderDone := make(chan error, 1)
	go func() {
		_, err := rc.Load(lctx, k, func(ctx context.Context) ([]byte, error) {
			close(inLeader)
			<-ctx.Done()
			return nil, ctx.Err()
		})
		leaderDone <- err
	}()
	<-inLeader
	waiter := make(chan []byte, 1)
	go func() {
		b, _ := rc.Load(ctx, k, func(context.Context) ([]byte, error) { return []byte("the waiter's"), nil })
		waiter <- b
	}()
	waitFlights(t, rc, k, 1)
	cancel()
	if err := <-leaderDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("the leader: %v", err)
	}
	if b := <-waiter; string(b) != "the waiter's" {
		t.Fatalf("the waiter of a cancelled leader got %q", b)
	}

	// A render that panics.
	k = formats.RenditionKey{Repo: k.Repo, Package: "p", Variant: "panics"}
	inPanic := make(chan struct{})
	release := make(chan struct{})
	panicked := make(chan any, 1)
	go func() {
		defer func() { panicked <- recover() }()
		_, _ = rc.Load(ctx, k, func(context.Context) ([]byte, error) {
			close(inPanic)
			<-release
			panic("broken")
		})
	}()
	<-inPanic
	werr := make(chan error, 1)
	go func() {
		_, err := rc.Load(ctx, k, func(context.Context) ([]byte, error) { return nil, nil })
		werr <- err
	}()
	waitFlights(t, rc, k, 1)
	close(release)
	if p := <-panicked; p != "broken" {
		t.Fatalf("the leader's panic: %v", p)
	}
	if err := <-werr; err == nil {
		t.Fatal("a waiter of a panicking render got no error")
	}

	off, err := NewRenditionCache(reg2(t), 0)
	if err != nil {
		t.Fatal(err)
	}
	k = formats.RenditionKey{Repo: k.Repo, Package: "p", Variant: "off"}
	if _, _, renders := joined(t, off, 4, []byte("x"), nil); renders != 1 {
		t.Fatalf("a cache of no budget rendered %d times for four concurrent Loads", renders)
	}
}

// waitFlights waits until n Loads of k wait for the render in flight.
func waitFlights(t *testing.T, rc formats.RenditionCache, k formats.RenditionKey, n int) {
	t.Helper()
	f := flightsOf(rc)
	for {
		f.mu.Lock()
		fl, ok := f.in[k]
		w := 0
		if ok {
			w = fl.waiters
		}
		f.mu.Unlock()
		if ok && w >= n {
			return
		}
		select {
		case <-t.Context().Done():
			t.Fatal("the Loads did not wait")
		default:
		}
		runtime.Gosched()
	}
}

func flightsOf(rc formats.RenditionCache) *flights[formats.RenditionKey, []byte] {
	switch c := rc.(type) {
	case *renditions:
		return &c.flights
	case *missCache:
		return &c.flights
	}
	panic("not a rendition cache of this package")
}

// TestR_ARCH_012_TheBudgetEvictsTheLeastRecentlyUsedRendition: renditions past the budget evict the one read least recently, never one
// read since; a format whose keys are the digests of its inputs (Hex's signed resources, formats/hex.md Q-HEX-117) relies on it as its
// only bound. Microseconds, nine documents of 900 bytes in a budget of 8,000.
func TestR_ARCH_012_TheBudgetEvictsTheLeastRecentlyUsedRendition(t *testing.T) {
	rc, err := NewRenditionCache(reg2(t), 8_000)
	if err != nil {
		t.Fatal(err)
	}
	key := func(i int) formats.RenditionKey {
		return formats.RenditionKey{Repo: formats.RepoRef{ID: 1, Name: qr("k")}, Variant: "packages/p", Settings: string(rune('a' + i))}
	}
	doc := bytes.Repeat([]byte("x"), 900)
	for i := range 6 { // 6 × (900 + 256) = 6,936 bytes
		rc.Put(key(i), doc)
	}
	if _, ok := rc.Get(key(0)); !ok {
		t.Fatal("six renditions within the budget lost the first")
	}
	rc.Put(key(6), doc) // 8,092 bytes: the least recently read, key 1, goes
	if _, ok := rc.Get(key(1)); ok {
		t.Error("the least recently read rendition stayed past the budget")
	}
	for _, i := range []int{0, 6} {
		if _, ok := rc.Get(key(i)); !ok {
			t.Errorf("rendition %d, read or put since, was evicted", i)
		}
	}
}
