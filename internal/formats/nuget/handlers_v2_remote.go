package nuget

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The v2 feed of a remote repository (R-NUGET-045, Q-NUGET-218), whatever its upstream speaks. A query that reads one ID is answered
// from the model every v3 route of the remote renders from: the versions of the upstream's registration, or of a v2 upstream's feed
// of the ID, which the remote reads and fills through its engine as the v3 routes do, with the versions the remote holds that the
// upstream no longer lists (held.go). A version whose package is cached is written from what Quader stores of it; one that is not,
// from the upstream's entry, with the SHA-512 a v2 upstream announced. A question about one version of a v2 upstream, Packages(Id,Version)
// or a $filter of FindPackagesById that fixes one, reads its entry alone (v2RemoteVersion). A search goes to search_v2.go.
//
//	query ──► ID? ──► Authorize, exposure, delivery ──► upstream versions + held ──► stored facts ──► answerCandidates
//	      └─► search ──► search_v2.go

// v2Remote answers a query of a remote repository's v2 feed.
func (f *Format) v2Remote(ctx context.Context, rq *formats.Request, q odata.Query) (v2Answer, error) {
	lowerID, named := v2NamedID(rq, q)
	if !named {
		return f.v2RemoteSearch(ctx, rq, q)
	}
	if lowerID == "" {
		return v2Answer{}, nil
	}
	key := ""
	switch q.Function {
	case odata.PackageByKey:
		key = rq.Params.Get("version")
	case odata.FindPackagesByID:
		if v, one := q.Filter.OneVersion(); one {
			key = v.URLForm()
		}
	}
	cands, err := f.v2RemoteVersions(ctx, rq, lowerID, key)
	if err != nil {
		return v2Answer{}, err
	}
	return answerCandidates(ctx, rq, q, key, lowerID, cands)
}

// v2RemoteVersions are the versions of lowerID the request may see through a remote: the read is decided on the ID's registration as
// the v3 routes decide it, so an ID the caller may not read is an ID without versions (Q-NUGET-222), and the remote's delivery rules
// answer their refusal for an ID or a named version they refuse (R-NUGET-035). key is the one version the query names, "" for none.
func (f *Format) v2RemoteVersions(ctx context.Context, rq *formats.Request, lowerID, key string) ([]v2Candidate, error) {
	err := rq.Host.Authorize(ctx, rq, formats.Target{Package: lowerID, Path: RegistrationIndexPath(lowerID), Actions: []formats.Action{formats.ActionRead}})
	if errs.KindOf(err) == errs.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if view := viewOf(rq); view != nil && !view.Package(lowerID) {
		return nil, nil
	}
	if err := formats.Undelivered(rq, lowerID, "", rules.KindDocument); err != nil {
		return nil, err
	}
	if key != "" {
		if hiddenVersion(rq, lowerID, key) {
			return nil, nil // the version is missing for the caller, and the upstream is not asked for it
		}
		if err := formats.Undelivered(rq, lowerID, key, rules.KindDocument); err != nil {
			return nil, err
		}
		v2, err := upstreamSpeaksV2(ctx, rq.Host, rq)
		if err != nil {
			return nil, err
		}
		if v2 {
			return f.v2RemoteVersion(ctx, rq, lowerID, key)
		}
	}
	stored, err := storedV2(ctx, rq.Host, rq.RepoRef().ID, lowerID)
	if err != nil {
		return nil, err
	}
	return f.v2ListedVersions(ctx, rq, lowerID, stored, nil)
}

// v2ListedVersions are the versions of lowerID the upstream lists and the remote stores, less those the exposure or the delivery rules take
// from the request. one is a version of them the upstream's own entry was read of, nil for none: it stands for what the list says of it.
func (f *Format) v2ListedVersions(ctx context.Context, rq *formats.Request, lowerID string, stored map[string]*rows.V2Entry, one *v2Candidate) ([]v2Candidate, error) {
	up, err := f.upstreamVersions(ctx, rq, lowerID)
	if err != nil {
		return nil, err
	}
	filter := newDocumentFilter(rq, lowerID)
	keep := filter.keep()
	seen := make(map[string]bool, len(up.versions))
	cands := make([]v2Candidate, 0, len(up.versions)+len(stored))
	add := func(c v2Candidate) {
		v := c.reg.LowerVersion
		if seen[v] || keep != nil && !keep(v) {
			return
		}
		seen[v] = true
		cands = append(cands, c)
	}
	if one != nil {
		add(*one)
	}
	for _, v := range up.versions {
		ver := v.Row.LowerVersion
		c := v2Candidate{reg: v.Row, sha512: up.hashes[ver]}
		if up.shortened[ver] {
			c.whole = func(ctx context.Context) []byte { return f.wholeV2Metadata(ctx, rq, lowerID, ver) }
		}
		add(c.withStored(stored[ver]))
	}
	// The versions the remote holds that the upstream no longer lists, as its own rows describe them (Q-REPO-494).
	for _, st := range stored {
		add(v2Candidate{reg: st.RegistrationVersion, sha512: st.SHA512, size: st.Size})
	}
	if len(cands) == 0 && filter.refused {
		return nil, filter.missing()
	}
	return cands, nil
}

