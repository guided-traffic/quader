package formathost

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// TestR_ARCH_005_APlanOfManyDocumentsHoldsOnesCharge (step 4, Q-ARCH-179560): what the reading of a document or the fill of an item
// charges and leaves open ends with that document or item, so a job that reads three holds one at a time; the charge of the job's own
// work beside them stays. Unit tier, milliseconds; a charge is a number.
func TestR_ARCH_005_APlanOfManyDocumentsHoldsOnesCharge(t *testing.T) {
	charging := func(ctx context.Context) error { _, err := workmem.Charge(ctx, 10); return err }
	e := &chargingEngine{refreshEngine: refreshEngine{read: func(ctx context.Context) (*proxy.Document, error) {
		return nil, errors.Join(errs.E(errs.NotFound, errs.CodeNotFound, "none", errs.WithAbsent()), charging(ctx))
	}}, charge: charging}
	repo := backgroundTestRepo(t, "16", "4")
	h := backgroundTestHost(t, e, byIDReader{repo: repo})
	h.o.Formats = func(string) (formats.Format, bool) { return testformat.New(), true }
	m, err := NewMirrorHost(h, e)
	if err != nil {
		t.Fatal(err)
	}
	rem, err := proxy.NewRemote(repo)
	if err != nil {
		t.Fatal(err)
	}
	u, err := m.newPassUpstream(repo, rem, mirror.Pass{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	job := &formattest.JobLedger{}
	ctx := job.In(t.Context())
	if err := charging(ctx); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"a", "b", "c"} {
		if _, _, err := u.Document(ctx, p, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Fill(ctx, repo, mirror.Pass{}, discover.Item{Path: p}); err != nil {
			t.Fatal(err)
		}
	}
	if job.Charged != 70 || job.Most != 20 || job.Held != 10 {
		t.Errorf("three documents and three items charged %d, at most %d at once, and left %d; want 70, 20 and the job's own 10", job.Charged, job.Most, job.Held)
	}
}

// gated is a format whose gate keeps the context it ran under.
type gated struct {
	formats.Format
	ctx *context.Context
}

func (g gated) Remote() formats.RemoteAdapter { return gatedAdapter{g.Format.Remote(), g.ctx} }

type gatedAdapter struct {
	formats.RemoteAdapter
	ctx *context.Context
}

func (g gatedAdapter) BeforeArtifact(ctx context.Context, _ formats.Host, _ *formats.Request, _ formats.Path) (formats.Digests, error) {
	*g.ctx = ctx
	return formats.Digests{}, nil
}

// gateEngine holds nothing and runs during its fill.
type gateEngine struct {
	refreshEngine
	during func()
}

func (*gateEngine) Cached(context.Context, proxy.Request) (items.Item, bool, error) {
	return items.Item{}, false, nil
}

func (e *gateEngine) Fill(context.Context, proxy.Request) (proxy.FillOutcome, error) {
	e.during()
	return proxy.FillOutcome{Bytes: 1}, nil
}

// TestR_TF_017_TheContextOfAGateEndsWithTheFill: what a format's gate keeps for the fill of an item, as a module's location with a
// credential, ends with that fill and not with the pass (formats.RemoteAdapter.BeforeArtifact). Unit tier, microseconds, no data.
func TestR_TF_017_TheContextOfAGateEndsWithTheFill(t *testing.T) {
	var gate context.Context
	e := &gateEngine{during: func() {
		if gate == nil || gate.Err() != nil {
			t.Error("the gate did not run before the fill, or its context ended before it")
		}
	}}
	repo := backgroundTestRepo(t, "16", "4")
	h := backgroundTestHost(t, e, byIDReader{repo: repo})
	h.o.Formats = func(string) (formats.Format, bool) { return gated{testformat.New(), &gate}, true }
	m, err := NewMirrorHost(h, e)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Fill(t.Context(), repo, mirror.Pass{}, discover.Item{Path: "a"}); err != nil {
		t.Fatal(err)
	}
	if gate.Err() == nil {
		t.Error("the context of the gate lives on after the fill")
	}
}

// addressed is a format whose fetched document names two addresses.
type addressed struct{ formats.RemoteAdapter }

func (addressed) PrepareFill(context.Context, formats.RemoteContext, formats.Path, string, io.ReaderAt, int64) (formats.Prepared, error) {
	m := formats.URLMapping{Path: formats.Path{Path: "a"}, Upstream: "https://upstream.example/a"}
	return formats.Prepared{Mappings: []formats.URLMapping{m, m}}, nil
}

// TestR_ARCH_005_TheAddressesOfAFillAreHeldUntilItEnds (step 4, Q-ARCH-192340): what a fill records in the URL map is charged by the host,
// whichever format names it, and stays charged when the document was read. Unit tier, microseconds.
func TestR_ARCH_005_TheAddressesOfAFillAreHeldUntilItEnds(t *testing.T) {
	var l formattest.WorkLedger
	a := &adapter{ra: addressed{}, repo: &repository.Repository{}}
	p, err := a.PrepareFill(l.In(t.Context()), "doc", "", nil, 0)
	if err != nil || len(p.Mappings) != 2 || l.Held < 2*mappingCost {
		t.Errorf("%d addresses and %d bytes held, %v", len(p.Mappings), l.Held, err)
	}
}

// chargingEngine charges each fill as a format's reading of it does.
type chargingEngine struct {
	refreshEngine
	charge func(context.Context) error
}

func (e *chargingEngine) Cached(ctx context.Context, _ proxy.Request) (items.Item, bool, error) {
	return items.Item{}, true, e.charge(ctx)
}

// What handingEngine hands out: the answer of a request, a stored document, an artifact.
const handedAnswer, handedDocument, handedArtifact = 3 << 10, 20 << 10, 5 << 10

// handingEngine charges what it hands out as the remote engine does: an answer and a document of its bytes under the caller's context.
// waiting runs before a GET is sent and before a document is fetched.
type handingEngine struct {
	refreshEngine
	waiting func()
}

func newHandingEngine() *handingEngine {
	e := &handingEngine{waiting: func() {}}
	e.read = func(ctx context.Context) (*proxy.Document, error) {
		e.waiting()
		return &proxy.Document{Bytes: func(ctx context.Context) ([]byte, error) {
			return make([]byte, handedDocument), workmem.Hold(ctx, handedDocument)
		}}, workmem.Hold(ctx, 7) // the fetch's own, which ends with it
	}
	return e
}

func (e *handingEngine) Get(ctx context.Context, _ proxy.Get) (*proxy.GetResult, error) {
	e.waiting()
	return &proxy.GetResult{Status: http.StatusOK, Header: http.Header{}, Body: make([]byte, handedAnswer)}, workmem.Hold(ctx, handedAnswer)
}

func (*handingEngine) Cached(context.Context, proxy.Request) (items.Item, bool, error) {
	return items.Item{Size: handedArtifact}, true, nil
}

// handedItems opens every item as handedArtifact bytes.
type handedItems struct{ ItemOps }

func (handedItems) Open(context.Context, items.Item, *items.Range) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(make([]byte, handedArtifact))), nil
}

