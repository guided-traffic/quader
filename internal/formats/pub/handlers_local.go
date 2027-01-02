package pub

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
	"github.com/guided-traffic/quader/internal/workmem"
)

// handleListing is GET and HEAD of api/packages/<name> (R-PUB-007) on every class: the listing of the versions the caller may read,
// rendered at the request. A name the repository does not hold, in that spelling, and a package of which the caller reads no version
// answer 404 with the JSON body.
func (f *Format) handleListing(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if negotiated(w, rq) {
		return nil
	}
	m := readMeter(ctx)
	defer m.Release()
	l, err := f.servedListing(ctx, m, rq, w, rq.Params.Get(paramName))
	if err != nil {
		return err
	}
	body, err := renderServed(ctx, rq, l, f.now())
	if err != nil {
		return err
	}
	return writeDoc(w, rq, body, keptPublic(ctx, rq, l))
}

// handleVersion is GET and HEAD of api/packages/<name>/versions/<version> (R-PUB-008, Q-PUB-16) on every class: the version's object of
// the listing the caller reads, 404 where the listing does not hold it.
func (f *Format) handleVersion(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if negotiated(w, rq) {
		return nil
	}
	name, v := rq.Params.Get(paramName), rq.Params.Get(paramVersion)
	m := readMeter(ctx)
	defer m.Release()
	l, err := f.servedListing(ctx, m, rq, w, name)
	if err != nil {
		return err
	}
	listing, err := renderServed(ctx, rq, l, f.now())
	if err != nil {
		return err
	}
	entry, found, err := versionEntry(listing, v)
	switch {
	case err != nil:
		return err
	case !found:
		return notFound("version " + v + " of " + name)
	}
	return writeDoc(w, rq, entry, keptPublic(ctx, rq, l))
}

// servedListing is the listing of a package for the caller of rq by the class of the repository: what the listing, a version's document
// and the advisories are made of. What a remote's is read into is charged to m, which the caller releases once its answer is rendered.
func (f *Format) servedListing(ctx context.Context, m *workmem.Meter, rq *formats.Request, w http.ResponseWriter, name string) (Listing, error) {
	switch classOf(rq) {
	case formats.Remote:
		return remoteListingOf(ctx, m, rq, w, name)
	case formats.Virtual:
		return f.virtualListingOf(ctx, rq, w, name)
	default:
		return localListingOf(ctx, rq, name)
	}
}

// classOf is the class of the request's repository; local where the request names none, as in a unit test of one handler.
func classOf(rq *formats.Request) formats.Class {
	if rq.Repo == nil {
		return formats.Local
	}
	return rq.Repo.Class
}

// keptPublic reports whether a shared cache may keep a document made of the listing (R-PUB-007): the one every caller without a credential
// gets of a repository readable without one, no member missing from it, which the next request may complete (R-REPO-019 step 7), and no
// member's part cut to what it stores.
func keptPublic(ctx context.Context, rq *formats.Request, l Listing) bool {
	return !l.Partial && !l.Restricted && rq.Subject.Anonymous && rq.Host.ReadableAnonymously(ctx, rq)
}

// localListingOf is the listing of a local repository's package for the caller of rq (R-PUB-007): the package's read decided, the live
// versions passed through readable and joined with the format's rows, in pub's order.
func localListingOf(ctx context.Context, rq *formats.Request, name string) (Listing, error) {
	read := []formats.Action{formats.ActionRead}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: listingPath(name), Actions: read}); err != nil {
		return Listing{}, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return Listing{}, err
	}
	repo := rq.RepoRef()
	vs, _, err := rq.Host.Packages().Versions(ctx, repo, name)
	if err != nil {
		return Listing{}, err
	}
	kept, err := readable(ctx, rq, name, vs)
	if err != nil {
		return Listing{}, err
	}
	if len(kept) == 0 {
		return Listing{}, notFound("package " + name)
	}
	pkg, found, err := st.Package(ctx, nil, repo.ID, names.Fold(name))
	switch {
	case err != nil:
		return Listing{}, err
	case !found || pkg.Name != name:
		return Listing{}, notFound("package " + name)
	}
	rs, err := st.Versions(ctx, nil, repo.ID, pkg.Fold)
	if err != nil {
		return Listing{}, err
	}
	want := make(map[string]bool, len(kept))
	for _, v := range kept {
		want[v.Version] = true
	}
	links := rq.Host.Links(rq)
	l := Listing{Name: name, Discontinued: pkg.Discontinued, ReplacedBy: pkg.ReplacedBy}
	for _, r := range rs {
		if r.State != rows.StateLive || !want[r.Version] {
			continue
		}
		l.Versions = append(l.Versions, Entry{
			Version: r.Version, Retracted: r.Retracted, ArchiveURL: links.Path(archivePath(name, r.Version)), SHA256: r.SHA256,
			Pubspec: r.Pubspec, Published: r.PublishedAt,
		})
	}
	if len(l.Versions) == 0 {
		return Listing{}, notFound("package " + name)
	}
	return l, nil
}