// v2RemoteVersion are the candidates of a question about the version key of a v2 upstream (Q-NUGET-66240), which v2RemoteVersions decided
// the caller may see: the upstream's entry of it, completed with what the remote stores, and the other versions the remote stores, which
// count toward the ID's downloads. The latest flags are the upstream's; a version only the remote still holds has none. Where an exposure or
// the delivery rules narrow the ID's versions, a flag the upstream states as false is decided over the versions the request may see, as a
// list's is (R-NUGET-041), so the candidates are the list's. What the entry holds stays charged until the request ends, as upstreamVersions'.
func (f *Format) v2RemoteVersion(ctx context.Context, rq *formats.Request, lowerID, key string) ([]v2Candidate, error) {
	stored, err := storedV2(ctx, rq.Host, rq.RepoRef().ID, lowerID)
	if err != nil {
		return nil, err
	}
	r, err := f.v2Reader(rq, lowerID)
	if err != nil {
		return nil, err
	}
	e, err := r.entryFor(ctx, key, stored[key] == nil) // a stored version is written from its .nuspec, which has every tag
	if err != nil && errs.KindOf(err) != errs.NotFound {
		return nil, err
	}
	var cands []v2Candidate
	filter := newDocumentFilter(rq, lowerID)
	if e != nil {
		c := v2Candidate{reg: e.version.Row, sha512: e.sha512}.withStored(stored[key])
		if filter.filters() && (!e.latest.Latest || !e.latest.Absolute) {
			return f.v2ListedVersions(ctx, rq, lowerID, stored, &c)
		}
		c.latest = &e.latest
		cands = append(cands, c)
	}
	keep := filter.keep()
	for v, st := range stored {
		if v == key && e != nil || keep != nil && !keep(v) {
			continue
		}
		cands = append(cands, v2Candidate{reg: st.RegistrationVersion, sha512: st.SHA512, size: st.Size, latest: &remote.V2Latest{}})
	}
	return cands, nil
}

// wholeV2Metadata is the metadata of a version as the upstream's own entry of it states it, for an answer that holds that version alone and
// whose page shortened its tags (Q-NUGET-81120); nil where the entry cannot be had, and the shortened one answers. The caller decided that
// the request may see the version.
func (f *Format) wholeV2Metadata(ctx context.Context, rq *formats.Request, lowerID, ver string) []byte {
	r, err := f.v2Reader(rq, lowerID)
	if err != nil {
		return nil
	}
	e, err := r.askedEntry(ctx, ver)
	if err != nil {
		return nil
	}
	return e.version.Row.Metadata
}

// upstreamVersions reads the versions of lowerID the upstream offers through the remote's engine, fresh, refreshed or stale, as the v3
// routes read them: a v2 upstream's feed of the ID, with the SHA-512 each entry announces by the version's URL form, or a v3
// upstream's registration index and the pages it does not inline, whose listing has the versions alone. An ID the upstream does not have
// has no versions.
// What the versions hold stays charged until the request ends, which gives it back: its answer is written from them.
func (f *Format) upstreamVersions(ctx context.Context, rq *formats.Request, lowerID string) (v2Listing, error) {
	v2, err := upstreamSpeaksV2(ctx, rq.Host, rq)
	if err != nil {
		return v2Listing{}, err
	}
	if v2 {
		r, err := f.v2Reader(rq, lowerID)
		if err != nil {
			return v2Listing{}, err
		}
		feed, err := r.feed(ctx)
		if errs.KindOf(err) == errs.NotFound {
			return v2Listing{}, nil
		}
		if err != nil {
			return v2Listing{}, err
		}
		return feed.listing(ctx, r.budget(ctx))
	}
	idx, err := storedDocument(ctx, rq, RegistrationIndexPath(lowerID))
	if errs.KindOf(err) == errs.NotFound {
		return v2Listing{}, nil
	}
	if err != nil {
		return v2Listing{}, err
	}
	bounds, err := f.pageBounds(ctx, rq, lowerID, idx)
	if err != nil {
		return v2Listing{}, err
	}
	pages, err := storedPages(ctx, rq, lowerID, bounds, false)
	if err != nil {
		return v2Listing{}, err
	}
	vs, err := remoteVersions(ctx, lowerID, idx, pages, remote.NewBudget(ctx, MaxDocumentBytes))
	return v2Listing{versions: vs}, err
}
