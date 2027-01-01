package formathost

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/proxy"
)

// lostEngine is an engine whose cache tier holds an artifact it cannot read and that fills it on a request.
type lostEngine struct {
	fillingEngine
	lost error
}

func (e *lostEngine) Cached(context.Context, proxy.Request) (items.Item, bool, error) {
	return items.Item{}, false, e.lost
}

func (e *lostEngine) Fill(_ context.Context, rq proxy.Request) (proxy.FillOutcome, error) {
	e.got = rq
	return proxy.FillOutcome{Bytes: int64(len(e.body))}, nil
}

// gatedFormat announces the digest of an artifact as most formats do: a stored one's own, and any other's from a document it reads first,
// which here ends with unread.
type gatedFormat struct {
	formats.Format
	unread error
	asked  *int
}

func (f gatedFormat) Remote() formats.RemoteAdapter { return lostGateAdapter{f.Format.Remote(), f} }

type lostGateAdapter struct {
	formats.RemoteAdapter
	f gatedFormat
}

func (a lostGateAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil || found {
		return it.Digests, err
	}
	*a.f.asked++
	return formats.Digests{SHA256: make([]byte, 32)}, a.f.unread
}

// TestR_REPO_025_AFormatsGatePreparesALostArtifactAsOneNotStored: the remote's request path hands the engine a cached artifact whose object is
// lost as a miss, with the digest the format reads for a file that is not stored; where the format cannot prepare the fetch, the answer is the
// lost copy's 503, never a 404, unless the caller's limit refuses it. A mirror's pass fetches such a file the same way. Outside that gate the
// cache tier's answer stays the 503. Unit tier, microseconds, a body of ten bytes.
func TestR_REPO_025_AFormatsGatePreparesALostArtifactAsOneNotStored(t *testing.T) {
	lost := errs.ContentMissing("", nil)
	limited := errs.E(errs.RateLimited, errs.CodeDownloadLimitReached, "no room")
	for name, c := range map[string]struct{ unread, want error }{
		"prepared": {nil, nil}, "no longer listed": {errs.E(errs.NotFound, errs.CodeNotFound, "no such version"), lost}, "the caller's limit": {limited, limited},
	} {
		unread := c.unread
		repo, asked := backgroundTestRepo(t, "16", "4"), 0
		e := &lostEngine{fillingEngine: fillingEngine{body: "ten bytes!", status: http.StatusOK}, lost: lost}
		h := backgroundTestHost(t, e, byIDReader{repo: repo})
		h.o.Decider = &fakeDecider{}
		h.o.Formats = func(string) (formats.Format, bool) { return gatedFormat{testformat.New(), unread, &asked}, true }
		rq := testRequest(formats.Download)
		rq.Repo = &repo
		h.Begin(rq)
		r, p, w := &remote{h: h, e: e}, formats.Path{Path: ofFile}, &ownBody{h: http.Header{}, keep: 100}
		err := r.Artifact(rq.Context(), rq, p, formats.Digests{}, w)
		if asked != 1 {
			t.Errorf("%s: the format prepared the fetch %d times, want once (%v)", name, asked, err)
		}
		if unread == nil && (err != nil || string(w.body) != e.body || len(e.got.Expected.SHA256) != 32) {
			t.Errorf("%s: %q %v, held to %x; want the file, held to the announced digest", name, w.body, err, e.got.Expected.SHA256)
		}
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
		if said := err != nil && strings.Contains(err.Error(), "the upstream no longer lists it"); said != (name == "no longer listed") {
			t.Errorf("%s: %v, says that the upstream no longer lists the file: %t", name, err, said)
		}
		if _, _, err := r.Cached(rq.Context(), rq, p); !errors.Is(err, lost) {
			t.Errorf("%s: the cache tier answers %v, want the lost copy's answer", name, err)
		}
		other := repo
		other.ID = "43"
		orq := testRequest(formats.Download)
		orq.Repo = &other
		h.Begin(orq)
		if _, _, err := r.Cached((&lostGate{repo: repo.ID, path: ofFile}).in(orq.Context()), orq, p); !errors.Is(err, lost) {
			t.Errorf("%s: in the gate of a file, another repository's file at the same path answers %v, want the lost copy's answer", name, err)
		}
		if unread != nil {
			viewed := testRequest(formats.Download)
			viewed.Repo, viewed.CacheView = &repo, true
			h.Begin(viewed)
			if err := r.Artifact(viewed.Context(), viewed, p, formats.Digests{}, w); !errors.Is(err, c.want) || strings.Contains(err.Error(), "no longer lists") {
				t.Errorf("%s, the cache alone: %v, want the lost copy's answer, which says nothing of the upstream", name, err)
			}
			continue
		}
		m, err := NewMirrorHost(h, e)
		if err != nil {
			t.Fatal(err)
		}
		if res, err := m.Fill(t.Context(), repo, mirror.Pass{}, discover.Item{Path: ofFile}); err != nil || res.Present || asked != 2 || len(e.got.Expected.SHA256) != 32 {
			t.Errorf("a pass: %+v %v, prepared %d times", res, err, asked)
		}
	}
}
