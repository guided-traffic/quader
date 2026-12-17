package cargo

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/qname"
)

// readAccess decides a caller's read of a document that draws on the crates of several names: the search (R-CARGO-014, R-AUTHZ-016). all
// is true for a caller who reads every crate of the repository, whose answer readable need not filter by grant. A caller whose read
// depends on the crate passes with all false, and readable decides the names. A caller who reads no crate of it gets the refusal the read
// of the path gets (the challenge for the anonymous caller, 404 for another). The read check of the path alone would refuse the second
// kind of caller, whose grant names crates and no document.
func readAccess(ctx context.Context, rq *formats.Request) (all bool, err error) {
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, []qname.Repo{rq.Repo.Name})
	if err != nil {
		return false, err
	}
	switch scope.Shape(rq.Repo.Name) {
	case formats.ReadAll:
		return true, nil
	case formats.ReadRows:
		return false, nil
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return false, err
	}
	return false, notFound("crate the caller may read")
}

// listed is a crate version a list of the format names: the crate's canonical name and spelling and the version as published.
type listed struct {
	canonical, name, version string
}

// readable is the one filter every list of the format goes through (R-CARGO-006, R-CARGO-014): an index file's lines, the search's crates
// and their max_version. It reports, for each version given, whether the caller may read it and the request may see it.
//
//   - The caller's read of the version's .crate (R-AUTHZ-016: a list names only what the caller may read). A version is decided by its
//     .crate, the file that is the version (FetchLeadFile).
//   - The view of the request's documents (formats.DocumentView): the exposure rules of its endpoint (R-EP-018) and the delivery rules
//     of its repository (R-CUR-003), on the canonical name and the version, so that a list names no version the same caller could not
//     download there.
func readable(ctx context.Context, rq *formats.Request, vs []listed, all bool) ([]bool, error) {
	out := make([]bool, len(vs))
	view := formats.DocumentView(rq)
	paths := make([]string, 0, len(vs))
	at := make([]int, 0, len(vs))
	for i, v := range vs {
		if view != nil && (!view.Package(v.canonical) || !view.Version(v.canonical, v.version)) {
			continue
		}
		paths, at = append(paths, names.CratePath(v.name, v.version)), append(at, i)
	}
	if all {
		for _, i := range at {
			out[i] = true
		}
		return out, nil
	}
	if len(paths) == 0 {
		return out, nil
	}
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return nil, err
	}
	for j, i := range at {
		out[i] = allowed[j]
	}
	return out, nil
}
