package rubygems

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/qname"
)

// readAccess decides a caller's read of a document that draws on the gems of many names: versions, names and the specs files
// (R-GEMS-005, R-GEMS-006, R-AUTHZ-016). all is true for a caller who reads every gem of the repository, whose answer readable need not
// filter by grant. A caller whose read depends on the gem passes with all false, and readable decides the files. A caller who reads no gem
// of it gets the refusal the read of the path gets (the challenge for the anonymous caller, 404 for another).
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
	return false, notFound("gem the caller may read")
}

// listed is a file a list of the format names: the gem's name, the version as published and the platform (gemver.Ruby for a pure gem).
type listed struct {
	name, version, platform string
}

// full is the file's full name: <name>-<version>[-<platform>].
func (l listed) full() string {
	if l.platform == gemver.Ruby || l.platform == "" {
		return l.name + "-" + l.version
	}
	return l.name + "-" + l.version + "-" + l.platform
}

// gemPath is the path of the file's .gem: gems/<full>.gem.
func (l listed) gemPath() string { return "gems/" + l.full() + ".gem" }

// readable is the one filter every list of the format goes through (R-GEMS-005, R-GEMS-006): the lines of versions and of an info file,
// names and the tuples of the specs files. It reports, for each file given, whether the caller may read it and the request may see it.
//
//   - The caller's read of the file's .gem (R-AUTHZ-016: a list names only what the caller may read). A file is decided by its .gem,
//     the whole version for its platform (FetchAnyFile).
//   - The view of the request's documents (formats.DocumentView): the exposure rules of its endpoint (R-EP-018) and the delivery rules
//     of its repository (R-CUR-003), on the name and the version, so that a list names no file the same caller could not download there.
func readable(ctx context.Context, rq *formats.Request, files []listed, all bool) ([]bool, error) {
	out := make([]bool, len(files))
	view := formats.DocumentView(rq)
	paths := make([]string, 0, len(files))
	at := make([]int, 0, len(files))
	for i, f := range files {
		if view != nil && (!view.Package(f.name) || !view.Version(f.name, f.version)) {
			continue
		}
		paths, at = append(paths, f.gemPath()), append(at, i)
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
