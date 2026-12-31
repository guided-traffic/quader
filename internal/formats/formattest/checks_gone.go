package formattest

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// CheckUpstreamDeleted is check 24 (repositories-and-proxy.md R-REPO-029, Q-REPO-494), for a format with the class remote, over the
// package of the Delivery fixture: the upstream deleted the package, and the remote engine keeps serving what its cache holds. Every
// document of the package, handed over as the engine hands the stored copy of a document the upstream deleted (GoneAt set, the
// Cache-Status detail upstream-gone), answers 200 and still lists both versions; the cached file of a version answers 200, and the
// format's gate asks the upstream for no document before it is served; a file the cache does not hold answers 404, the engine's
// answer for a package the upstream deleted. And when the upstream only stopped listing a version the remote holds, every version list
// of the format still lists it (DeliveryFixture.Held); a format whose lists cannot names why (NoHeld), and a format without lists
// (NoLists) has no such case. For a format whose remote adapter implements formats.VersionLister (R-REPO-079), the documents it reads to
// answer those lists name both versions, and once the upstream dropped Refused, one of them speaks for every version of the package
// without it (versionsListed).
const CheckUpstreamDeleted Check = 24

// goneAt is the instant the kit's upstream deleted the package.
var goneAt = time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

// goneRemote is the remote engine of check 24 over the fixture's upstream: every stored document is the copy of a document the
// upstream deleted; with cached, every file of the upstream is in the cache and is served after the format's gate, as formathost
// serves a cached file, and without, every file is the engine's 404 of a package the upstream deleted. asked counts the documents the format asked for while a file was served; a read of the cache view (formats.Request.CacheView), which never contacts the upstream, is not one.
type goneRemote struct {
	*MemRemote
	f      formats.Format
	cached bool

	mu      sync.Mutex
	serving bool
	asked   []string
	// served counts the files the format asked the engine for.
	served int
}

func (g *goneRemote) deleted(rq *formats.Request, p formats.Path) (*formats.RemoteDocument, error) {
	g.mu.Lock()
	if g.serving && (rq == nil || !rq.CacheView) {
		g.asked = append(g.asked, p.Path)
	}
	g.mu.Unlock()
	d, err := g.doc(p)
	if err != nil {
		return nil, err
	}
	d.GoneAt, d.Stale = goneAt, true
	d.Status = formats.CacheStatus{Hit: true, Stale: true, Detail: "upstream-gone", Header: "quader; hit; detail=upstream-gone"}
	return d, nil
}

func (g *goneRemote) Metadata(_ context.Context, rq *formats.Request, p formats.Path, _ string) (*formats.RemoteDocument, error) {
	return g.deleted(rq, p)
}

func (g *goneRemote) MetadataSince(_ context.Context, rq *formats.Request, p formats.Path, _ string, _ time.Time) (*formats.RemoteDocument, error) {
	return g.deleted(rq, p)
}

func (g *goneRemote) EnsureCurrent(_ context.Context, rq *formats.Request, p formats.Path, _ string) (*formats.RemoteDocument, formats.Currency, error) {
	d, err := g.deleted(rq, p)
	return d, formats.Unknown, err
}

// Artifact serves a cached file after the format's gate, on the facts the item lookup reads for the file's key, and answers every
// other file with the 404 of a package the upstream deleted.
func (g *goneRemote) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, w http.ResponseWriter) error {
	g.mu.Lock()
	g.served++
	g.mu.Unlock()
	if _, ok := g.Artifacts[p.Path]; !ok || !g.cached {
		return errs.E(errs.NotFound, errs.CodeNotFound, errs.DetailNotFound)
	}
	g.mu.Lock()
	g.serving = true
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		g.serving = false
		g.mu.Unlock()
	}()
	caps := formats.CapabilitiesOf(g.f)
	if gate := caps.Remote.Gate; gate != nil {
		var key formats.ServeKey
		if k := caps.ServeFacts; k != nil {
			key = k.ServeFactsKey(rq.RepoRef(), p)
		}
		if _, _, err := gate.BeforeArtifactWith(ctx, rq.Host, rq, p, formats.ServeFacts{Key: key}); err != nil {
			return err
		}
	} else if ra := g.f.Remote(); ra != nil {
		if _, err := ra.BeforeArtifact(ctx, rq.Host, rq, p); err != nil {
			return err
		}
	}
	return g.MemRemote.Artifact(ctx, rq, p, d, w)
}

// FetchOwn is Artifact for the format itself.
func (g *goneRemote) FetchOwn(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, keep int64) ([]byte, error) {
	return fetchOwn(ctx, g, rq, p, d, keep)
}

// Cached reports a cached file as the cache tier does, stored a moment ago: a format that compares an older file with its upstream's once
// per period (formats/generic.md R-GENERIC-021) has nothing to ask of it.
func (g *goneRemote) Cached(_ context.Context, rq *formats.Request, p formats.Path) (formats.Item, bool, error) {
	b, ok := g.Artifacts[p.Path]
	if !ok || !g.cached {
		return formats.Item{}, false, nil
	}
	return formats.Item{Ref: formats.ItemRef{Repo: rq.RepoRef(), Path: p.Path}, Size: int64(len(b)), Modified: time.Now()}, true, nil
}

// EntryState says of a stored document what the cache entries of a document the upstream deleted say: stored, and gone since goneAt.
func (g *goneRemote) EntryState(_ context.Context, _ *formats.Request, p formats.Path) (formats.EntryState, error) {
	if _, ok := g.Docs[p.Path]; !ok {
		return formats.EntryState{}, nil
	}
	return formats.EntryState{Stored: true, GoneAt: goneAt}, nil
}

