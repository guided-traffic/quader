package conan

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/qname"
)

// readAccess decides a caller's read of the recipe search, which draws on the references of many names (R-CONAN-006, R-AUTHZ-016). all is
// true for a caller who reads every package of the repository, whose answer readable need not filter by grant. A caller whose read depends
// on the name passes with all false, and readable decides the references. A caller who reads no package of it gets the refusal the read of
// the path gets (the challenge for the anonymous caller, 404 for another).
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
	return false, notFound("recipe the caller may read")
}

// readReference decides the read of a document of one reference, and of everything below it: the caller's grant on the name with the
// repository's patterns, then what readable keeps of the request's view. A reference it hides is 404.
func readReference(ctx context.Context, rq *formats.Request, ref refs.Ref) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{
		Package: ref.Name, Version: ref.VersionText(), Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead},
	}); err != nil {
		return err
	}
	ok, err := readable(ctx, rq, []refs.Ref{ref}, true)
	if err == nil && !ok[0] {
		err = notFound("reference " + ref.String())
	}
	return err
}

// readable is the one filter every list of the format goes through (R-CONAN-006, R-CONAN-019, R-CONAN-021). It reports, for each
// reference, whether the caller may read it and the request may see it; all spares the caller's grants, as readAccess found them.
//
//   - The view of the request's documents (formats.DocumentView): the exposure rules of its endpoint (R-EP-018) and the delivery rules of
//     its repository (R-CUR-003), on the name and the version as Quader names it, so that a list names no reference the same caller could
//     not install there.
//   - The caller's read with the repository's include and exclude patterns (R-AUTHZ-016: a list names only what the caller may read),
//     decided on the reference's latest, the one document every class has of a reference before it has read a revision of it.
func readable(ctx context.Context, rq *formats.Request, list []refs.Ref, all bool) ([]bool, error) {
	out := make([]bool, len(list))
	view := formats.DocumentView(rq)
	paths := make([]string, 0, len(list))
	at := make([]int, 0, len(list))
	for i, r := range list {
		if view != nil && (!view.Package(r.Name) || !view.Version(r.Name, r.VersionText())) {
			continue
		}
		paths, at = append(paths, pathConans+"/"+r.Path()+"/"+segLatest), append(at, i)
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
