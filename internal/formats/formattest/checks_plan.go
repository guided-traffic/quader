package formattest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/repository"
)

// CheckVersionPlan is check 28 (remote-curation.md R-CUR-011, repositories-and-proxy.md R-REPO-051, R-REPO-065), for a format with the
// class remote, over the Delivery fixture's upstream and its version Refused: what a download ahead (VersionProbe, then ProbeContent)
// and a mirror pass (MirrorPlan, where the format mirrors) plan for the version names files of that version alone, each an artifact of
// the package; storing the plan as the engine stores it (the gate, the fill inspection, the fill commit, and the aliases of the documents
// the plan filled) stores those files and nothing else, lists the version where a file is the version (VersionFetch), and a later
// download of the version (its file and the fixture's Download requests) asks the upstream for no file; other bytes of the same size
// under a planned file's name are refused and nothing is stored, unless the fixture declares the gap that lets them through
// (checks_tamper.go, R-REPO-041); once its files left the cache the version is not listed, and storing the plan again lists it
// (emptiedVersion, R-API-081); the download ahead and the mirror pass store the same; a version the
// upstream does not have is no plan; and the probe hand-off: every declared probe of the class remote, sent for the version, hands the
// host one probe of the package whose content is the plan's, as its declaration says (ProbeRoute.File, ADR-552): a probe of the version
// names a version and the plan's whole content, a probe of one file a part of the plan that is its first file's content and no more;
// a GET of the version's file and of the package's documents hands over none. A mirror pass marks no item of its plan a pre-release but by
// the data the format declares (catalog.Facts.PrereleaseFlag), since the engine adds the view adapter's answer to every item, and a plan
// that reads the engine's bounds leaves out by them alone: under bounds that call every version a pre-release and include none, it plans no
// version but a pinned one (Q-ARCH-1509, Q-REPO-730). A format without package names may skip it
// (remoteJudged): it has no version to plan, and its probe, a HEAD of one file, names that file alone (R-GENERIC-023).
const CheckVersionPlan Check = 28

// absentVersion is a version no fixture's upstream has.
const absentVersion = "9.9.9"

// planUpstream is the upstream a plan reads through, as the worker's upstream of a run or a pass (discover.Upstream): a document is
// filled (the format's PrepareFill reads it and its OnFill runs in a transaction of the host, and its aliases are stored with it), a file
// it reads is stored, and Get answers 404.
type planUpstream struct {
	base     *url.URL
	settings json.RawMessage
	up       *MemRemote
	ra       formats.RemoteAdapter
	rc       formats.RemoteContext
	h        *Host

	mu      sync.Mutex
	filled  map[string]bool
	aliases map[string][]byte
	read    map[string]bool
	// of is the version a plan read an alias or a file for (discover.ForVersion), "" for the package.
	of map[string]string
	// bounds are the engine's version bounds the upstream tells a plan (discover.Bounded); nil keeps everything. asked says that the plan
	// read them.
	bounds *discover.Bounds
	asked  bool
}

var (
	_ discover.Upstream       = (*planUpstream)(nil)
	_ discover.RepositoryIDer = (*planUpstream)(nil)
	_ discover.Bounded        = (*planUpstream)(nil)
)

func (u *planUpstream) Base() *url.URL            { b := *u.base; return &b }
func (u *planUpstream) Settings() json.RawMessage { return u.settings }
func (u *planUpstream) RepositoryID() int64       { return 1 }

// VersionBounds tells a plan the bounds the check set, and every version with pre-releases where it set none.
func (u *planUpstream) VersionBounds() discover.Bounds {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.asked = true
	if u.bounds == nil {
		return discover.Bounds{IncludePrereleases: true}
	}
	return *u.bounds
}

// Get answers a document of the fixture's upstream at the address the format's UpstreamRequest gives its path (an OCI tags list a plan
// reads by its address), and 404 for every other address.
func (u *planUpstream) Get(ctx context.Context, target *url.URL, _ string, _ int64) (*discover.Response, error) {
	for _, p := range sortedKeys(u.up.Docs) {
		req, err := u.ra.UpstreamRequest(ctx, u.rc, formats.Path{Path: p}, "")
		if err == nil && req.URL.Host == target.Host && req.URL.Path == target.Path {
			return &discover.Response{Status: http.StatusOK, Header: http.Header{}, Body: append([]byte(nil), u.up.Docs[p]...)}, nil
		}
	}
	return &discover.Response{Status: http.StatusNotFound, Header: http.Header{}}, nil
}

func (u *planUpstream) Document(ctx context.Context, path, variant string) ([]byte, bool, error) {
	b, ok := u.up.Docs[path]
	if !ok {
		return nil, false, nil
	}
	prep, err := u.ra.PrepareFill(ctx, u.rc, formats.Path{Path: path}, variant, bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, false, fmt.Errorf("PrepareFill refuses the upstream's document %s: %w", path, err)
	}
	err = u.h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
		_, err := u.ra.OnFill(inTx(ctx), tx, formats.FillEvent{
			Repo: u.h.Ref(), Path: formats.Path{Path: path}, Variant: variant, Digest: sha256.Sum256(b), Prepared: prep,
			FetchedAt: time.Now(), Packages: w, Data: u.h.opts.Data,
		})
		return err
	})
	if err != nil {
		return nil, false, fmt.Errorf("OnFill of the upstream's document %s fails: %w", path, err)
	}
	u.mu.Lock()
	u.filled[path] = true
	for _, a := range prep.Aliases {
		u.aliases[a.Path], u.of[a.Path] = b, discover.VersionOf(ctx)
	}
	u.mu.Unlock()
	return append([]byte(nil), b...), true, nil
}

