package formathost

import (
	"bytes"
	"container/list"
	"context"
	"errors"
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/guided-traffic/quader/internal/cache"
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
// only bound. Microseconds, seven documents of 700 bytes in a budget of 8,000.
func TestR_ARCH_012_TheBudgetEvictsTheLeastRecentlyUsedRendition(t *testing.T) {
	rc, err := NewRenditionCache(reg2(t), 8_000)
	if err != nil {
		t.Fatal(err)
	}
	key := func(i int) formats.RenditionKey {
		return formats.RenditionKey{Repo: formats.RepoRef{ID: 1, Name: qr("k")}, Variant: "packages/p", Settings: string(rune('a' + i))}
	}
	doc := bytes.Repeat([]byte("x"), 700)
	for i := range 6 { // 6 × (700 + 14 of the key + 600 of the entry) = 7,884 bytes
		rc.Put(key(i), doc)
	}
	if _, ok := rc.Get(key(0)); !ok {
		t.Fatal("six renditions within the budget lost the first")
	}
	rc.Put(key(6), doc) // 9,198 bytes: the least recently read, key 1, goes
	if _, ok := rc.Get(key(1)); ok {
		t.Error("the least recently read rendition stayed past the budget")
	}
	for _, i := range []int{0, 6} {
		if _, ok := rc.Get(key(i)); !ok {
			t.Errorf("rendition %d, read or put since, was evicted", i)
		}
	}
}

// weightOf is what the rendition cache of reg weighs.
func weightOf(t *testing.T, reg *cache.Registry) int64 {
	t.Helper()
	for _, s := range reg.Stats() {
		if s.Name == RenditionCacheName {
			return s.Bytes
		}
	}
	t.Fatal("the rendition cache is not registered")
	return 0
}

// entryBytes is what an entry of the rendition cache takes beside its document and its key's text: the key twice, in the map and in the entry,
// with the document's slice, the entry's weight and time, the list's element and the map's pointer to it, and 64 bytes for the map's spare
// room and the allocator's rounding.
const entryBytes = int64(2*unsafe.Sizeof(formats.RenditionKey{})+unsafe.Sizeof([]byte(nil))+unsafe.Sizeof(int64(0))+unsafe.Sizeof(time.Time{})+
	unsafe.Sizeof(list.Element{})+unsafe.Sizeof(&list.Element{})) + 64

// TestR_ARCH_018_ARenditionWeighsTheMemoryItTakes: a kept document weighs its slice's capacity, its key's text and entryBytes; one with more
// than a quarter of its memory unused is kept as a copy of its length, by Put and by Load, and the caller's slice stays as it was. The bound
// of an eighth of the budget is on the document's length. Unit tier, microseconds, one slice of 64 KiB.
func TestR_ARCH_018_ARenditionWeighsTheMemoryItTakes(t *testing.T) {
	k := formats.RenditionKey{Variant: "v"}
	const entry = 1 + entryBytes // the key's text and the entry
	kept := func(t *testing.T, budget int64, put func(formats.RenditionCache)) ([]byte, int64) {
		t.Helper()
		reg := reg2(t)
		rc, err := NewRenditionCache(reg, budget)
		if err != nil {
			t.Fatal(err)
		}
		put(rc)
		b, _ := rc.Get(k)
		return b, weightOf(t, reg)
	}

	roomy := append(make([]byte, 0, 64<<10), bytes.Repeat([]byte("x"), 1<<10)...)
	for name, put := range map[string]func(formats.RenditionCache){
		"Put": func(rc formats.RenditionCache) { rc.Put(k, roomy) },
		"Load": func(rc formats.RenditionCache) {
			b, err := rc.Load(t.Context(), k, func(context.Context) ([]byte, error) { return roomy, nil })
			if err != nil || &b[0] != &roomy[0] {
				t.Errorf("Load gave its caller another slice than the one rendered: %v", err)
			}
		},
	} {
		b, weight := kept(t, 1<<20, put)
		if !bytes.Equal(b, roomy) || cap(b) != len(b) {
			t.Errorf("%s: kept %d bytes in a slice of %d, want 1,024 in one of its length", name, len(b), cap(b))
		}
		if weight != 1<<10+entry {
			t.Errorf("%s: weighs %d, want %d", name, weight, 1<<10+entry)
		}
	}
	if len(roomy) != 1<<10 || cap(roomy) != 64<<10 {
		t.Errorf("the caller's slice is now %d of %d", len(roomy), cap(roomy))
	}

	for _, c := range []struct {
		name   string
		len    int
		copied bool
	}{
		{"an eighth unused", 896, false},
		{"a quarter unused", 768, false},
		{"more than a quarter unused", 767, true},
	} {
		doc := make([]byte, c.len, 1<<10)
		b, weight := kept(t, 1<<20, func(rc formats.RenditionCache) { rc.Put(k, doc) })
		want := 1<<10 + entry
		if c.copied {
			want = int64(c.len) + entry
		}
		if copied := &b[0] != &doc[0]; copied != c.copied || weight != want {
			t.Errorf("%s: copied %v, weighs %d, want %v and %d", c.name, copied, weight, c.copied, want)
		}
	}

	for size, want := range map[int]bool{1_000: true, 1_001: false} {
		if b, _ := kept(t, 8_000, func(rc formats.RenditionCache) { rc.Put(k, make([]byte, size)) }); (b != nil) != want {
			t.Errorf("a document of %d bytes in a budget of 8,000: kept %v, want %v", size, b != nil, want)
		}
	}
}

// TestR_ARCH_018_EveryTextOfARenditionsKeyWeighs: each text field of the key, those of the repository's reference included, adds its length,
// so a field added to the key cannot be left out of the weight. Unit tier, microseconds, no document.
func TestR_ARCH_018_EveryTextOfARenditionsKeyWeighs(t *testing.T) {
	const text = "seventeen letters"
	fields := 0
	var each func(k *formats.RenditionKey, v reflect.Value, name string)
	each = func(k *formats.RenditionKey, v reflect.Value, name string) {
		switch v.Kind() {
		case reflect.Struct:
			for i := range v.NumField() {
				each(k, v.Field(i), name+"."+v.Type().Field(i).Name)
			}
		case reflect.String:
			fields++
			v.SetString(text)
			reg := reg2(t)
			rc, err := NewRenditionCache(reg, 8_000)
			if err != nil {
				t.Fatal(err)
			}
			rc.Put(*k, nil)
			if got := weightOf(t, reg); got != int64(len(text))+entryBytes {
				t.Errorf("%s: an entry of a key with this text alone weighs %d, want %d", name, got, int64(len(text))+entryBytes)
			}
			v.SetString("")
		case reflect.Int, reflect.Int64: // no text
		default:
			t.Errorf("%s is a %s: say here and in the weight what it holds", name, v.Kind())
		}
	}
	var k formats.RenditionKey
	each(&k, reflect.ValueOf(&k).Elem(), "RenditionKey")
	if fields < 9 {
		t.Errorf("%d text fields found", fields)
	}
}
