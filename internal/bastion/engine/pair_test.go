package engine

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
)

// A document and its detached signature are kept as one pair (bastion.md R-BAS-023, R-BAS-141, Q-BAS-45060): an RPM root whose
// repomd.xml and repomd.xml.asc a build replaces together, against the double of the main installation of site_test.go. The documents
// are a few bytes, the clock is the test's, and a build that commits between two requests is a hook of the double, so no case depends
// on the order of goroutines.

const (
	pairIndex     = "/api/rpm/web/rpm/el10/x86_64/repodata/repomd.xml"
	pairSignature = pairIndex + ".asc"
)

// pairRig is a Bastion in front of one RPM root.
type pairRig struct {
	*siteHarness
	t   *testing.T
	gen int
	// signed is false for a root whose upstream publishes no signature.
	signed bool
	// before runs before the main installation answers the request on the path.
	before func(path string)
}

func newPairRig(t *testing.T) *pairRig {
	t.Helper()
	p := &pairRig{siteHarness: newSiteHarness(t, options{cfg: []func(*configT){func(c *configT) { c.Bastion.Answers.Period = time.Hour }}}), t: t, signed: true}
	p.site.repo = "web/rpm"
	viaSite := p.main.doFn
	p.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		if p.before != nil {
			p.before(f.Request.URL.Path)
		}
		return viaSite(f)
	}
	p.build()
	return p
}

// build commits the root's next generation: both documents at once.
func (p *pairRig) build() {
	p.gen++
	index := "index " + itoa(p.gen)
	p.site.mu.Lock()
	p.site.docs[pairIndex] = index
	if p.signed {
		p.site.docs[pairSignature] = "signature of " + index
	} else {
		delete(p.site.docs, pairSignature)
	}
	p.site.revision++
	p.site.mu.Unlock()
}

// read returns the body the caller of the token ("" for the anonymous one) is served.
func (p *pairRig) read(tok, path string) string {
	p.t.Helper()
	var hdr []string
	if tok != "" {
		hdr = []string{"Authorization", bearer(tok)}
	}
	w := p.get(path, hdr...)
	if w.Code != http.StatusOK {
		p.t.Fatalf("%s: %d %s", path, w.Code, w.Body)
	}
	return w.Body.String()
}

// verify reads the index and then its signature, as dnf does, and fails unless the signature is the one of the index read.
func (p *pairRig) verify(what, tok string, want int) {
	p.t.Helper()
	filtered := ""
	if r := p.site.readers[tok]; r.read != iface.ReadFull {
		filtered = "filtered:"
	}
	index := p.read(tok, pairIndex)
	if index != filtered+"index "+itoa(want) {
		p.t.Fatalf("%s: read %q, want generation %d", what, index, want)
	}
	if sig := p.read(tok, pairSignature); sig != filtered+"signature of index "+itoa(want) {
		p.t.Fatalf("%s: the index %q came with %q", what, index, sig)
	}
}

// cost runs f and fails unless it cost the main installation want requests for documents.
func (p *pairRig) cost(what string, want int, f func()) []recorded {
	p.t.Helper()
	before := len(p.documents())
	f()
	got := p.documents()[before:]
	if len(got) != want {
		p.t.Fatalf("%s: %d requests to the main installation, want %d: %+v", what, len(got), want, got)
	}
	return got
}

func (p *pairRig) documents() []recorded {
	var out []recorded
	for _, r := range p.main.requests() {
		if r.Kind == mainclient.KindForward || r.Kind == mainclient.KindConditional {
			out = append(out, r)
		}
	}
	return out
}

