package cran

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/qname"
)

// nameFilter says whether a caller may see a name in a list of the repository: a contrib directory's index and Meta/archive.rds
// (R-CRAN-008, R-CRAN-009, R-AUTHZ-016). Nil lets every name pass: the caller reads every package of the repository. Every list of the
// format passes it, the remote's and the virtual's included; the endpoint's exposure of single versions joins it with the exposure view
// (fileView, R-CRAN-026).
type nameFilter func(name string) bool

// callerView is what a caller whose read depends on the name reads of a repository: the names its lists are filtered by and, where the
// caller's read scope states one, the read set they are kept under (Q-CRAN-21610). A nil view reads every name.
type callerView struct {
	reads nameFilter
	set   formats.ReadSet
}

// readsOf is the view of a repository whose read the scope decides by the package. With a read set the set alone filters, so a list kept
// under its fingerprint is what every caller of the set would render.
func readsOf(scope formats.ReadScope, repo qname.Repo) *callerView {
	if set, ok := scope.ReadSet(repo); ok {
		return &callerView{reads: set.Reads, set: set}
	}
	return &callerView{reads: func(name string) bool { return scope.MayRead(repo, name, "") }}
}

// names is the filter of the view's lists, nil for every name.
func (v *callerView) names() nameFilter {
	if v == nil {
		return nil
	}
	return v.reads
}

// key is k as the key of a list filtered through the view; ok is false for a view without a read set, whose list is kept for no one
// (Q-ARCH-80570).
func (v *callerView) key(k formats.RenditionKey) (key formats.RenditionKey, ok bool) {
	switch {
	case v == nil:
		return k, true
	case v.set == nil:
		return k, false
	}
	k.ReadSet = v.set.Fingerprint()
	return k, true
}

// listView decides a caller's read of a list of the packages of several names (R-CRAN-008, R-AUTHZ-005, R-AUTHZ-009). It returns a nil
// view for a caller who reads every package of the repository, whose list is the one every such caller gets.
// A caller whose read depends on the name passes with the view of the names it reads: a name the caller
// may not read is absent, as if the repository did not hold it. A caller who reads no package of the repository gets the refusal the
// read of the path gets: the challenge for the anonymous caller (R-CRAN-006), 404 for another. The read check of the path alone would
// refuse the second kind of caller, whose grants name packages and no list.
//
// A CRAN repository's grants narrow by name (catalog.Facts.PatternSubject is the name, and a path pattern narrows no package,
// Q-AUTHZ-343), so the read scope's answer for the name is the caller's read of every file of it.
func listView(ctx context.Context, rq *formats.Request, path string) (*callerView, error) {
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, []qname.Repo{rq.Repo.Name})
	if err != nil {
		return nil, err
	}
	repo := rq.Repo.Name
	switch scope.Shape(repo) {
	case formats.ReadAll:
		return nil, nil
	case formats.ReadRows:
		return readsOf(scope, repo), nil
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return nil, err
	}
	return nil, notServed(path)
}

// fileView is the view of the request's documents over a list's files (R-CRAN-026, R-EP-018, R-CUR-003): the exposure rules of its
// endpoint and the delivery rules of its repository (formats.DocumentView), on the name and the version as written, the same decision
// the download of the file gets. A file it hides is no file of the list: a name's newest admitted version is its index entry, the hidden
// ones are absent from the index and from archive.rds, and Archive/ serves what archive.rds lists. Nil lets every file pass. The view
// depends on the endpoint and its rules alone, which the rendition cache's key holds (Endpoint, Exposure), so a list rendered for every
// caller of one endpoint stays one rendition.
type fileView func(name, version string) bool

// filesView is the view of the request's documents, nil where nothing narrows them.
func filesView(rq *formats.Request) fileView {
	view := formats.DocumentView(rq)
	if view == nil {
		return nil
	}
	var last string
	var admitted bool
	return func(name, version string) bool {
		if name != last || last == "" {
			last, admitted = name, view.Package(name)
		}
		return admitted && view.Version(name, version)
	}
}

// directory is a list's reading of a contrib directory's files (Store.Directory) through the view: a file the view hides is passed
// over before file sees it.
func (v fileView) directory(files func(begin func(rows.Revision) error, file func(*rows.File) error) error) func(begin func(rows.Revision) error, file func(*rows.File) error) error {
	if v == nil {
		return files
	}
	return func(begin func(rows.Revision) error, file func(*rows.File) error) error {
		return files(begin, func(f *rows.File) error {
			if !v(f.Name, f.Version) {
				return nil
			}
			return file(f)
		})
	}
}

// admits reports whether the view lets a version of a name pass.
func (v fileView) admits(name, version string) bool { return v == nil || v(name, version) }

// keep is the files of a name the view lets pass.
func (v fileView) keep(fs []rows.File) []rows.File {
	if v == nil {
		return fs
	}
	out := fs[:0:0]
	for _, f := range fs {
		if v(f.Name, f.Version) {
			out = append(out, f)
		}
	}
	return out
}