// upstreamDeleted is check 24.
func (r *run) upstreamDeleted() {
	fx := r.fx.Delivery
	if fx == nil || fx.Remote == nil || fx.Artifact == "" || !fx.namesDocuments() {
		r.failf("the format has the class remote and no Delivery fixture with Remote, Documents, Listings or Passthrough (or NoLists), and Artifact: check 24 cannot hold its remote to what the cache keeps")
		return
	}
	r.versionsListed(fx)
	for _, p := range append(append(slices.Clone(fx.Documents), fx.Listings...), fx.Passthrough...) {
		kept, ok := r.goneRequest(fx, p, nil)
		if !ok {
			continue
		}
		resp, ok := r.goneRequest(fx, p, &goneRemote{})
		switch {
		case !ok:
		case resp.Code != http.StatusOK:
			r.failf("document %s of a package the upstream deleted answered %d, want 200 with the stored copy: %s", p, resp.Code, snippet(resp.Body.String()))
		case resp.Body.String() != kept.Body.String():
			r.failf("document %s of a package the upstream deleted is not the document of the stored copy: %s", p, snippet(resp.Body.String()))
		}
	}
	g := &goneRemote{cached: true}
	resp, ok := r.goneRequest(fx, fx.Artifact, g)
	switch {
	case !ok:
		return
	case resp.Code != http.StatusOK:
		r.failf("the cached file %s of a package the upstream deleted answered %d, want 200: %s", fx.Artifact, resp.Code, snippet(resp.Body.String()))
	case len(g.asked) > 0:
		r.failf("the gate asked the upstream for %v before it served the cached file %s: a cached file is served as cached", g.asked, fx.Artifact)
	}
	if g.served == 0 {
		return // the fixture's seed stored the file and the format served it without the engine: no cache tier to miss
	}
	if resp, ok := r.goneRequest(fx, fx.Artifact, &goneRemote{}); ok && resp.Code != http.StatusNotFound {
		r.failf("the file %s, which the cache does not hold, of a package the upstream deleted answered %d, want 404", fx.Artifact, resp.Code)
	}
	r.heldListed(fx)
}

// heldListed is the held case of check 24: the upstream dropped Refused from its lists, and the remote that holds it lists it still.
func (r *run) heldListed(fx *DeliveryFixture) {
	h := fx.Held
	switch {
	case h == nil && (fx.NoHeld != "" || fx.NoLists != ""):
		return
	case h == nil || h.Dropped == nil || h.Hold == nil || len(h.Lists) == 0:
		r.failf("the Delivery fixture has no Held case (Dropped, Hold and Lists) and no NoHeld reason: check 24 cannot hold the format's version lists to a version the remote holds")
		return
	}
	for _, p := range h.Lists {
		without, ok := r.heldRequest(fx, p, false)
		if !ok {
			continue
		}
		if without.Code == http.StatusOK && strings.Contains(documentText(without), fx.Refused) {
			r.failf("list %s names %s although the upstream dropped it and the remote holds nothing of it: the fixture's Dropped does not drop it", p, fx.Refused)
		}
		with, ok := r.heldRequest(fx, p, true)
		switch {
		case !ok:
		case with.Code != http.StatusOK:
			r.failf("list %s answered %d when the remote holds %s, want 200: %s", p, with.Code, fx.Refused, snippet(with.Body.String()))
		case !strings.Contains(documentText(with), fx.Refused):
			r.failf("list %s does not list %s, which the remote holds although the upstream dropped it (Q-REPO-494): %s", p, fx.Refused, snippet(with.Body.String()))
		}
	}
}

// heldRequest sends a GET of the path to a remote repository over the upstream that dropped Refused; with hold, the remote holds it.
func (r *run) heldRequest(fx *DeliveryFixture, path string, hold bool) (*Response, bool) {
	var o HostOptions
	if r.fx.Host != nil {
		o = r.fx.Host()
	}
	o.Class, o.RemoteURL, o.Remote = formats.Remote, fx.Upstream, fx.Held.Dropped()
	h := NewHost(r.f, o)
	if fx.Seed != nil {
		if err := fx.Seed(h); err != nil {
			r.failf("the Delivery fixture's seed fails: %v", err)
			return nil, false
		}
	}
	if hold {
		if err := fx.Held.Hold(h); err != nil {
			r.failf("the Held fixture's Hold fails: %v", err)
			return nil, false
		}
	}
	rq, err := h.NewRequest(context.Background(), http.MethodGet, path, nil)
	if err != nil {
		r.failf("the Held fixture's path %s matches no route: %v", path, err)
		return nil, false
	}
	return h.ServeRequest(rq, false), true
}

// goneRequest sends a GET of the path to a remote repository over the fixture's upstream: with g, one whose upstream deleted the
// fixture's package (g.cached: every file of it is in the cache), without, the upstream as the fixture has it.
func (r *run) goneRequest(fx *DeliveryFixture, path string, g *goneRemote) (*Response, bool) {
	var o HostOptions
	if r.fx.Host != nil {
		o = r.fx.Host()
	}
	o.Class, o.RemoteURL, o.Remote = formats.Remote, fx.Upstream, fx.Remote()
	if g != nil {
		g.MemRemote, g.f = fx.Remote(), r.f
		o.Remote = g
	}
	h := NewHost(r.f, o)
	if fx.Seed != nil {
		if err := fx.Seed(h); err != nil {
			r.failf("the Delivery fixture's seed fails: %v", err)
			return nil, false
		}
	}
	rq, err := h.NewRequest(context.Background(), http.MethodGet, path, nil)
	if err != nil {
		r.failf("the Delivery fixture's path %s matches no route: %v", path, err)
		return nil, false
	}
	return h.ServeRequest(rq, false), true
}