// TestR_BAS_023_ADocumentIsServedWithTheSignatureOfItsOwnGeneration: a build that commits after a Bastion filled one half of a pair,
// or while it fills them, never leaves it serving a repomd.xml with the signature of another one, to a reader of the whole repository
// and to the anonymous caller whose copy is its own. Milliseconds, bytes.
func TestR_BAS_023_ADocumentIsServedWithTheSignatureOfItsOwnGeneration(t *testing.T) {
	for _, c := range []struct {
		name string
		anon bool
	}{{"a full reader", false}, {"the anonymous caller's own copy", true}} {
		t.Run(c.name, func(t *testing.T) {
			setup := func(t *testing.T) (*pairRig, string) {
				p := newPairRig(t)
				if !c.anon {
					return p, p.full
				}
				p.site.addReader("", &reader{id: "anon", read: iface.ReadPartial})
				return p, ""
			}
			period := func(p *pairRig) { p.clock.advance(p.cfg.Bastion.Cache.MetadataRevalidateAfter + time.Second) }

			t.Run("a build after only the index was read", func(t *testing.T) {
				p, tok := setup(t)
				p.read(tok, pairIndex)
				p.build()
				p.verify("the next client", tok, 1)
				period(p)
				p.verify("after the period", tok, 2)
			})
			t.Run("a build after only the signature was read", func(t *testing.T) {
				p, tok := setup(t)
				p.read(tok, pairSignature)
				p.build()
				p.verify("the next client", tok, 1)
			})
			t.Run("the signature is asked again before the index", func(t *testing.T) {
				p, tok := setup(t)
				p.verify("cold", tok, 1)
				p.build()
				period(p)
				p.clock.advance(pairLag)
				p.read(tok, pairSignature)
				p.build()
				p.verify("the next client", tok, 2)
			})
			t.Run("the period ends between the client's two requests", func(t *testing.T) {
				p, tok := setup(t)
				p.verify("cold", tok, 1)
				p.build()
				p.clock.advance(p.cfg.Bastion.Cache.MetadataRevalidateAfter - time.Second)
				index := p.read(tok, pairIndex)
				p.clock.advance(2 * time.Second)
				if sig := p.read(tok, pairSignature); !strings.HasSuffix(index, "index 1") || !strings.HasSuffix(sig, "signature of index 1") {
					t.Fatalf("the index %q came with %q", index, sig)
				}
				p.verify("the next client", tok, 2)
			})
			t.Run("a build commits between the two fetches", func(t *testing.T) {
				for _, first := range []string{pairIndex, pairSignature} {
					p, tok := setup(t)
					second := map[string]string{pairIndex: pairSignature, pairSignature: pairIndex}[first]
					p.before = func(path string) {
						if path == second {
							p.before = nil
							p.build()
						}
					}
					p.read(tok, first)
					p.build()
					p.verify("filled around a build, "+first+" first", tok, 2)
				}
			})
			t.Run("a build commits before every answer", func(t *testing.T) {
				p, tok := setup(t)
				p.before = func(string) { p.build() }
				if n := len(p.cost("a pair that never holds still", 1+pairTurns, func() { p.read(tok, pairIndex) })); n > 1+pairTurns {
					t.Fatal(n)
				}
				p.before = nil
				p.verify("once it does", tok, p.gen)
			})
			t.Run("a root without a signature, then with one", func(t *testing.T) {
				p, tok := setup(t)
				p.signed = false
				p.build()
				p.read(tok, pairIndex)
				p.cost("ten clients within the period", 0, func() {
					for range 10 {
						p.read(tok, pairIndex)
					}
				})
				period(p)
				p.cost("the first client after the period", 1, func() { p.read(tok, pairIndex) })
				p.signed = true
				p.build()
				period(p)
				p.verify("the root is signed now", tok, 3)
				p.signed = false
				p.build()
				period(p)
				if got := p.read(tok, pairIndex); !strings.HasSuffix(got, "index 4") {
					t.Fatalf("the root lost its signature: %q", got)
				}
				p.cost("ten clients within the period", 0, func() {
					for range 10 {
						p.read(tok, pairIndex)
					}
				})
			})
			t.Run("a HEAD fills the pair as a GET does", func(t *testing.T) {
				p, tok := setup(t)
				var hdr []string
				if tok != "" {
					hdr = []string{"Authorization", bearer(tok)}
				}
				if w := p.do(http.MethodHead, pairIndex, nil, hdr...); w.Code != http.StatusOK || w.Body.Len() != 0 {
					t.Fatalf("HEAD: %d with %d bytes", w.Code, w.Body.Len())
				}
				p.build()
				p.cost("a client after it", 0, func() { p.verify("the next client", tok, 1) })
			})
			t.Run("what it costs", func(t *testing.T) {
				p, tok := setup(t)
				p.verify("cold", tok, 1)
				p.cost("ten clients within the period", 0, func() {
					for range 10 {
						p.verify("warm", tok, 1)
					}
				})
				period(p)
				for _, r := range p.cost("the first client after the period, nothing changed", 2, func() { p.verify("renewed", tok, 1) }) {
					if r.Kind != mainclient.KindConditional || r.INM == "" {
						t.Fatalf("a pair that did not change is transferred again: %+v", r)
					}
				}
			})
		})
	}
}

