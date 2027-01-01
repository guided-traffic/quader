package pub

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The answers of a remote (R-PUB-014 to R-PUB-016): a package's listing rendered from the stored upstream listing and the remote's rows,
// a version's document cut from it, and an archive fetched once from the address its listing names. A version the remote holds that
// the upstream's listing no longer names stays listed from its row (Q-REPO-494), and R-REPO-079's mark says the upstream no longer
// offers it.
//
//	api/packages/<name> ─▶ read, rules, exposure ─▶ Metadata(the listing) ─▶ its versions ─┬─ the held rows ─▶ readable ─▶ rewriteListing
//	                                              404 remembered 600 s     ─▶ none ────────┘
//	packages/<name>/versions/<v>.tar.gz ─▶ read, rules, exposure ─▶ Artifact (BeforeArtifact: the listing's archive_sha256); HEAD a probe

// remoteListingOf is a remote's listing of a package for the caller of rq (R-PUB-015): the package's read and its delivery decided, the
// upstream's listing through the engine, charged to m, the held versions from the rows, every version passed through readable.
func remoteListingOf(ctx context.Context, m *workmem.Meter, rq *formats.Request, w http.ResponseWriter, name string) (Listing, error) {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: listingPath(name), Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return Listing{}, err
	}
	if err := formats.Undelivered(rq, name, "", rules.KindDocument); err != nil {
		return Listing{}, err
	}
	if view := formats.DocumentView(rq); view != nil && !view.Package(name) {
		return Listing{}, notFound("package " + name)
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return Listing{}, err
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: listingPath(name)}, "")
	if err != nil {
		return Listing{}, err
	}
	if doc.Status.Header != "" {
		w.Header().Set("Cache-Status", doc.Status.Header)
	}
	var up *upstreamListing
	if !doc.Status.Negative {
		b, err := doc.Bytes(ctx)
		if err != nil {
			return Listing{}, err
		}
		if up, err = readUpstreamListing(m, b, name); err != nil {
			return Listing{}, err
		}
	}
	pkg, stored, _, err := storedVersions(ctx, rq.Host, st, rq.RepoRef(), name)
	if err != nil {
		return Listing{}, err
	}
	var candidates []formats.VersionRow
	if up != nil {
		for _, e := range up.entries {
			candidates = append(candidates, formats.VersionRow{Version: e.version})
		}
	}
	for _, r := range stored {
		if up == nil || !hasEntry(up, r.Version) {
			candidates = append(candidates, formats.VersionRow{Version: r.Version})
		}
	}
	readOK, err := readable(ctx, rq, name, candidates)
	if err != nil {
		return Listing{}, err
	}
	kept := make(map[string]bool, len(readOK))
	for _, v := range readOK {
		kept[v.Version] = true
	}
	links := rq.Host.Links(rq)
	l := rewriteListing(name, up, pkg, stored, kept, func(v string) string { return links.Path(archivePath(name, v)) })
	if len(l.Versions) == 0 {
		return Listing{}, notFound("package " + name)
	}
	return l, nil
}

// hasEntry reports whether the upstream's listing names the version.
func hasEntry(up *upstreamListing, version string) bool {
	_, ok := up.entry(version)
	return ok
}

// storedVersions reads the rows of the live versions a repository holds of name, with the package's row: a local's published ones, and a
// remote's whose archive it stored (commitFill). A name the repository holds in another spelling holds none. own counts the live versions
// that are no copies of an upstream's.
func storedVersions(ctx context.Context, h formats.Host, st Store, repo formats.RepoRef, name string) (_ rows.Package, _ []rows.Version, own int, _ error) {
	pkg, found, err := st.Package(ctx, nil, repo.ID, names.Fold(name))
	if err != nil || !found || pkg.Name != name {
		return rows.Package{}, nil, 0, err
	}
	live, _, err := h.Packages().Versions(ctx, repo, name)
	if err != nil || len(live) == 0 {
		return pkg, nil, 0, err
	}
	want := make(map[string]bool, len(live))
	for _, v := range live {
		want[v.Version] = true
	}
	rs, err := st.Versions(ctx, nil, repo.ID, pkg.Fold)
	if err != nil {
		return rows.Package{}, nil, 0, err
	}
	out := rs[:0]
	for _, r := range rs {
		if r.State == rows.StateLive && want[r.Version] {
			out = append(out, r)
		}
	}
	return pkg, out, formats.OwnVersions(live), nil
}

// handleRemoteArchive is GET and HEAD of an archive on a remote (R-PUB-014, R-PUB-016): the stored item, or one fetch from the address
// its listing names, checked against the listing's archive_sha256 (BeforeArtifact); a version the delivery rules hold back is refused
// before anything is asked of the upstream. A HEAD names its version without fetching more of it: a probe (R-REPO-065), whose download
// the host decides.
func (f *Format) handleRemoteArchive(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, v := rq.Params.Get(paramName), rq.Params.Get(paramVersion)
	p := formats.Path{Path: rq.Path.Path}
	target := formats.Target{Package: name, Version: v, Path: p.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if err := formats.Undelivered(rq, name, v, rules.KindArtifact); err != nil {
		return err
	}
	if view := formats.DocumentView(rq); view != nil && (!view.Package(name) || !view.Version(name, v)) {
		return notFound("archive of " + name + " " + v)
	}
	if err := rq.Host.Remote().Artifact(ctx, rq, p, formats.Digests{}, immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: name, Version: v, Files: []formats.Path{p}})
	}
	return nil
}