func (u *planUpstream) Artifact(ctx context.Context, path string, max int64) ([]byte, bool, error) {
	b, ok := u.up.Artifacts[path]
	if !ok {
		return nil, false, nil
	}
	u.mu.Lock()
	u.read[path], u.of[path] = true, discover.VersionOf(ctx)
	u.mu.Unlock()
	if max > 0 && int64(len(b)) > max {
		return nil, true, nil
	}
	return append([]byte(nil), b...), true, nil
}

// planRemote is the remote engine of check 28's host: online, it is the fixture's upstream; offline, after a plan was stored, it serves
// a file from what the host stores after the format's gate, as the cache tier serves one, and notes every other file a request asks.
type planRemote struct {
	*MemRemote
	f formats.Format
	h *Host

	mu      sync.Mutex
	offline bool
	missing []string
}

func (p *planRemote) Artifact(ctx context.Context, rq *formats.Request, path formats.Path, d formats.Digests, w http.ResponseWriter) error {
	p.mu.Lock()
	offline := p.offline
	p.mu.Unlock()
	if !offline {
		return p.MemRemote.Artifact(ctx, rq, path, d, w)
	}
	data, ok := p.h.liveData(path.Path)
	if !ok {
		p.mu.Lock()
		p.missing = append(p.missing, path.Path)
		p.mu.Unlock()
		return errs.E(errs.NotFound, errs.CodeNotFound, "The file is not stored and the upstream is not asked.")
	}
	if ra := p.f.Remote(); ra != nil {
		if _, err := ra.BeforeArtifact(ctx, rq.Host, rq, path); err != nil {
			return err
		}
	}
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(data)
	return err
}

// FetchOwn is Artifact for the format itself.
func (p *planRemote) FetchOwn(ctx context.Context, rq *formats.Request, path formats.Path, d formats.Digests, keep int64) ([]byte, error) {
	p.mu.Lock()
	offline := p.offline
	p.mu.Unlock()
	if !offline {
		return p.MemRemote.FetchOwn(ctx, rq, path, d, keep)
	}
	return fetchOwn(ctx, p, rq, path, d, keep)
}

func (p *planRemote) Cached(_ context.Context, rq *formats.Request, path formats.Path) (formats.Item, bool, error) {
	p.h.mu.Lock()
	rec, ok := p.h.items[path.Path]
	p.h.mu.Unlock()
	if !ok || rec.removed {
		return formats.Item{}, false, nil
	}
	// The item opens through the host's item store, as a cached item of the engine does (a format reads a stored shard or .mod).
	return formats.Item{Ref: formats.ItemRef{Repo: rq.RepoRef(), Path: path.Path}, Size: int64(len(rec.data)), Handle: rec}, true, nil
}

// liveData returns the content of the live item at p.
func (h *Host) liveData(p string) ([]byte, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rec, ok := h.items[p]
	if !ok || rec.removed {
		return nil, false
	}
	return append([]byte(nil), rec.data...), true
}

// livePaths returns the paths of the live items.
func (h *Host) livePaths() map[string]bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[string]bool{}
	for p, rec := range h.items {
		if !rec.removed {
			out[p] = true
		}
	}
	return out
}

// planWorld is a remote repository of the format over the Delivery fixture's upstream, seeded, with the upstream a plan reads through.
type planWorld struct {
	h  *Host
	rm *planRemote
	u  *planUpstream
}

// planWorld builds a world.
func (r *run) planWorld(fx *DeliveryFixture) (*planWorld, bool) {
	var o HostOptions
	if r.fx.Host != nil {
		o = r.fx.Host()
	}
	up := fx.Remote()
	rm := &planRemote{MemRemote: up, f: r.f}
	o.Class, o.RemoteURL, o.Remote = formats.Remote, fx.Upstream, rm
	h := NewHost(r.f, o)
	rm.h = h
	if fx.Seed != nil {
		if err := fx.Seed(h); err != nil {
			r.failf("the Delivery fixture's seed fails: %v", err)
			return nil, false
		}
	}
	rc, ok := r.remoteContext(h, up, o.Data)
	if !ok {
		return nil, false
	}
	u := &planUpstream{base: rc.Upstream, settings: rc.Settings, up: up, ra: r.f.Remote(), rc: rc, h: h, filled: map[string]bool{}, aliases: map[string][]byte{}, read: map[string]bool{}, of: map[string]string{}}
	return &planWorld{h: h, rm: rm, u: u}, true
}

// remoteContext is what the engine hands the format's remote adapter for the remote repository of h over the fixture's upstream up.
func (r *run) remoteContext(h *Host, up *MemRemote, data any) (rc formats.RemoteContext, ok bool) {
	base := "https://upstream.kit.test/"
	var settings json.RawMessage
	if r.fx.Remote != nil {
		if r.fx.Remote.Upstream != "" {
			base = r.fx.Remote.Upstream
		}
		settings = r.fx.Remote.Settings
	}
	if rs, ok := h.Repo().Remote(); ok && rs.URL != "" {
		base = rs.URL
	}
	bu, err := url.Parse(base)
	if err != nil {
		r.failf("the upstream %q is no URL", base)
		return rc, false
	}
	rc = formats.RemoteContext{Repo: h.Repo(), Upstream: bu, Settings: settings, Data: data}
	// A format that follows a discovery document reads its addresses from it (NuGet's service index): the remote holds it before a plan
	// runs.
	if dc := formats.CapabilitiesOf(r.f).Remote.Discovery; dc != nil {
		if p, _, ok := dc.DiscoveryDocument(); ok {
			if doc, found := up.Docs[p.Path]; found {
				if rc.Discovery, err = dc.ParseDiscovery(context.Background(), rc, doc); err != nil {
					r.failf("ParseDiscovery of the fixture's discovery document %s fails: %v", p.Path, err)
					return rc, false
				}
			}
		}
	}
	return rc, true
}