// TestR_ARCH_005_WhatAnUpstreamHandsOutIsChargedUntilTheNext (step 4, Q-ARCH-192350): the answer of a request, a document and an artifact read
// back whole stay charged after the step that read them, are given back when the run asks its upstream again, before that request is sent,
// and when the run says that its reading is over. Unit tier, milliseconds; 28 KiB.
func TestR_ARCH_005_WhatAnUpstreamHandsOutIsChargedUntilTheNext(t *testing.T) {
	e := newHandingEngine()
	h := backgroundTestHost(t, e, byIDReader{repo: backgroundTestRepo(t, "2", "4")})
	h.o.Formats = func(string) (formats.Format, bool) { return testformat.New(), true }
	h.o.Items = handedItems{}
	u, err := h.BackgroundUpstream(t.Context(), formats.RepoRef{ID: 7})
	if err != nil {
		t.Fatal(err)
	}
	job := &formattest.JobLedger{}
	ctx := workmem.WithLast(job.In(t.Context()))
	target, _ := url.Parse("https://registry.example.org/x")
	get := func() error { _, err := u.Get(ctx, target, "", 0); return err }
	document := func() error { _, _, err := u.Document(ctx, "a", ""); return err }
	artifact := func() error { _, _, err := u.Artifact(ctx, "b", 1<<20); return err }
	e.waiting = func() {
		if job.Held != 0 {
			t.Errorf("%d bytes held while a request waits to be sent", job.Held)
		}
	}
	for i, step := range []struct {
		ask  func() error
		held int64
	}{{get, handedAnswer}, {document, handedDocument}, {artifact, handedArtifact}, {document, handedDocument}, {get, handedAnswer}} {
		if err := step.ask(); err != nil || job.Held != step.held {
			t.Fatalf("step %d: %v, %d bytes held, want %d", i, err, job.Held, step.held)
		}
	}
	if job.Most != handedDocument {
		t.Errorf("at most %d bytes were held at once, want one document's", job.Most)
	}
	ended, cancel := context.WithCancel(ctx)
	cancel()
	var refused error
	e.waiting = func() { // the window's one place is taken
		e.waiting = func() {}
		_, refused = u.Get(ended, target, "", 0)
	}
	if _, err := u.Get(t.Context(), target, "", 0); err != nil || refused == nil || job.Held != 0 {
		t.Errorf("%d bytes held by a run that waited for a place in the window (%v, %v)", job.Held, err, refused)
	}
	if err := document(); err != nil {
		t.Fatal(err)
	}
	if workmem.Last(ctx).Release(); job.Held != 0 {
		t.Errorf("%d bytes held after the reading", job.Held)
	}
}

// TestR_CUR_008_ACatalogueCallHoldsWhatItRemembers (Q-ARCH-192350): a document a catalogue call remembers stays charged while the call reads
// on, the answer of a request until the next. Unit tier, milliseconds; 26 KiB.
func TestR_CUR_008_ACatalogueCallHoldsWhatItRemembers(t *testing.T) {
	e := newHandingEngine()
	h := backgroundTestHost(t, e, byIDReader{repo: backgroundTestRepo(t, "16", "4")})
	h.o.Formats = func(string) (formats.Format, bool) { return testformat.New(), true }
	m, err := NewMirrorHost(h, e)
	if err != nil {
		t.Fatal(err)
	}
	u, err := m.CatalogueUpstream(t.Context(), 7, CatalogueLend{})
	if err != nil {
		t.Fatal(err)
	}
	var l formattest.WorkLedger
	call, end := workmem.Gather(l.In(t.Context()))
	ctx := workmem.WithLast(call)
	target, _ := url.Parse("https://registry.example.org/x")
	for range 2 {
		if _, _, err := u.Document(ctx, "a", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := u.Get(ctx, target, "", 0); err != nil {
			t.Fatal(err)
		}
	}
	if want := int64(handedDocument + handedAnswer); l.Held < want || l.Held >= want+handedAnswer {
		t.Errorf("%d bytes held, want the document and one answer, %d", l.Held, want)
	}
	if end(); l.Held != 0 {
		t.Errorf("%d bytes held after the call", l.Held)
	}
}
