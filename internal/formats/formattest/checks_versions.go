package formattest

import (
	"bytes"
	"context"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
)

// readDoc is a document of the fake upstream a format read, with the variant it asked for.
type readDoc struct{ path, variant string }

// listedRemote is the fixture's upstream that notes every document the format reads through it, and every document a seed fills from it
// (Host.FillUpstream), for the version case of check 24.
type listedRemote struct {
	*MemRemote

	mu   sync.Mutex
	read []readDoc
}

func (l *listedRemote) note(p, variant string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if d := (readDoc{p, variant}); !slices.Contains(l.read, d) {
		l.read = append(l.read, d)
	}
}

func (l *listedRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	l.note(p.Path, variant)
	return l.MemRemote.Metadata(ctx, rq, p, variant)
}

func (l *listedRemote) MetadataSince(ctx context.Context, rq *formats.Request, p formats.Path, variant string, _ time.Time) (*formats.RemoteDocument, error) {
	return l.Metadata(ctx, rq, p, variant)
}

func (l *listedRemote) EnsureCurrent(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, formats.Currency, error) {
	l.note(p.Path, variant)
	return l.MemRemote.EnsureCurrent(ctx, rq, p, variant)
}

// versionsListed is the version case of check 24, for a format whose remote adapter implements formats.VersionLister
// (repositories-and-proxy.md R-REPO-079): the documents the format reads to answer the fixture's lists, filled as the engine fills
// them, name Refused and Kept of Package; once the upstream dropped Refused (DeliveryFixture.Held), they name Package without it in a
// list that speaks for every version of it, or a 404 says that it is gone (HeldFixture.Gone); and a document whose 404 the format takes as
// a deletion names Package.
func (r *run) versionsListed(fx *DeliveryFixture) {
	vl := formats.CapabilitiesOf(r.f).Remote.Versions
	if vl == nil {
		return
	}
	// The files are asked for too: a format whose version is a tag reads the tag's manifest as a document (NoLists).
	paths := append(append(slices.Clone(fx.Documents), fx.Listings...), fx.Passthrough...)
	paths = append(paths, fx.Artifact)
	if fx.KeptArtifact != "" {
		paths = append(paths, fx.KeptArtifact)
	}
	if fx.Held != nil {
		paths = append(paths, fx.Held.Lists...)
		if fx.Held.Gone != "" {
			paths = append(paths, fx.Held.Gone)
		}
	}
	full, ok := r.listedOver(fx, fx.Remote(), paths)
	if !ok {
		return
	}
	named := map[string]bool{}
	for _, l := range full {
		for _, v := range l.versionsOf(fx.Package) {
			named[v] = true
		}
	}
	// A document of one version names that version alone: Gone's is of Refused.
	one := fx.Held != nil && fx.Held.Gone != ""
	if !named[fx.Refused] || !named[fx.Kept] && !one {
		r.failf("the documents the format read for %v name the versions %v of %s, want %s and %s: the remote cannot tell which versions its upstream offers (R-REPO-079)",
			paths, slices.Sorted(maps.Keys(named)), fx.Package, fx.Refused, fx.Kept)
	}
	for _, d := range r.lastRead {
		if pkg, version, ok := vl.DeletedVersions(formats.Path{Path: d.path}, d.variant); ok &&
			(pkg != fx.Package || (version != "" && version != fx.Refused && version != fx.Kept)) {
			r.failf("DeletedVersions of document %s names %s %q, want %s and one of its versions or every one", d.path, pkg, version, fx.Package)
		}
	}
	if fx.Held == nil {
		return
	}
	if fx.Held.Gone != "" {
		r.versionGone(fx, vl)
		return
	}
	dropped, ok := r.listedOver(fx, fx.Held.Dropped(), fx.Held.Lists)
	if !ok {
		return
	}
	drops := false
	for _, l := range dropped {
		if slices.Contains(l.versionsOf(fx.Package), fx.Refused) {
			r.failf("a document of the upstream that dropped %s still names it: the fixture's Dropped does not drop it", fx.Refused)
			return
		}
		drops = drops || l.drops(fx.Package, fx.Refused)
	}
	if !drops {
		r.failf("no document the format read for %v once the upstream dropped %s speaks for every version of %s: the remote never learns that the version is gone (R-REPO-079)",
			fx.Held.Lists, fx.Refused, fx.Package)
	}
}