// versionPlan is check 28.
func (r *run) versionPlan() {
	ra := r.f.Remote()
	if ra == nil {
		r.failf("check 28 has nothing to run over: the format has no remote adapter (skip it with that reason)")
		return
	}
	vp := formats.CapabilitiesOf(r.f).Remote.VersionProbe
	if vp == nil {
		r.failf("the format has the class remote and its remote adapter does not implement formats.VersionProber (R-CUR-011)")
		return
	}
	fx := r.fx.Delivery
	if fx == nil || fx.Remote == nil || fx.Package == "" || fx.Refused == "" || fx.Artifact == "" {
		r.failf("the format has the class remote and no Delivery fixture with Remote, Package, Refused and Artifact: check 28 has no version to plan")
		return
	}
	v := r.canonical(fx.Refused)
	aheadPlan := func(ctx context.Context, u *planUpstream) ([]discover.Item, error) {
		p, found, err := vp.VersionProbe(ctx, u, fx.Package, v)
		switch {
		case err != nil:
			return nil, fmt.Errorf("VersionProbe: %w", err)
		case !found:
			return nil, fmt.Errorf("VersionProbe of %s %s answers that the upstream does not have it", fx.Package, v)
		case p.Name != fx.Package || p.Version != v || len(p.Files) == 0:
			return nil, fmt.Errorf("VersionProbe of %s %s answers the probe %s %s with %d files, want the package, the version and its files", fx.Package, v, p.Name, p.Version, len(p.Files))
		}
		return ra.ProbeContent(ctx, u, p)
	}
	failed := len(r.res.Failures)
	ahead, aheadStored, ok := r.storedPlan(fx, v, "the download ahead", aheadPlan)
	if !ok {
		return
	}
	if len(r.res.Failures) == failed {
		r.tamperedPlan(fx, v, aheadPlan)
	}
	r.absentPlan(fx, vp)
	if ml := formats.CapabilitiesOf(r.f).Remote.Mirror; ml != nil {
		_, mirrorStored, ok := r.storedPlan(fx, v, "a mirror pass", func(ctx context.Context, u *planUpstream) ([]discover.Item, error) {
			plan, err := ml.MirrorPlan(ctx, u, fx.Package)
			if err != nil {
				return nil, fmt.Errorf("MirrorPlan: %w", err)
			}
			var out []discover.Item
			flagged := map[string]bool{}
			for _, it := range plan.Items {
				r.planFlag(it, flagged)
				if it.Version == v {
					out = append(out, it)
				}
			}
			return out, nil
		})
		if ok {
			for _, p := range sortedKeys(mirrorStored) {
				if !aheadStored[p] {
					r.failf("a mirror pass stores %s for %s %s and the download ahead does not: the two store the same for a version", p, fx.Package, v)
				}
			}
			for _, p := range sortedKeys(aheadStored) {
				if !mirrorStored[p] {
					r.failf("the download ahead stores %s for %s %s and a mirror pass does not: the two store the same for a version", p, fx.Package, v)
				}
			}
		}
		r.planBounds(fx, ml)
	}
	r.probeHandoff(fx, v, ahead)
}

// planFlag holds a mirror plan's item to the one declaration of the format's pre-release (architecture.md Q-ARCH-1509): a plan marks an
// item only by the upstream's data, which the format declares (catalog.Facts.PrereleaseFlag). The number's pre-release is the view
// adapter's, which the engine adds to every item: a plan of a format without the declaration that marks an item keeps a second copy of
// that rule, or invents one. flagged holds the versions already told, so that a version of many items fails once.
func (r *run) planFlag(it discover.Item, flagged map[string]bool) {
	if !it.Prerelease || r.d.PrereleaseFlag != "" || flagged[it.Version] {
		return
	}
	flagged[it.Version] = true
	if a := r.f.View(); a != nil && a.Prerelease(it.Version) {
		r.failf("a mirror pass marks %s of %q a pre-release, as its number says: that is the view adapter's answer, which the engine adds",
			it.Path, it.Version)
		return
	}
	r.failf("a mirror pass marks %s of %q a pre-release, which its number is not, and the format declares no PrereleaseFlag", it.Path, it.Version)
}

// planBounds plans the fixture's package once more, under bounds that call every version a pre-release and include none
// (repositories-and-proxy.md Q-REPO-730). A plan that reads the bounds leaves out what the engine would drop, by the engine's answer alone,
// so it plans no version but a pinned one; a plan that keeps one leaves versions out by a pre-release rule of its own. A plan that does not
// read the bounds plans what it plans, and the engine drops it.
func (r *run) planBounds(fx *DeliveryFixture, ml formats.MirrorLister) {
	w, ok := r.planWorld(fx)
	if !ok {
		return
	}
	w.u.bounds = &discover.Bounds{Prerelease: discover.PrereleaseRule{Number: func(string) bool { return true }}}
	plan, err := ml.MirrorPlan(context.Background(), w.u, fx.Package)
	if err != nil {
		r.failf("a mirror pass of %s under bounds without pre-releases fails: %v", fx.Package, err)
		return
	}
	if !w.u.asked {
		return
	}
	for _, it := range plan.Items {
		if !it.Pinned {
			r.failf("under bounds that call every version a pre-release and include none, a mirror pass of %s that reads them plans %s of %q: "+
				"it leaves versions out by a pre-release rule of its own, not by the bounds' (discover.Bounds.LeavesOut)", fx.Package, it.Path, it.Version)
			return
		}
	}
}

