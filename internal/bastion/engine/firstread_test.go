package engine

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
)

// TestR_BAS_022_AFirstReadCostsOneRequestWhetherThePathIsCachedOrNot: a credential without a shape answer that reads a cached
// entry gets the conditional request at once, so its first read of a cached path costs the main installation what the forward
// of an uncached path costs, one request and no check before it (Q-BAS-544, H-1384 closed). A narrowed reader of a hidden
// package and a reader whose shape is none each get the main installation's refusal for a cached and for an uncached path, and
// the none reader gets no byte of the cached body. A refusal carries no shape: one check in the background learns none for both
// paths alike, after which both are refused without a request; a limit's 429 is followed by no check. Over the engine's double
// of the main installation, which counts every round trip; milliseconds, blobs of 64 bytes.
func TestR_BAS_022_AFirstReadCostsOneRequestWhetherThePathIsCachedOrNot(t *testing.T) {
	p := newPkgHarness(t, options{})
	cachedBody := bytes.Repeat([]byte("h"), 64)
	cached, uncached := p.site.blob("hidden", "h", 64), p.site.blob("hidden", "u", 64)
	p.read(t, cached, p.full)
	paths := []struct{ name, path string }{{"the cached path", cached}, {"the uncached path", uncached}}

	// A narrowed reader whose first read is of a hidden package: one request each, and its marking teaches the partial shape,
	// so no check follows.
	for _, c := range paths {
		part := p.narrowed(t, "part "+c.name, "app")
		m := p.mark()
		if w := p.get(c.path, "Authorization", bearer(part)); w.Code != http.StatusNotFound {
			t.Fatalf("the narrowed reader, %s: %d", c.name, w.Code)
		}
		p.e.wg.Wait()
		if checks, n, f := p.cost(m); checks != 0 || n+f != 1 {
			t.Fatalf("the narrowed reader's first read of %s cost %d checks and %d requests, want no check and one request", c.name, checks, n+f)
		}
	}

	// A reader the main installation narrows to none: the refusal, no byte of the cached body, one request and the check that
	// learns none, for either path; then a refusal without a request.
	for _, c := range paths {
		none := newToken(t, "pat")
		p.site.add(none, &pkgReader{id: "none " + c.name, read: iface.ReadNone})
		m := p.mark()
		w := p.get(c.path, "Authorization", bearer(none))
		if w.Code != http.StatusNotFound || bytes.Contains(w.Body.Bytes(), cachedBody) {
			t.Fatalf("the none reader's first read of %s: %d %q", c.name, w.Code, w.Body)
		}
		p.e.wg.Wait()
		if checks, n, f := p.cost(m); checks != 1 || n+f != 1 {
			t.Fatalf("the none reader's first read of %s cost %d checks and %d requests, want one request and the check behind it", c.name, checks, n+f)
		}
		m = p.mark()
		for _, again := range paths {
			w := p.get(again.path, "Authorization", bearer(none))
			if w.Code != http.StatusNotFound || w.Header().Get("Cache-Control") != "no-store" || bytes.Contains(w.Body.Bytes(), cachedBody) {
				t.Fatalf("the none reader's next read of %s after %s: %d %q", again.name, c.name, w.Code, w.Body)
			}
		}
		p.wantCost(t, "the none reader's reads after the check", m, 0, 0, 0)
	}

	// A limit's 429 says nothing about rights: no check follows it, so a blocked or limited subject gains no shape answer that
	// would serve it from the cache.
	limited := p.narrowed(t, "limited", "hidden")
	viaSite := p.main.doFn
	p.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		if tokenOf(f.Request.Header) == limited {
			sub, _, _ := p.site.subject(limited)
			return resp(http.StatusTooManyRequests, marking(iface.ClassPass, "", pkgRepo, sub), http.Header{"Retry-After": {"60"}}, ""), nil
		}
		return viaSite(f)
	}
	m := p.mark()
	if w := p.get(cached, "Authorization", bearer(limited)); w.Code != http.StatusTooManyRequests || bytes.Contains(w.Body.Bytes(), cachedBody) {
		t.Fatalf("the limited reader: %d %q", w.Code, w.Body)
	}
	p.e.wg.Wait()
	p.wantCost(t, "the limited reader's read", m, 0, 1, 0)
}
