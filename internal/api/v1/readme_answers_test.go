package v1

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
)

// R-API-029, Q-API-167: a README answer is rendered once per tag and replica. Two requests in a row render once, ten concurrent
// misses of another tag render once and all get its answer; a different tag renders on its own. Bytes, milliseconds.
func TestR_API_029_AReadmeIsRenderedOncePerTag(t *testing.T) {
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := NewReadmeAnswers(reg)
	var renders atomic.Int32
	render := func(body string, wait <-chan struct{}) func() []byte {
		return func() []byte {
			renders.Add(1)
			if wait != nil {
				<-wait
			}
			return []byte(body)
		}
	}
	for range 2 {
		if got := string(a.answer(`"t1"`, render("one", nil))); got != "one" {
			t.Fatalf("the answer is %q", got)
		}
	}
	if n := renders.Load(); n != 1 {
		t.Fatalf("two requests rendered %d times, want 1", n)
	}

	release := make(chan struct{})
	var wg sync.WaitGroup
	got := make([]string, 10)
	for i := range got {
		wg.Go(func() { got[i] = string(a.answer(`"t2"`, render("two", release))) })
	}
	time.Sleep(20 * time.Millisecond) // the waiters join the first miss's flight
	close(release)
	wg.Wait()
	for i, g := range got {
		if g != "two" {
			t.Fatalf("request %d got %q", i, g)
		}
	}
	if n := renders.Load(); n != 2 {
		t.Fatalf("ten concurrent misses rendered %d times, want 1", n-1)
	}
	if string(a.answer(`"t3"`, render("three", nil))) != "three" || renders.Load() != 3 {
		t.Fatal("another tag was not rendered on its own")
	}
	var none *ReadmeAnswers
	if string(none.answer(`"t1"`, render("four", nil))) != "four" || renders.Load() != 4 {
		t.Fatal("without the cache the request did not render")
	}
}