// planFunc is a plan of a version on the upstream a plan reads through: the download ahead's or a mirror pass's.
type planFunc = func(context.Context, *planUpstream) ([]discover.Item, error)

// storedPlan plans the version with plan on a world of its own, holds the items to the version, stores them as the engine does and holds
// what was stored to the plan, and serves the version's file once more with the upstream's files out of reach. It returns the paths the
// plan's content named and the paths storing it stored.
func (r *run) storedPlan(fx *DeliveryFixture, v, what string, plan planFunc) (named, stored map[string]bool, ok bool) {
	ctx := context.Background()
	w, ok := r.planWorld(fx)
	if !ok {
		return nil, nil, false
	}
	before := w.h.livePaths()
	versionsBefore := w.h.versionSet()
	items, err := plan(ctx, w.u)
	if err != nil {
		r.failf("%s of %s %s fails: %v", what, fx.Package, v, err)
		return nil, nil, false
	}
	named = r.planItems(fx, v, what, items)
	if named == nil {
		return nil, nil, false
	}
	want := r.storePlan(ctx, w, fx, v, what, items, func(p string) { r.fillPlanned(ctx, w, what, p) })
	// What the plan stores beside its items, the files it read and the aliases of its documents, is of the version too.
	for _, p := range sortedKeys(want) {
		if named[p] {
			continue
		}
		switch info := r.f.Classify(formats.Path{Path: p}); {
		case info.Package != "" && info.Package != fx.Package:
			r.failf("storing what %s plans for %s %s stores %s, a file of the package %s", what, fx.Package, v, p, info.Package)
		case info.Version != "" && r.canonical(info.Version) != v:
			r.failf("storing what %s plans for %s %s stores %s, a file of the version %s", what, fx.Package, v, p, info.Version)
		}
	}
	stored = map[string]bool{}
	for p := range w.h.livePaths() {
		if !before[p] {
			stored[p] = true
		}
	}
	for _, p := range sortedKeys(stored) {
		if !want[p] {
			r.failf("storing what %s plans for %s %s stored %s, which the plan does not name", what, fx.Package, v, p)
		}
	}
	for _, p := range sortedKeys(want) {
		if !w.h.stored(p) {
			r.failf("storing what %s plans for %s %s did not store %s", what, fx.Package, v, p)
		}
	}
	r.planVersions(fx, v, what, versionsBefore, w.h.versionSet())
	r.laterDownload(fx, v, what, w)
	r.emptiedVersion(ctx, w, fx, v, what, items)
	return named, stored, true
}

// emptiedVersion goes on from a stored plan and takes the version's files away one after another, as the cleanup of a remote's cache
// does: without a request, for good. A remote lists what it holds (R-API-081), so a version no live file is linked to is not listed, and
// the revision of its package rises as it goes; a format may let it go earlier, with the file that leads it. Storing the plan once more
// lists the version again. A remote that records no version has nothing to compare.
func (r *run) emptiedVersion(ctx context.Context, w *planWorld, fx *DeliveryFixture, v, what string, items []discover.Item) {
	id, listed := r.listedVersion(w.h, fx.Package, v)
	if !listed {
		return
	}
	for _, p := range w.h.LiveVersionFiles(id) {
		rev := w.h.RevSeq(fx.Package)
		if err := w.h.Remove(ctx, nil, "delete", p); err != nil {
			r.failf("removing %s of %s %s from the cache after %s stored it fails: %v", p, fx.Package, v, what, err)
			return
		}
		if _, listed = r.listedVersion(w.h, fx.Package, v); listed {
			continue
		}
		if w.h.RevSeq(fx.Package) <= rev {
			r.failf("%s %s left the remote with its cached file %s and the revision of the package did not rise", fx.Package, v, p)
		}
		break
	}
	if listed {
		r.failf("%s %s is still a version of the remote after every file %s stored of it left the cache: a remote lists no version without "+
			"a stored file (R-API-081)", fx.Package, v, what)
		return
	}
	failed := len(r.res.Failures)
	r.storePlan(ctx, w, fx, v, what, items, func(p string) { r.fillPlanned(ctx, w, what+" again", p) })
	if _, listed = r.listedVersion(w.h, fx.Package, v); !listed && len(r.res.Failures) == failed {
		r.failf("%s %s is not a version of the remote after %s stored its plan again: the next fetch brings a version back", fx.Package, v, what)
	}
}

// listedVersion is the live version row of the package whose canonical version is v.
func (r *run) listedVersion(h *Host, pkg, v string) (formats.VersionID, bool) {
	for _, have := range h.liveVersions(pkg) {
		if r.canonical(have) == v {
			_, row, ok := h.VersionRows(pkg, have)
			return row.ID, ok
		}
	}
	return 0, false
}