// versionGone is the case of a format without a stored version list (HeldFixture.Gone): the 404 the upstream that dropped Refused answers
// for a document of that version is the version's deletion.
func (r *run) versionGone(fx *DeliveryFixture, vl formats.VersionLister) {
	up := fx.Held.Dropped()
	if _, ok := r.listedOver(fx, up, []string{fx.Held.Gone}); !ok {
		return
	}
	for _, d := range r.lastRead {
		if _, held := up.Docs[d.path]; held {
			continue
		}
		if pkg, version, ok := vl.DeletedVersions(formats.Path{Path: d.path}, d.variant); ok && pkg == fx.Package && version == fx.Refused {
			return
		}
	}
	r.failf("no 404 of the documents %v the format read for %s says that %s %s is deleted: the remote never learns that the version is gone (R-REPO-079)",
		r.lastRead, fx.Held.Gone, fx.Package, fx.Refused)
}

// listing is what one document the format read says of its versions.
type listing struct{ formats.VersionListing }

func (l listing) versionsOf(pkg string) []string {
	var vs []string
	for _, p := range l.Packages {
		if p.Name == pkg {
			vs = append(vs, p.Versions...)
		}
	}
	return vs
}

// drops says whether the listing takes version of pkg as no longer offered: a whole list of the package that covers the version and
// leaves it out, or a list of every package that leaves the package out.
func (l listing) drops(pkg, version string) bool {
	if l.Partial {
		return false
	}
	for _, p := range l.Packages {
		if p.Name == pkg {
			return (p.Covers == nil || p.Covers(version)) && !slices.Contains(p.Versions, version)
		}
	}
	return l.Every
}

// listedOver sends a GET of every path to a remote repository over up, then fills every document the format read as the engine fills
// it and asks the format which versions it names. r.lastRead holds the documents read.
func (r *run) listedOver(fx *DeliveryFixture, up *MemRemote, paths []string) ([]listing, bool) {
	lr := &listedRemote{MemRemote: up}
	var o HostOptions
	if r.fx.Host != nil {
		o = r.fx.Host()
	}
	o.Class, o.RemoteURL, o.Remote = formats.Remote, fx.Upstream, lr
	for _, p := range paths {
		h := NewHost(r.f, o)
		if fx.Seed != nil {
			if err := fx.Seed(h); err != nil {
				r.failf("the Delivery fixture's seed fails: %v", err)
				return nil, false
			}
		}
		rq, err := h.NewRequest(context.Background(), http.MethodGet, p, nil)
		if err != nil {
			r.failf("the Delivery fixture's path %s matches no route: %v", p, err)
			return nil, false
		}
		h.ServeRequest(rq, false)
	}
	r.lastRead = slices.Clone(lr.read)
	ra, vl := r.f.Remote(), formats.CapabilitiesOf(r.f).Remote.Versions
	h := NewHost(r.f, o)
	base := "https://upstream.kit.test/"
	if rs, ok := h.Repo().Remote(); ok && rs.URL != "" {
		base = rs.URL
	}
	bu, err := url.Parse(base)
	if err != nil {
		r.failf("the remote's URL %q is no URL: %v", base, err)
		return nil, false
	}
	rc := formats.RemoteContext{Repo: h.Repo(), Upstream: bu, Settings: h.settings(), Data: o.Data}
	var out []listing
	for _, d := range lr.read {
		b, ok := up.Docs[d.path]
		if !ok {
			continue
		}
		var room WorkLedger
		prep, err := ra.PrepareFill(room.In(context.Background()), rc, formats.Path{Path: d.path}, d.variant, bytes.NewReader(b), int64(len(b)))
		if err != nil {
			continue // a document the fill refuses is not stored, and says nothing
		}
		if l, ok := vl.ListedVersions(formats.Path{Path: d.path}, d.variant, prep.Data); ok {
			out = append(out, listing{l})
			r.keptIsCharged(d.path, listing{l}, room.Held)
		}
	}
	return out, true
}

// keptIsCharged judges what PrepareFill left charged of the document at path, whose Data lists versions: the list lives until the fetch's
// commit ended, so the format holds it with workmem.Hold (architecture.md R-ARCH-005 step 4), or the fixture says why it is small.
func (r *run) keptIsCharged(path string, l listing, held int64) {
	if !slices.ContainsFunc(l.Packages, func(p formats.ListedPackage) bool { return len(p.Versions) > 0 }) {
		return
	}
	switch {
	case held == 0 && r.fx.SmallData == "":
		r.failf("PrepareFill of %s hands the fetch's commit the versions the document lists and charges nothing for them when it returns: hold what they weigh with workmem.Hold, or say in the fixture's SmallData why they are small", path)
	case held > 0 && r.fx.SmallData != "":
		r.failf("PrepareFill of %s leaves %d bytes charged, and the fixture's SmallData says that its Data is small: remove the reason", path, held)
	}
}
