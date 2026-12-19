package pub

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// handleListing is GET and HEAD of api/packages/<name> (R-PUB-007): the listing of the versions the caller may read, rendered from the
// rows at the request. A name the repository does not hold, in that spelling, and a package of which the caller reads no version answer
// 404 with the JSON body.
func (f *Format) handleListing(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if negotiated(w, rq) {
		return nil
	}
	body, err := localListing(ctx, rq, rq.Params.Get(paramName))
	if err != nil {
		return err
	}
	return writeDoc(w, rq, body, rq.Host.ReadableAnonymously(ctx, rq))
}

// handleVersion is GET and HEAD of api/packages/<name>/versions/<version> (R-PUB-008, Q-PUB-16): the version's object of the listing
// the caller reads, 404 where the listing does not hold it.
func (f *Format) handleVersion(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if negotiated(w, rq) {
		return nil
	}
	name, v := rq.Params.Get(paramName), rq.Params.Get(paramVersion)
	listing, err := localListing(ctx, rq, name)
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
	return writeDoc(w, rq, entry, rq.Host.ReadableAnonymously(ctx, rq))
}

// handleAdvisories is GET and HEAD of api/packages/<name>/advisories (R-PUB-020). The listing names no advisoriesUpdated until the
// advisories of package PUB-8, so the client asks none; whoever asks is answered 404 after the read of the package is decided.
func (f *Format) handleAdvisories(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if negotiated(w, rq) {
		return nil
	}
	name := rq.Params.Get(paramName)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	return notFound("advisories of " + name)
}

// localListing renders the listing of a local repository's package for the caller of rq (R-PUB-007): the package's read decided, the
// live versions passed through readable and joined with the format's rows, in pub's order.
func localListing(ctx context.Context, rq *formats.Request, name string) ([]byte, error) {
	read := []formats.Action{formats.ActionRead}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: listingPath(name), Actions: read}); err != nil {
		return nil, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	repo := rq.RepoRef()
	vs, _, err := rq.Host.Packages().Versions(ctx, repo, name)
	if err != nil {
		return nil, err
	}
	kept, err := readable(ctx, rq, name, vs)
	if err != nil {
		return nil, err
	}
	if len(kept) == 0 {
		return nil, notFound("package " + name)
	}
	pkg, found, err := st.Package(ctx, nil, repo.ID, names.Fold(name))
	switch {
	case err != nil:
		return nil, err
	case !found || pkg.Name != name:
		return nil, notFound("package " + name)
	}
	rs, err := st.Versions(ctx, nil, repo.ID, pkg.Fold)
	if err != nil {
		return nil, err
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
		return nil, notFound("package " + name)
	}
	return renderListing(l)
}