// storePlan stores what a plan read on w as the engine does, in its order: the aliases of the documents the plan filled, then the files
// the plan read and its items, each by fill. A path stored already costs nothing (Present). What a plan of the package read for another
// of its versions (a mirror pass reads every tag's document, each for its tag) is that version's. It returns the paths storing the plan
// is to store.
func (r *run) storePlan(ctx context.Context, w *planWorld, fx *DeliveryFixture, v, what string, items []discover.Item, fill func(p string)) map[string]bool {
	want := map[string]bool{}
	for _, p := range sortedKeys(w.u.aliases) {
		if of := w.u.of[p]; of != "" && r.canonical(of) != v {
			continue
		}
		want[p] = true
		if !w.h.stored(p) {
			if _, err := w.h.Fill(ctx, formats.Path{Path: p}, "", w.u.aliases[p], nil); err != nil {
				r.failf("%s of %s %s: storing the alias %s of a document it filled fails: %v", what, fx.Package, v, p, err)
			}
		}
	}
	files := slices.DeleteFunc(sortedKeys(w.u.read), func(p string) bool { of := w.u.of[p]; return of != "" && r.canonical(of) != v })
	for _, it := range items {
		if !slices.Contains(files, it.Path) {
			files = append(files, it.Path)
		}
	}
	for _, p := range files {
		want[p] = true
		if !w.h.stored(p) {
			fill(p)
		}
	}
	return want
}

// planItems holds the items of a plan to the version: at least one, at most formats.MaxProbeFiles, each once, of the version, and each
// an artifact of the package, never of another package or another version. It returns the items' paths, nil after a failure that
// leaves nothing to store.
func (r *run) planItems(fx *DeliveryFixture, v, what string, items []discover.Item) map[string]bool {
	if len(items) == 0 {
		r.failf("%s of %s %s names no file", what, fx.Package, v)
		return nil
	}
	if len(items) > formats.MaxProbeFiles {
		r.failf("%s of %s %s names %d files, more than %d", what, fx.Package, v, len(items), formats.MaxProbeFiles)
	}
	named := map[string]bool{}
	for _, it := range items {
		info := r.f.Classify(formats.Path{Path: it.Path})
		switch {
		case named[it.Path]:
			r.failf("%s of %s %s names %s twice", what, fx.Package, v, it.Path)
		case it.Version != v:
			r.failf("%s of %s %s names %s as a file of the version %q", what, fx.Package, v, it.Path, it.Version)
		case info.Kind != formats.Content:
			r.failf("%s of %s %s names %s, which the format classifies as %v and not as content: a plan names files, its documents are filled", what, fx.Package, v, it.Path, info.Kind)
		case info.Package != "" && info.Package != fx.Package:
			r.failf("%s of %s %s names %s, a file of the package %s", what, fx.Package, v, it.Path, info.Package)
		case info.Version != "" && r.canonical(info.Version) != v:
			r.failf("%s of %s %s names %s, a file of the version %s", what, fx.Package, v, it.Path, info.Version)
		}
		named[it.Path] = true
	}
	return named
}

// fillPlanned stores one file as the engine's fill of a plan does: the path held to a client's rules, the format's gate, the upstream's
// bytes, the format's fill inspection and the fill commit with the system as its actor.
func (r *run) fillPlanned(ctx context.Context, w *planWorld, what, p string) {
	fail := func(format string, a ...any) { r.failf("%s: storing %s: "+format, append([]any{what, p}, a...)...) }
	if err := repository.CheckPath(p); err != nil {
		fail("the path is not one a client may name: %v", err)
		return
	}
	data, ok := w.u.up.Artifacts[p]
	if !ok {
		fail("the fixture's upstream does not have the file (Delivery.Remote's Artifacts)")
		return
	}
	announced, err := w.u.ra.BeforeArtifact(ctx, w.h, w.h.bareRequest(ctx, http.MethodGet, p), formats.Path{Path: p})
	if err != nil {
		fail("the format's gate refuses it: %v", err)
		return
	}
	if r.admitsRequire() && !r.bindsFill(formats.Path{Path: p}) && len(announced.SHA256) == 0 && len(announced.SHA512) == 0 {
		fail("the gate announces no SHA-256 or stronger digest for it, so a remote with integrity.checksumPolicy require refuses it before " +
			"a byte is fetched (R-REPO-041): a format whose upstream announces none declares ChecksumRequireUnsupported, one whose fill " +
			"check binds the file to digests it records itself ChecksumFormatChecked, and one whose fill check holds the file to a digest " +
			"announced for another file names it by FillBinder")
	}
	if r.bindsFill(formats.Path{Path: p}) && !r.readsEveryFill(formats.Path{Path: p}) {
		fail("FillBinder binds it and the format declares it staged or unlisted: the fill check of such a file does not read its bytes on " +
			"every road, so a remote with integrity.checksumPolicy require refuses it (R-REPO-041)")
	}
	held := r.heldTo(w.h, formats.Path{Path: p}, announced)
	switch step, err := r.fillAt(ctx, w, p, data, held); step {
	case stepDigest:
		e, _ := errs.As(err)
		fail("the gate announces the %s and the upstream's file has another: the engine holds the fill to it and stores nothing "+
			"(R-REPO-041); the fixture's documents announce the digests of the files its upstream serves", e.Detail)
	case stepFillCheck:
		fail("the format's fill inspection refuses it: %v", err)
	case stepCommit:
		fail("the fill commit fails: %v", err)
	}
}

// fillStep is the step of the engine's fill of a file that refused it, "" for a fill that stored the file.
type fillStep string

const (
	stepDigest    fillStep = "the digests the engine holds the fill to"
	stepFillCheck fillStep = "the format's fill check"
	stepCommit    fillStep = "the fill commit"
)

