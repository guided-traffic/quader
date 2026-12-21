package cran

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
)

// nameFilter says whether a caller may see a name in a list of the repository: a contrib directory's index and Meta/archive.rds
// (R-CRAN-008, R-CRAN-009, R-AUTHZ-016). Nil lets every name pass: the caller reads every package of the repository. Every list of the
// format passes it, the remote's and the virtual's included; the endpoint's exposure of single versions joins it with the exposure view
// (R-CRAN-026, package CRAN-10).
type nameFilter func(name string) bool

// listView decides a caller's read of a list of the packages of several names (R-CRAN-008, R-AUTHZ-005, R-AUTHZ-009). It returns a nil
// filter for a caller who reads every package of the repository, whose list is the one every such caller gets and is kept in the
// rendition cache (R-ARCH-012). A caller whose read depends on the name passes with the filter of the names it reads: a name the caller
// may not read is absent, as if the repository did not hold it. A caller who reads no package of the repository gets the refusal the
// read of the path gets: the challenge for the anonymous caller (R-CRAN-006), 404 for another. The read check of the path alone would
// refuse the second kind of caller, whose grants name packages and no list.
//
// A CRAN repository's grants narrow by name (catalog.Facts.PatternSubject is the name, and a path pattern narrows no package,
// Q-AUTHZ-343), so the read scope's answer for the name is the caller's read of every file of it.
func listView(ctx context.Context, rq *formats.Request, path string) (filter nameFilter, err error) {
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, []qname.Repo{rq.Repo.Name})
	if err != nil {
		return nil, err
	}
	repo := rq.Repo.Name
	switch scope.Shape(repo) {
	case formats.ReadAll:
		return nil, nil
	case formats.ReadRows:
		return func(name string) bool { return scope.MayRead(repo, name, "") }, nil
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return nil, err
	}
	return nil, notServed(path)
}