// TestR_BAS_023_AHalfOfAnotherGenerationIsNeverServedFromTheCache: what is kept of a pair is served only while both halves are there and
// belong together, whatever another request or the sweep did to one of them; while the main installation cannot be reached what is kept
// is served as every document is (R-BAS-027). Milliseconds, bytes.
func TestR_BAS_023_AHalfOfAnotherGenerationIsNeverServedFromTheCache(t *testing.T) {
	for _, c := range []struct {
		name string
		harm func(p *pairRig)
	}{
		{"the signature is gone", func(p *pairRig) { _ = p.cache.DeleteEntry(t.Context(), p.key(pairSignature)) }},
		{"the index is gone", func(p *pairRig) { _ = p.cache.DeleteEntry(t.Context(), p.key(pairIndex)) }},
		{"the index carries no signature", func(p *pairRig) { p.changeIndex(func(e *cache.Entry) { e.Signature = "" }) }},
		{"the index carries another one's", func(p *pairRig) { p.changeIndex(func(e *cache.Entry) { e.Signature = strings.Repeat("0", 64) }) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPairRig(t)
			p.verify("cold", p.full, 1)
			p.build()
			c.harm(p)
			p.verify("the next client", p.full, 2)
			p.cost("and the one after", 0, func() { p.verify("warm", p.full, 2) })
		})
	}
	t.Run("the main installation cannot be reached", func(t *testing.T) {
		p := newPairRig(t)
		p.verify("cold", p.full, 1)
		p.changeIndex(func(e *cache.Entry) { e.Signature = "" })
		p.clock.advance(p.cfg.Bastion.Cache.MetadataRevalidateAfter + time.Second)
		p.setUnreachable(true)
		p.cost("a client", 0, func() { p.verify("kept", p.full, 1) })
	})
}

// key is the cache key of a request without any header the answer varies by.
func (p *pairRig) key(path string) string { return p.e.keyFor(path, http.Header{}) }

func (p *pairRig) changeIndex(f func(*cache.Entry)) {
	p.t.Helper()
	ent, _, err := p.cache.LookupEntry(p.t.Context(), p.key(pairIndex))
	if err != nil {
		p.t.Fatal(err)
	}
	f(&ent)
	if err := p.cache.StoreEntry(p.t.Context(), p.key(pairIndex), ent); err != nil {
		p.t.Fatal(err)
	}
}

// TestR_BAS_023_ClientsAtOnceLeaveNoMixedPair: eight clients read the two halves in either order while the root is built again and
// again and the period runs out; whatever order their answers were kept in, the pair kept at the end is one generation's. The wait
// group is the only synchronization, the race detector the other half of the test. Milliseconds, bytes.
func TestR_BAS_023_ClientsAtOnceLeaveNoMixedPair(t *testing.T) {
	for _, anon := range []bool{false, true} {
		p := newPairRig(t)
		tok := p.full
		if anon {
			p.site.addReader("", &reader{id: "anon", read: iface.ReadPartial})
			tok = ""
		}
		var hdr []string
		if tok != "" {
			hdr = []string{"Authorization", bearer(tok)}
		}
		for range 5 {
			var wg sync.WaitGroup
			for i := range 8 {
				wg.Go(func() {
					for j := range 6 {
						path := pairIndex
						if (i+j)%2 == 0 {
							path = pairSignature
						}
						if w := p.get(path, hdr...); w.Code != http.StatusOK {
							t.Errorf("%s: %d %s", path, w.Code, w.Body)
						}
					}
				})
			}
			for range 4 {
				p.build()
				p.clock.advance(p.cfg.Bastion.Cache.MetadataRevalidateAfter / 2)
			}
			wg.Wait()
			index, sig := p.read(tok, pairIndex), p.read(tok, pairSignature)
			if strings.TrimPrefix(sig, "filtered:") != "signature of "+strings.TrimPrefix(index, "filtered:") {
				t.Fatalf("anonymous %v: the index %q is kept with %q", anon, index, sig)
			}
		}
	}
}