// fillAt stores data at the planned path p as the engine's fill does after the format's gate: the body held to the digests held, the
// format's fill inspection and the fill commit with the system as its actor. It returns the step that refused it and its error, "" and
// nil for a fill that stored it.
func (r *run) fillAt(ctx context.Context, w *planWorld, p string, data []byte, held formats.Digests) (fillStep, error) {
	if alg, want := differs(held, data); alg != "" {
		// The engine's code (proxy integrityMismatch, R-REPO-041); the detail names the digest for the kit's messages.
		return stepDigest, errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, fmt.Sprintf("%s %x", alg, want))
	}
	path := formats.Path{Path: p}
	var ins *formats.Inspection
	if fi := formats.CapabilitiesOf(r.f).Remote.Fill; fi != nil && fi.InspectsFill(path) {
		var err error
		if ins, err = fi.InspectFill(ctx, w.u.rc, path, Spool(data)); err != nil {
			return stepFillCheck, err
		}
	}
	if _, err := w.h.FillHeld(ctx, path, "", data, ins, held); err != nil {
		return stepCommit, err
	}
	return "", nil
}

// heldTo is what the engine holds the fill at p to before its commit (proxy heldTo, R-REPO-041), which the format's hook reads as
// CommitEvent.Verified: the SHA-256, SHA-512, SHA-1 and MD5 the gate announced where they bind, by the format's ChecksumAlwaysVerified, a
// digest-addressed path or the remote's checksum policy, nothing under ignore and pass-through. A remote is created with
// verify-if-available where its document names no policy; the host's section, built from the fixture's document, keeps none, and a
// fixture without an upstream URL builds none.
func (r *run) heldTo(h *Host, p formats.Path, announced formats.Digests) formats.Digests {
	binding := r.d.VerifyAnnouncedDigests
	if da := formats.CapabilitiesOf(r.f).Remote.Digests; da != nil && da.AddressedByDigest(p) {
		binding = true
	}
	var policy string
	if rs, ok := h.Repo().Remote(); ok {
		policy = rs.Integrity.ChecksumPolicy
	}
	switch policy {
	case "", repository.ChecksumVerifyIfAvailable, repository.ChecksumRequire:
		binding = true
	}
	if !binding {
		return formats.Digests{}
	}
	return formats.Digests{SHA256: announced.SHA256, SHA512: announced.SHA512, SHA1: announced.SHA1, MD5: announced.MD5}
}

// admitsRequire says that a remote of the format may be written with integrity.checksumPolicy require and that the engine enforces it:
// before it fetches a file, the engine refuses one whose gate announces no SHA-256 or stronger digest (R-REPO-041), unless the format's
// own fill check is require's judge (ChecksumFormatChecked, Q-GO-32) or the policy is refused when the remote is written
// (ChecksumRequireUnsupported, Q-ARCH-269).
func (r *run) admitsRequire() bool {
	return !r.d.ChecksumRequireUnsupported && !r.d.ChecksumFormatChecked
}

// bindsFill says that the format's own fill check holds the hooked file at p to a digest announced for another file
// ([formats.FillBinder]), so the engine fetches it under require without one of its own.
func (r *run) bindsFill(p formats.Path) bool {
	c := formats.CapabilitiesOf(r.f).Remote
	return c.FillBinds != nil && c.FillBinds.BindsFill(p) && c.Fill.InspectsFill(p)
}

// readsEveryFill says that the format's fill check runs over the bytes of the hooked file at p wherever they are fetched: neither a staged
// file ([formats.StagedFillInspector]) nor an unlisted one ([formats.UnlistedFillInspector]).
func (r *run) readsEveryFill(p formats.Path) bool {
	c := formats.CapabilitiesOf(r.f).Remote
	return (c.FillStaged == nil || !c.FillStaged.InspectsStagedFill(p)) && (c.FillUnlisted == nil || !c.FillUnlisted.InspectsUnlistedFill(p))
}

// differs names the first digest held that data does not have, "" when data has every one.
func differs(held formats.Digests, data []byte) (alg string, want []byte) {
	have := digests(data)
	for _, c := range []struct {
		alg        string
		want, have []byte
	}{{"SHA-256", held.SHA256, have.SHA256}, {"SHA-512", held.SHA512, have.SHA512}, {"SHA-1", held.SHA1, have.SHA1}, {"MD5", held.MD5, have.MD5}} {
		if c.want != nil && !bytes.Equal(c.want, c.have) {
			return c.alg, c.want
		}
	}
	return "", nil
}

// versionKey is a version of the host's rows.
type versionKey struct{ pkg, version string }

// versionSet returns the live versions of the host's packages.
func (h *Host) versionSet() map[versionKey]bool {
	out := map[versionKey]bool{}
	for _, sv := range h.StoredVersions() {
		out[versionKey{sv.Package, sv.Version}] = true
	}
	return out
}

// planVersions holds the versions storing a plan raised: no other one than the version, and the version itself where a file is the
// version (formats.FetchLeadFile, formats.FetchAnyFile), as a client's fetch lists it (R-REPO-065, R-API-081). An OCI tag is listed by
// its document once the content is stored (FetchDocument), which the engine marks, not the format.
func (r *run) planVersions(fx *DeliveryFixture, v, what string, before, after map[versionKey]bool) {
	var raised []versionKey
	for k := range after {
		if !before[k] {
			raised = append(raised, k)
		}
	}
	sort.Slice(raised, func(i, j int) bool { return raised[i].pkg+" "+raised[i].version < raised[j].pkg+" "+raised[j].version })
	for _, k := range raised {
		if k.pkg != fx.Package || r.canonical(k.version) != v {
			r.failf("storing what %s plans for %s %s raised the version %s %s", what, fx.Package, v, k.pkg, k.version)
		}
	}
	if vf := r.d.VersionFetch; vf == formats.FetchLeadFile || vf == formats.FetchAnyFile {
		listed := false
		for k := range after {
			listed = listed || (k.pkg == fx.Package && r.canonical(k.version) == v)
		}
		if !listed {
			r.failf("%s %s is not a version of the remote after %s stored its plan: a stored file of a version lists it (R-REPO-065, R-API-081)", fx.Package, v, what)
		}
	}
}

