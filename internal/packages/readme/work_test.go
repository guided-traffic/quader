package readme

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type mapStore struct {
	mu sync.Mutex
	m  map[string]Result
}

func newMapStore() *mapStore { return &mapStore{m: map[string]Result{}} }

func (s *mapStore) Get(k string) (Result, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.m[k]
	return r, ok
}

func (s *mapStore) Set(k string, r Result) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[k] = r
}

func (s *mapStore) wait(t *testing.T, k, html string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if r, ok := s.Get(k); ok && r.HTML == html {
			return
		}
	}
	t.Fatalf("the store never held %q under the key", html)
}

func fallbackOf(s string) func() Result {
	return func() Result { return Result{HTML: "plain " + s, Truncated: true} }
}

// job is a rendering that counts its runs and, with a gate, waits for it before it ends.
func job(runs *atomic.Int32, html string, gate <-chan struct{}) func() Result {
	return func() Result {
		runs.Add(1)
		if gate != nil {
			<-gate
		}
		return Result{HTML: html}
	}
}

// TestR_UI_008_KnownSlowShapesAreNotRendered: every shape that costs goldmark time growing with its square is refused before goldmark
// runs, at 64 KiB (an eighth of the default source bound), and answers the escaped text; ordinary Markdown of the default bound's size
// stays far below the bound. Kilobytes, milliseconds.
func TestR_UI_008_KnownSlowShapesAreNotRendered(t *testing.T) {
	r := renderer(t)
	for _, shape := range []string{"[a](", "![a](", "[a](<x ", "> ", ">\t", "1. ", "1) ", "- > ", "*a_", "a_*", "~a* ", "* * a"} {
		src := strings.Repeat(shape, (64<<10)/len(shape))
		if c := shapeCost(src); c <= maxShapeCost {
			t.Errorf("%q: the estimate %d is within the bound %d", shape, c, maxShapeCost)
			continue
		}
		if res := r.Render(src); !res.Truncated || res.HTML != plain(src) {
			t.Errorf("%q was rendered: truncated=%v", shape, res.Truncated)
		}
	}
	ordinary := strings.Repeat("# A `module_name` heading\n\nSee [the guide](https://example.com/docs/guide.html \"Guide\") and "+
		"*this* or **that** or _snake_case_names_ and ~~gone~~, <https://example.com>.\n\n"+
		"- one\n  - two with [a link](../x.md)\n    - three `code`\n1. first\n2. second\n\n"+
		"> a quote\n> > nested *em*\n\n| a | b |\n|---|---|\n| `x_y` | *z* |\n\n```go\nx := *p * 2 // [a](b\n```\n\n", 1700)
	if len(ordinary) < 512<<10 {
		t.Fatalf("the ordinary source has %d bytes", len(ordinary))
	}
	if c := shapeCost(ordinary); c*20 > maxShapeCost {
		t.Fatalf("ordinary Markdown of %d bytes is estimated at %d, more than a twentieth of the bound %d", len(ordinary), c, maxShapeCost)
	}
}

// TestR_UI_008_ARenderingOverItsTimeKeepsItsSlot: a rendering the caller stopped waiting for holds its slot until it ends, so a replica
// runs no more renderings than it has slots; a caller who finds no slot within the limit gets the fallback and starts nothing, and that
// fallback is not kept. Milliseconds.
func TestR_UI_008_ARenderingOverItsTimeKeepsItsSlot(t *testing.T) {
	store := newMapStore()
	w := NewWork(WorkOptions{Slots: 1, Store: store})
	var runs atomic.Int32
	gate := make(chan struct{})
	if got := w.bounded("slow", 20*time.Millisecond, fallbackOf("slow"), job(&runs, "slow", gate)); got.HTML != "plain slow" || !got.Truncated {
		t.Fatalf("the caller of a slow rendering got %+v", got)
	}
	if got := w.bounded("other", 20*time.Millisecond, fallbackOf("other"), job(&runs, "other", nil)); got.HTML != "plain other" {
		t.Fatalf("a caller without a slot got %+v", got)
	}
	if n := runs.Load(); n != 1 {
		t.Fatalf("%d renderings ran with one slot", n)
	}
	if _, ok := store.Get("other"); ok {
		t.Fatal("the fallback of a caller without a slot was kept")
	}
	close(gate)
	store.wait(t, "slow", "slow")
	if got := w.bounded("other", time.Second, fallbackOf("other"), job(&runs, "other", nil)); got.HTML != "other" {
		t.Fatalf("the freed slot did not render: %+v", got)
	}
}

