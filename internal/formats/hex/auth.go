package hex

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
)

// The repository's credentials (R-HEX-007, Q-HEX-8): every route declares the scheme bare, so the token Mix and rebar3 send without a
// scheme is read as a Quader token beside Bearer and Basic; an empty Authorization is no credential. An anonymous caller who may not
// read is challenged (401, challenge in errors.go) and never told what the repository holds (R-AUTHZ-009).

// readAccess decides a caller's read of a resource that draws on the releases of several names, or of none: names, versions, the
// Package of one name, public_key and the installs file (R-HEX-006, R-HEX-009, R-HEX-012, R-AUTHZ-016). all is true for a caller who
// reads every release of the repository, whose answer readable need not filter by grant. A caller whose read depends on the package
// passes with all false, and readable decides the releases. A caller who reads no release of it gets the refusal the read of the path
// gets (the challenge for the anonymous caller, 404 for another). A virtual repository holds no release: the read of its path decides, and
// each release is decided on the member it comes from (shown, virtual.go).
func readAccess(ctx context.Context, rq *formats.Request) (all bool, err error) {
	virtual := rq.RepoRef().Class == formats.Virtual
	if !virtual {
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
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return false, err
	}
	if virtual {
		return false, nil
	}
	return false, notServed("package the caller may read")
}

// readsAll reports a caller who reads every release of the repository, whose answer readable need not filter by grant.
func readsAll(ctx context.Context, rq *formats.Request) (bool, error) {
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, []qname.Repo{rq.Repo.Name})
	if err != nil {
		return false, err
	}
	return scope.Shape(rq.Repo.Name) == formats.ReadAll, nil
}

// visible are the releases of one package, each with its version, that the caller may read and the request may see, in their order; 404
// when there is none.
func visible[T any](ctx context.Context, rq *formats.Request, name string, rs []T, version func(T) string) ([]T, error) {
	all, err := readsAll(ctx, rq)
	if err != nil {
		return nil, err
	}
	keys := make([]release, len(rs))
	for i, r := range rs {
		keys[i] = release{name: name, version: version(r)}
	}
	ok, err := readable(ctx, rq, keys, all)
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(rs))
	for i, r := range rs {
		if ok[i] {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return nil, notServed("release of " + short(name) + " the caller may read")
	}
	return out, nil
}

// release names a release of a resource: its package and version.
type release struct{ name, version string }

// readable is the one filter every registry resource goes through (R-HEX-012, R-HEX-025): it reports, for each release given, whether
// the caller may read it and the request may see it.
//
//   - The caller's read of the release's tarball (R-AUTHZ-016: a list names only what the caller may read). A release is decided by its
//     tarball, the file that is the version (FetchLeadFile).
//   - The view of the request's documents (formats.DocumentView): the exposure rules of its endpoint (R-EP-018) and the delivery rules
//     of its repository (R-CUR-003), so that a resource names no release the same caller could not download there.
func readable(ctx context.Context, rq *formats.Request, rs []release, all bool) ([]bool, error) {
	out := make([]bool, len(rs))
	view := formats.DocumentView(rq)
	paths := make([]string, 0, len(rs))
	at := make([]int, 0, len(rs))
	for i, r := range rs {
		if view != nil && (!view.Package(r.name) || !view.Version(r.name, r.version)) {
			continue
		}
		paths, at = append(paths, TarballPath(r.name, r.version)), append(at, i)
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