// laterDownload sends the requests of a client's download of the version (the Delivery fixture's Artifact and the fixture's Download)
// with the upstream's files out of reach: each answers from what storing the plan stored.
func (r *run) laterDownload(fx *DeliveryFixture, v, what string, w *planWorld) {
	for _, target := range append([]string{fx.Artifact}, r.fx.Download...) {
		w.rm.mu.Lock()
		w.rm.offline, w.rm.missing = true, nil
		w.rm.mu.Unlock()
		resp, err := w.h.Serve(context.Background(), http.MethodGet, target, nil, false)
		if err != nil {
			r.failf("the download request %s of %s %s matches no route: %v", target, fx.Package, v, err)
			continue
		}
		w.rm.mu.Lock()
		missing := slices.Clone(w.rm.missing)
		w.rm.mu.Unlock()
		for _, p := range missing {
			r.failf("a download of %s %s after %s stored its plan asks the upstream for %s, which the plan did not store", fx.Package, v, what, p)
		}
		if len(missing) == 0 && resp.Code != http.StatusOK {
			r.failf("a download of %s %s (%s) after %s stored its plan answered %d, want 200 from what it stored: %s", fx.Package, v, target, what, resp.Code, snippet(resp.Body.String()))
		}
	}
}

// absentPlan holds VersionProbe to a version the upstream does not have: not there, and no error (R-CUR-011).
func (r *run) absentPlan(fx *DeliveryFixture, vp formats.VersionProber) {
	w, ok := r.planWorld(fx)
	if !ok {
		return
	}
	if p, found, err := vp.VersionProbe(context.Background(), w.u, fx.Package, absentVersion); err != nil || found {
		r.failf("VersionProbe of %s %s, a version the upstream does not have, answers found %v with %d files and %v, want not found and no error", fx.Package, absentVersion, found, len(p.Files), err)
	}
}

// probeHandoff sends a GET and a HEAD of the version's file and of every probe request of the fixture and a GET of every document of
// the package, and holds what each hands the host (R-REPO-065): a request whose method and route the format declares as a probe hands
// over one probe of the package whose content is what its declaration says (handoff), every other request none; every declared probe
// of the class remote is sent, or UnsentProbes says why not.
func (r *run) probeHandoff(fx *DeliveryFixture, v string, plan map[string]bool) {
	declared, ofFile := map[string]bool{}, map[string]bool{}
	for _, p := range r.d.Probes {
		declared[p.Method+" "+p.Route] = true
		ofFile[p.Method+" "+p.Route] = p.File
	}
	plans := map[string]map[string]bool{v: plan}
	met := map[string]bool{}
	type send struct{ method, path string }
	var sends []send
	for _, p := range append([]string{fx.Artifact}, r.fx.Probes...) {
		sends = append(sends, send{http.MethodGet, p}, send{http.MethodHead, p})
	}
	for _, p := range append(slices.Clone(fx.Documents), fx.Listings...) {
		sends = append(sends, send{http.MethodGet, p})
	}
	for _, s := range sends {
		route, _, err := r.f.Match(s.method, s.path)
		if err != nil {
			continue
		}
		key := s.method + " " + route.Name
		met[key] = met[key] || declared[key]
		r.handoff(fx, v, plans, sent{s.method, s.path, key}, declared[key], ofFile[key])
	}
	for _, p := range r.fx.Probes {
		_, _, gErr := r.f.Match(http.MethodGet, p)
		_, _, hErr := r.f.Match(http.MethodHead, p)
		if gErr != nil && hErr != nil {
			r.failf("the probe request %s matches no route", p)
		}
	}
	routes := map[string]formats.Route{}
	for _, rt := range r.f.Routes() {
		routes[rt.Name] = rt
	}
	for _, p := range r.d.Probes {
		key := p.Method + " " + p.Route
		reason, exempt := r.fx.UnsentProbes[key]
		switch {
		case met[key] && exempt:
			r.failf("UnsentProbes exempts %s and a request of the fixture is that probe", key)
		case met[key]:
		case !servesRemote(routes, p.Route):
			if exempt {
				r.failf("UnsentProbes exempts %s, whose route does not serve the class remote: check 28 does not ask for it", key)
			}
		case !exempt:
			r.failf("no request of the fixture (Delivery.Artifact, Delivery.Documents, Probes) is the declared probe %s: name its request in Fixture.Probes or why there is none in UnsentProbes", key)
		case strings.TrimSpace(reason) == "":
			r.failf("UnsentProbes exempts %s without a reason", key)
		}
	}
	for key := range r.fx.UnsentProbes {
		if !declared[key] {
			r.failf("UnsentProbes exempts %s, which the format does not declare as a probe", key)
		}
	}
}

// contentOf is the content a download ahead of a version plans, without storing it: nil when the upstream does not have the version.
func (r *run) contentOf(fx *DeliveryFixture, version string) map[string]bool {
	w, ok := r.planWorld(fx)
	if !ok {
		return nil
	}
	ctx := context.Background()
	p, found, err := formats.CapabilitiesOf(r.f).Remote.VersionProbe.VersionProbe(ctx, w.u, fx.Package, version)
	if err != nil || !found {
		return nil
	}
	items, err := r.f.Remote().ProbeContent(ctx, w.u, p)
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for _, it := range items {
		out[it.Path] = true
	}
	return out
}

