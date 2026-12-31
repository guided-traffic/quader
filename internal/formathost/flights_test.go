package formathost

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"go.opentelemetry.io/otel/trace"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
)

// joinedLoad is a load of one key of a cache, and how many wait for the one in flight.
type joinedLoad struct {
	load    func(context.Context, func(context.Context) (string, error)) (string, error)
	waiters func() int
	kept    bool // the cache has a budget
}

func waitersOf[K comparable, V any](f *flights[K, V], k K) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if fl, ok := f.in[k]; ok {
		return fl.waiters
	}
	return 0
}

// joinedLoads are the caches whose loads are joined, each empty: readings and renditions, with a budget and without.
func joinedLoads(t *testing.T) map[string]joinedLoad {
	t.Helper()
	out := map[string]joinedLoad{}
	for name, budget := range map[string]int64{"with a budget": 8_000, "without a budget": 0} {
		rd, _ := newReadings(t, budget)
		rk := readingKey("shared")
		out["a reading "+name] = joinedLoad{
			kept: budget > 0, waiters: func() int { return waitersOf(&rd.(*readings).flights, rk) },
			load: func(ctx context.Context, call func(context.Context) (string, error)) (string, error) {
				return formats.LoadReading(ctx, rd, rk, func(ctx context.Context) (string, int64, error) {
					v, err := call(ctx)
					return v, 1, err
				})
			},
		}
		rn, err := NewRenditionCache(reg2(t), budget)
		if err != nil {
			t.Fatal(err)
		}
		nk := formats.RenditionKey{Repo: formats.RepoRef{ID: 1, Name: qr("k")}, Variant: "shared"}
		out["a rendition "+name] = joinedLoad{
			kept: budget > 0, waiters: func() int { return waitersOf(flightsOf(rn), nk) },
			load: func(ctx context.Context, call func(context.Context) (string, error)) (string, error) {
				b, err := rn.Load(ctx, nk, func(ctx context.Context) ([]byte, error) {
					v, err := call(ctx)
					return []byte(v), err
				})
				return string(b), err
			},
		}
	}
	return out
}

// TestR_ARCH_012_ACallerThatWaitedIsNotAnsweredWithAnothersRefusal: an error that is the loading request's own (errs.Own) answers that
// request alone, and a caller that waited loads for itself, whose value is kept; where every caller is refused, each gets its own refusal
// from its own load, one after the other and once each. Any other error is shared as before, from one load. The order is held by the
// waiters counted before the first load goes on. Microseconds, words.
func TestR_ARCH_012_ACallerThatWaitedIsNotAnsweredWithAnothersRefusal(t *testing.T) {
	type answer struct {
		v   string
		err error
	}
	refusal := func(who string) error { return errs.E(errs.Unavailable, errs.CodeContentUnavailable, who) }
	// run is one load that calls first, which holds until the others wait, and one load for each of others.
	run := func(l joinedLoad, first func() (string, error), others ...func() (string, error)) (answer, []answer) {
		in, release, led := make(chan struct{}), make(chan struct{}), make(chan answer, 1)
		go func() {
			v, err := l.load(t.Context(), func(context.Context) (string, error) { close(in); <-release; return first() })
			led <- answer{v, err}
		}()
		<-in
		out := make([]answer, len(others))
		var wg sync.WaitGroup
		for i, call := range others {
			wg.Go(func() {
				out[i].v, out[i].err = l.load(t.Context(), func(context.Context) (string, error) { return call() })
			})
		}
		for l.waiters() < len(others) {
			runtime.Gosched()
		}
		close(release)
		wg.Wait()
		return <-led, out
	}

	for name, l := range joinedLoads(t) {
		t.Run(name, func(t *testing.T) {
			// Shared: an error that is nobody's own.
			var calls atomic.Int32
			own := func() (string, error) { calls.Add(1); return "", refusal("a waiter") }
			led, waited := run(l, func() (string, error) { return "", refusal("the document") }, own)
			if led.err == nil || waited[0].err == nil || waited[0].err.Error() != led.err.Error() || calls.Load() != 0 {
				t.Errorf("an error of the document: %v and %v, %d loads of the caller that waited", led.err, waited[0].err, calls.Load())
			}

			// Every caller refused for a reason of its own.
			var running, most atomic.Int32
			ran := make([]atomic.Int32, 4)
			calls4 := make([]func() (string, error), 4)
			for i := range calls4 {
				calls4[i] = func() (string, error) {
					most.Store(max(most.Load(), running.Add(1)))
					defer running.Add(-1)
					runtime.Gosched()
					ran[i].Add(1)
					return "", errs.Own(refusal(string(rune('a' + i))))
				}
			}
			led, waited = run(l, func() (string, error) { return "", errs.Own(refusal("the first")) }, calls4...)
			if e, ok := errs.As(led.err); !ok || e.Detail != "the first" {
				t.Errorf("the first caller got %v", led.err)
			}
			for i, a := range waited {
				if e, ok := errs.As(a.err); !ok || e.Detail != string(rune('a'+i)) || ran[i].Load() != 1 {
					t.Errorf("caller %d got %v from %d loads, want its own refusal from one", i, a.err, ran[i].Load())
				}
			}
			if most.Load() != 1 {
				t.Errorf("%d loads of one key ran at once", most.Load())
			}

			// The first refused, the other served.
			led, waited = run(l, func() (string, error) { return "", errs.Own(refusal("the first")) }, func() (string, error) { return "the document", nil })
			if !errs.ContentLost(led.err) {
				t.Errorf("the refused caller got %q, %v", led.v, led.err)
			}
			if waited[0].err != nil || waited[0].v != "the document" {
				t.Errorf("the caller that waited got %q, %v", waited[0].v, waited[0].err)
			}
			again := false
			if v, err := l.load(t.Context(), func(context.Context) (string, error) { again = true; return "read again", nil }); err != nil || again == l.kept {
				t.Errorf("afterwards: %q, %v, loaded again: %t", v, err, again)
			}
		})
	}
}

// TestR_STOR_012_ACallerThatWaitedReadsItsOwnRequestID: the sentence of a file that cannot be read ends with the request ID of the answer
// it stands in, also for a caller that waited for the load that met it. Microseconds, words.
func TestR_STOR_012_ACallerThatWaitedReadsItsOwnRequestID(t *testing.T) {
	tracedAs := func(id string) context.Context {
		tid, err := trace.TraceIDFromHex(id)
		if err != nil {
			t.Fatal(err)
		}
		return trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: trace.SpanID{1}}))
	}
	first, second := strings.Repeat("a", 32), strings.Repeat("b", 32)
	for name, l := range joinedLoads(t) {
		t.Run(name, func(t *testing.T) {
			in, release := make(chan struct{}), make(chan struct{})
			lose := func(ctx context.Context) (string, error) {
				close(in)
				<-release
				return "", fmt.Errorf("the document: %w", items.Missing(ctx, errors.New("the object is gone")))
			}
			ask := func(id string) <-chan error {
				out := make(chan error, 1)
				go func() { _, err := l.load(tracedAs(id), lose); out <- err }()
				return out
			}
			led := ask(first)
			<-in
			waited := ask(second)
			for l.waiters() < 1 {
				runtime.Gosched()
			}
			close(release)
			for id, c := range map[string]<-chan error{first: led, second: waited} {
				if e, ok := errs.As(<-c); !ok || !errs.ContentLost(e) || !strings.HasSuffix(e.Detail, " (request ID "+id+").") {
					t.Errorf("the caller %s reads %v, want its own ID at the end", id, e)
				}
			}
		})
	}
}
