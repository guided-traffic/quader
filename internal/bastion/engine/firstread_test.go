package engine

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"strings"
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

	p.negativeEntryCostsWhatAnUnknownPathCosts(t)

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

// negativeEntryCostsWhatAnUnknownPathCosts is the negative-entry case of TestR_BAS_022_AFirstReadCostsOneRequestWhetherThePathIsCachedOrNot
// (R-BAS-024, Q-BAS-545): a path the main installation called absent to a full reader has a negative entry, and a new credential
// of each kind (a full reader, a narrowed one, one narrowed to none) reads it and an unknown path. Both cost the same requests in
// the same order: the forward first, never a check before it, and for the none reader the check behind the refusal; and the next
// read of each costs the same again (a full reader's replay and the none reader's refusal without a request, the narrowed reader's
// forward). Until Q-BAS-545 the negative entry asked the check first: one check for the full and the none reader, a check and a
// forward for the narrowed one.
func (p *pkgHarness) negativeEntryCostsWhatAnUnknownPathCosts(t *testing.T) {
	t.Helper()
	viaSite := p.main.doFn
	defer func() { p.main.doFn = viaSite }()
	// The double knows no absent item: a path under gone/ is absent for every subject, so a full reader's 404 is marked absent
	// (R-BAS-013, tied to the full shape, Q-BAS-243) and the narrowed reader's is a plain refusal.
	p.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		sub, r, ok := p.site.subject(tokenOf(f.Request.Header))
		if ok && r.read == iface.ReadFull && strings.Contains(f.Request.URL.Path, "/gone") {
			return resp(http.StatusNotFound, marking(iface.ClassAbsent, iface.ReadFull, pkgRepo, sub), nil, `{"errors":[{"code":"BLOB_UNKNOWN"}]}`), nil
		}
		return viaSite(f)
	}
	gone := func(seed string) string {
		return "/v2/" + pkgRepo + "/gone/blobs/sha256:" + sha([]byte(seed))
	}
	negative := gone("negative")
	if w := p.get(negative, "Authorization", bearer(p.full)); w.Code != http.StatusNotFound {
		t.Fatalf("the full reader's fill of the negative entry: %d", w.Code)
	}
	p.e.wg.Wait()
	kinds := func(mark int) []mainclient.Kind {
		var out []mainclient.Kind
		for _, r := range p.main.requests()[mark:] {
			out = append(out, r.Kind)
		}
		return out
	}
	readers := []struct {
		name string
		make func(id string) string
	}{
		{"a full reader", func(id string) string {
			tok := newToken(t, "pat")
			p.site.add(tok, &pkgReader{id: id, read: iface.ReadFull})
			return tok
		}},
		{"a narrowed reader", func(id string) string { return p.narrowed(t, id, "app") }},
		{"a reader narrowed to none", func(id string) string {
			tok := newToken(t, "pat")
			p.site.add(tok, &pkgReader{id: id, read: iface.ReadNone})
			return tok
		}},
	}
	for _, rd := range readers {
		unknown := gone("unknown " + rd.name)
		var cost [2][2][]mainclient.Kind // [path][read]
		for i, path := range []string{negative, unknown} {
			if has := p.e.negGet(context.Background(), path) != nil; has != (i == 0) {
				t.Fatalf("%s: the negative entry of %s is there: %v", rd.name, path, has)
			}
			tok := rd.make(rd.name + " " + path)
			for n := 0; n < 2; n++ {
				m := p.mark()
				if w := p.get(path, "Authorization", bearer(tok)); w.Code != http.StatusNotFound {
					t.Fatalf("%s, read %d of %s: %d", rd.name, n+1, path, w.Code)
				}
				p.e.wg.Wait()
				cost[i][n] = kinds(m)
			}
		}
		t.Logf("%s: the negative entry cost %v then %v, an unknown path %v then %v", rd.name, cost[0][0], cost[0][1], cost[1][0], cost[1][1])
		for n := 0; n < 2; n++ {
			neg, unk := cost[0][n], cost[1][n]
			if !slices.Equal(neg, unk) {
				t.Errorf("%s, read %d: the negative entry cost %v, an unknown path %v", rd.name, n+1, neg, unk)
			}
		}
		if first := cost[0][0]; len(first) == 0 || first[0] != mainclient.KindForward {
			t.Errorf("%s: the first read of the negative entry cost %v, want the forward first", rd.name, first)
		}
	}
}