// sent is one request of the probe hand-off: its method, its escaped path and its key ("METHOD route").
type sent struct{ method, path, key string }

// handoff sends one request on a world of its own and holds the probes it handed the host: none for a request that is no declared
// probe, else one probe of the package whose content its declaration names (ADR-552). A probe of the version names a version the
// upstream has and that version's whole plan. A probe of one file names a part of the plan of its version (of the fixture's version when
// the format cannot tell the file's, an OCI blob), and no more than what a probe of its first file alone names: the file and what the
// file names, never the version's other files.
func (r *run) handoff(fx *DeliveryFixture, v string, plans map[string]map[string]bool, s sent, isProbe, ofFile bool) {
	w, ok := r.planWorld(fx)
	if !ok {
		return
	}
	ctx := context.Background()
	resp, err := w.h.Serve(ctx, s.method, s.path, nil, false)
	if err != nil {
		r.failf("%s %s: %v", s.method, s.path, err)
		return
	}
	got := w.rm.ProbesSeen()
	if !isProbe {
		if len(got) > 0 {
			r.failf("%s %s (%s) is no declared probe and handed the host %d probes: a request that names a package with its versions, or "+
				"fetches the file it names, starts nothing (R-REPO-065)", s.method, s.path, s.key, len(got))
		}
		return
	}
	switch {
	case resp.Code >= 300:
		r.failf("the probe %s %s (%s) answered %d, want an answer of success: %s", s.method, s.path, s.key, resp.Code, snippet(resp.Body.String()))
		return
	case len(got) != 1:
		r.failf("the probe %s %s (%s) handed the host %d probes, want one", s.method, s.path, s.key, len(got))
		return
	}
	p := got[0]
	if p.Name != fx.Package || len(p.Files) == 0 {
		r.failf("the probe %s %s (%s) handed over %s %q with %d files, want a probe of %s with its files", s.method, s.path, s.key, p.Name, p.Version, len(p.Files), fx.Package)
		return
	}
	content, ok := r.probeContent(ctx, w, s, p)
	if !ok {
		return
	}
	of, want := r.planOf(fx, plans, p.Version)
	switch {
	case !ofFile && p.Version == "":
		r.failf("the probe %s %s (%s) is declared a probe of the version and handed over a probe that names no version: declare it File, or name "+
			"the version (ADR-552)", s.method, s.path, s.key)
		return
	case !ofFile && want == nil:
		r.failf("the probe %s %s (%s) is declared a probe of the version and names the version %q, which the upstream does not have", s.method, s.path, s.key, p.Version)
		return
	case want == nil:
		of, want = v, plans[v]
	}
	for _, q := range sortedKeys(content) {
		if !want[q] {
			r.failf("the probe %s %s (%s) names %s, which the plan of %s %s does not", s.method, s.path, s.key, q, fx.Package, of)
		}
	}
	if ofFile {
		r.fileProbe(ctx, w, s, p, content)
		return
	}
	for _, q := range sortedKeys(want) {
		if !content[q] {
			r.failf("the probe %s %s (%s) of %s %s leaves out %s, which the version's plan names: a probe of the version downloads all of it, "+
				"a probe that names one file is declared File (ADR-552)", s.method, s.path, s.key, fx.Package, of, q)
		}
	}
}

// probeContent is what ProbeContent names of a probe, as a set of paths.
func (r *run) probeContent(ctx context.Context, w *planWorld, s sent, p formats.Probe) (map[string]bool, bool) {
	items, err := r.f.Remote().ProbeContent(ctx, w.u, p)
	if err != nil {
		r.failf("ProbeContent of the probe %s %s (%s) fails: %v", s.method, s.path, s.key, err)
		return nil, false
	}
	content := map[string]bool{}
	for _, it := range items {
		content[it.Path] = true
	}
	return content, true
}

// planOf is the plan of the version a probe names, read once per version: nil when the probe names none or the upstream does not have it.
func (r *run) planOf(fx *DeliveryFixture, plans map[string]map[string]bool, version string) (string, map[string]bool) {
	if version == "" {
		return "", nil
	}
	want, planned := plans[version]
	if !planned {
		want = r.contentOf(fx, version)
		plans[version] = want
	}
	return version, want
}

// fileProbe holds a probe of one file (ADR-552) to its first file: the content names something, and nothing that a probe of that file
// alone does not name. A handler that hands over the version's other files for a request of one fails here.
func (r *run) fileProbe(ctx context.Context, w *planWorld, s sent, p formats.Probe, content map[string]bool) {
	if len(content) == 0 {
		r.failf("the probe %s %s (%s) names no content", s.method, s.path, s.key)
		return
	}
	alone, ok := r.probeContent(ctx, w, s, formats.Probe{Name: p.Name, Version: p.Version, Files: p.Files[:1], Document: p.Document, Digest: p.Digest})
	if !ok {
		return
	}
	for _, q := range sortedKeys(content) {
		if !alone[q] {
			r.failf("the probe %s %s (%s) is declared a probe of one file and names %s, which a probe of its file %s alone does not: a probe of "+
				"one file downloads that file and what it names, a probe of the version is not declared File (ADR-552)", s.method, s.path, s.key, q, p.Files[0].Path)
		}
	}
}

// servesRemote reports whether the named route serves the class remote.
func servesRemote(routes map[string]formats.Route, name string) bool {
	rt, ok := routes[name]
	return ok && rt.ServesClass(formats.Remote)
}

// stored reports whether a live item is at p.
func (h *Host) stored(p string) bool {
	_, ok := h.liveData(p)
	return ok
}

// sortedKeys returns the keys of a map in order.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