// TestR_UI_008_OneInputIsRenderedOnce: the same input is rendered once per Store's life, ten concurrent callers share one rendering, and a
// rendering over its time is remembered by its fallback until its own result replaces it, so the same bytes never cost twice at once.
// Milliseconds.
func TestR_UI_008_OneInputIsRenderedOnce(t *testing.T) {
	store := newMapStore()
	w := NewWork(WorkOptions{Slots: 2, Store: store})
	var runs atomic.Int32
	for range 2 {
		if got := w.bounded("a", time.Second, fallbackOf("a"), job(&runs, "a", nil)); got.HTML != "a" {
			t.Fatalf("got %+v", got)
		}
	}
	if n := runs.Load(); n != 1 {
		t.Fatalf("two calls rendered %d times", n)
	}

	gate := make(chan struct{})
	var wg sync.WaitGroup
	got := make([]string, 10)
	for i := range got {
		wg.Go(func() { got[i] = w.bounded("b", 5*time.Second, fallbackOf("b"), job(&runs, "b", gate)).HTML })
	}
	time.Sleep(20 * time.Millisecond) // the callers join the first one's flight
	close(gate)
	wg.Wait()
	for i, g := range got {
		if g != "b" {
			t.Fatalf("caller %d got %q", i, g)
		}
	}
	if n := runs.Load(); n != 2 {
		t.Fatalf("ten concurrent callers rendered %d times", n-1)
	}

	slow := make(chan struct{})
	if got := w.bounded("c", 20*time.Millisecond, fallbackOf("c"), job(&runs, "c", slow)); got.HTML != "plain c" {
		t.Fatalf("got %+v", got)
	}
	if got := w.bounded("c", time.Second, fallbackOf("c"), job(&runs, "c", nil)); got.HTML != "plain c" || runs.Load() != 3 {
		t.Fatalf("the second caller got %+v after %d renderings", got, runs.Load())
	}
	close(slow)
	store.wait(t, "c", "c")
	if got := w.bounded("c", time.Second, fallbackOf("c"), job(&runs, "c", nil)); got.HTML != "c" || runs.Load() != 3 {
		t.Fatalf("after the rendering ended the caller got %+v after %d renderings", got, runs.Load())
	}
}

// TestR_UI_008_TheKeyNamesWhatDecidesTheOutput: a renderer keeps its Markdown, its upstream HTML and its sanitized HTML apart and keeps
// nothing of a rendering whose links are the caller's unless the caller names them, apart per name; two renderers of other policies share a Work and not their results. Bytes.
func TestR_UI_008_TheKeyNamesWhatDecidesTheOutput(t *testing.T) {
	store := newMapStore()
	work := NewWork(WorkOptions{Store: store})
	plainR, err := New(Options{MaxSourceBytes: 1 << 10, Work: work})
	if err != nil {
		t.Fatal(err)
	}
	images, err := New(Options{MaxSourceBytes: 1 << 10, Work: work, ImageOrigins: []string{"https://img.example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	src := `<img src="https://img.example.com/a.png" alt="a">`
	md, html, clean := plainR.Render(src), plainR.RenderHTML(src), plainR.SanitizeHTML(src)
	if len(store.m) != 3 || md.ExternalImagesBlocked != 1 || html.ExternalImagesBlocked != 1 || clean == "" {
		t.Fatalf("%d kept; %+v %+v %q", len(store.m), md, html, clean)
	}
	if got := images.Render(src); got.ExternalImagesBlocked != 0 || !strings.Contains(got.HTML, "<img") || len(store.m) != 4 {
		t.Fatalf("the other policy got %+v with %d kept", got, len(store.m))
	}
	plainR.RenderLinked("[x](y.md)", func(string) (string, bool) { return "z", true }, nil)
	if len(store.m) != 4 {
		t.Fatal("a rendering with the caller's links was kept")
	}
	calls := 0
	page := func(h string) (string, bool) { calls++; return h, h == "#a" }
	const linked = `<a href="#a">a</a><a href="#b">b</a>`
	plainR.SanitizeHTMLLinked(linked, page, "")
	first := plainR.SanitizeHTMLLinked(linked, page, "page/1")
	again := plainR.SanitizeHTMLLinked(linked, page, "page/1")
	plainR.SanitizeHTMLLinked(linked, page, "page/2")
	if len(store.m) != 6 || calls != 6 || again != first || !strings.Contains(first, `href="#a"`) || strings.Contains(first, `#b`) {
		t.Fatalf("named links: %d kept, %d calls, %q then %q", len(store.m), calls, first, again)
	}
	cut := plainR.Render(strings.Repeat("a", 2<<10))
	if again := plainR.Render(strings.Repeat("a", 1<<10)); !cut.Truncated || again.Truncated {
		t.Fatalf("the cut is not the caller's: %v %v", cut.Truncated, again.Truncated)
	}
}

// TestR_ARCH_028_APanickingRenderingIsTheFallback: a rendering runs on a goroutine of its own, outside the recovery of the request; a
// renderer that panics on a crafted input answers the fallback and keeps it under the input's key, so the input is not rendered again,
// and the slot is free for the next rendering. Unit tier, milliseconds, no data.
func TestR_ARCH_028_APanickingRenderingIsTheFallback(t *testing.T) {
	store := newMapStore()
	w := NewWork(WorkOptions{Slots: 1, Store: store})
	boom := func() Result { panic("the renderer panicked on a crafted README") }
	if got := w.bounded("crafted", time.Second, fallbackOf("crafted"), boom); got.HTML != "plain crafted" {
		t.Fatalf("a panicking rendering answered %q, want the fallback", got.HTML)
	}
	store.wait(t, "crafted", "plain crafted")
	var runs atomic.Int32
	if got := w.bounded("next", time.Second, fallbackOf("next"), job(&runs, "next", nil)); got.HTML != "next" {
		t.Fatalf("the next rendering answered %q: the panic kept its slot", got.HTML)
	}
}
