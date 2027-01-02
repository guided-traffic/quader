package vsx

import (
	"cmp"
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// How every answer reads an extension, whatever the repository's class:
//
//	local   ─▶ its rows                                  (nothing to read first)
//	remote  ─▶ the document and pages through the engine ─▶ its rows
//	virtual ─▶ the engine's merge over the members        (virtual.go), which names the member of each version

// listing is an extension as an answer reads it. Of a virtual repository it says where each version comes from.
type listing struct {
	rows.Listed
	// from is the member each version and platform (platformVersion) comes from; nil where the repository is no virtual one.
	from map[string]string
	// refused is the member whose delivery rules hold back a version nothing lists.
	refused map[string]string
	// partial says that a remote member could not be asked, status is the merge's Cache-Status.
	partial bool
	status  string
}

// missing is the answer for a version the listing does not name: the refusal of the member that holds it back, 502 where a member could
// not be asked and may hold it (R-REPO-019 step 7), 404 otherwise.
func (l listing) missing(rq *formats.Request, version string, kind rules.RefusalKind, what string) error {
	if m := l.refused[version]; m != "" {
		mrq, err := memberRequest(rq, m)
		if err != nil {
			return err
		}
		if mrq != nil {
			if err := formats.Undelivered(mrq, l.Folded, version, kind); err != nil {
				return err
			}
		}
	}
	if l.partial {
		return memberLeftOut(l.Folded, l.status)
	}
	return notFound(what)
}

// memberLeftOut is the 502 of a merge that names nothing asked for while a member could not be asked.
func memberLeftOut(id, status string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
		"A remote member of this repository could not be asked, and no other member has what was asked of "+id+".",
		errs.WithHeader("Cache-Status", status))
}

// readListed reads one extension: 404 where the repository holds none, a member's refusal where its delivery rules hold back all of it, and
// the refusal of a remote whose documents of it the object store did not take while no row names a version.
func readListed(ctx context.Context, rq *formats.Request, st Store, e extension) (listing, error) {
	class := rq.RepoRef().Class
	if class == formats.Virtual {
		return readVirtual(ctx, rq, e)
	}
	found, missing, err := readExtension(ctx, rq, e)
	if err != nil {
		return listing{}, err
	}
	var ls []rows.Listed
	if found {
		if ls, err = st.Extensions(ctx, nil, rq.RepoRef().ID, []string{e.id()}); err != nil {
			return listing{}, err
		}
	}
	if missing != nil && (len(ls) == 0 || len(ls[0].Versions) == 0) {
		return listing{}, missing
	}
	if len(ls) == 0 || class == formats.Local && len(ls[0].Versions) == 0 {
		return listing{}, notFound("extension " + e.id())
	}
	return listing{Listed: ls[0]}, nil
}

// readVirtual reads the merge of an extension for the caller: the versions of every member it may read, the facts of the member whose
// version is the newest the caller's view keeps (Q-VSX-30).
func readVirtual(ctx context.Context, rq *formats.Request, e extension) (listing, error) {
	p := formats.Path{Path: e.document()}
	m, err := rq.Host.Resolver().Metadata(ctx, rq, p, formats.PathInfo{Kind: formats.PathMetadata, Package: e.id()}, "")
	if err != nil {
		return listing{}, err
	}
	x, err := decodeVirtual(m.Bytes)
	if err != nil {
		return listing{}, err
	}
	l := listing{
		Listed: rows.Listed{Extension: rows.Extension{Folded: e.id()}}, from: make(map[string]string, len(x.Entries)), refused: x.Refused,
		partial: m.Partial, status: m.CacheStatus,
	}
	for _, v := range x.Entries {
		l.Versions = append(l.Versions, v.Row)
		l.from[platformVersion(v.Row)] = v.Member
	}
	if len(l.Versions) == 0 {
		if m.Partial {
			return listing{}, memberLeftOut(e.id(), m.CacheStatus)
		}
		return listing{}, notFound("extension " + e.id())
	}
	facts := l.from[platformVersion(l.Versions[0])]
	if kept := keptVersions(rq, l.Listed); len(kept) > 0 {
		facts = l.from[platformVersion(kept[0])]
	}
	for _, h := range x.Holders {
		if h.Member == facts {
			l.Extension = rows.Extension{Folded: e.id(), Namespace: h.Namespace, Name: h.Name, DisplayName: h.DisplayName, Facts: h.Facts}
		}
	}
	return l, nil
}

// listings are the extensions an answer names, in order. partial says that a member of a virtual repository could not be asked for one of
// them; failed is the first failure, for an answer that names nothing.
type listings struct {
	found   []listing
	partial bool
	failed  error
}

// orFailure is the answer's failure where it names nothing and one extension could not be read.
func (ls listings) orFailure(n int) error {
	if n > 0 {
		return nil
	}
	return ls.failed
}

// readListings reads the extensions given, in order: those the caller may read and the view lists. One nobody holds, one the delivery
// rules hold back and one that cannot be read, or of which a remote has no row because the object store took no document of it, are left out.
func readListings(ctx context.Context, rq *formats.Request, st Store, order []extension) (listings, error) {
	var out listings
	order, err := readableExtensions(ctx, rq, order)
	if err != nil || len(order) == 0 {
		return out, err
	}
	virtual := rq.RepoRef().Class == formats.Virtual
	merged, found, missing := make([]listing, len(order)), make([]bool, len(order)), make([]error, len(order))
	failed := atOnce(ctx, len(order), func(i int) error {
		var err error
		if !virtual {
			found[i], missing[i], err = readExtension(ctx, rq, order[i])
			return err
		}
		merged[i], err = readVirtual(ctx, rq, order[i])
		if found[i] = err == nil; errs.KindOf(err) == errs.NotFound || errs.IsRuleRefusal(err) {
			return nil
		}
		return err
	})
	var ids []string
	for i, e := range order {
		switch {
		case failed[i] != nil:
			out.failed = cmp.Or(out.failed, failed[i])
			out.partial = out.partial || virtual
		case found[i] && virtual:
			out.found = append(out.found, merged[i])
			out.partial = out.partial || merged[i].partial
		case found[i]:
			ids = append(ids, e.id())
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	ls, err := st.Extensions(ctx, nil, rq.RepoRef().ID, ids)
	if err != nil {
		return listings{}, err
	}
	byID := make(map[string]rows.Listed, len(ls))
	for _, l := range ls {
		byID[l.Folded] = l
	}
	for i, e := range order {
		switch l, ok := byID[e.id()]; {
		case ok && (len(l.Versions) > 0 || missing[i] == nil):
			out.found = append(out.found, listing{Listed: l})
		default:
			out.failed = cmp.Or(out.failed, missing[i])
		}
	}
	return out, nil
}
