package gomod

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// readable is the one filter every list of the format goes through, so that @latest is chosen among what it keeps: the versions of
// module, in the order given, that the caller may read and the request may see.
//
//   - The caller's read of each version's zip (R-AUTHZ-016: a list names only what the caller may read). A version is decided by its zip,
//     the file that is the version (FetchLeadFile).
//   - The view of the request's documents (formats.DocumentView): the exposure rules of its endpoint (R-GO-021, R-EP-018) and the delivery
//     rules of its repository (R-CUR-003), so that a document lists no version the same caller could not download there.
func readable(ctx context.Context, rq *formats.Request, module string, versions []formats.VersionRow) ([]formats.VersionRow, error) {
	view := formats.DocumentView(rq)
	if len(versions) == 0 || (view != nil && !view.Package(module)) {
		return nil, nil
	}
	paths := make([]string, 0, len(versions))
	kept := make([]formats.VersionRow, 0, len(versions))
	for _, v := range versions {
		if view != nil && !view.Version(module, v.Version) {
			continue
		}
		if p, ok := ZipPath(module, v.Version); ok {
			paths = append(paths, p)
			kept = append(kept, v)
		}
	}
	if len(kept) == 0 {
		return nil, nil
	}
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return nil, err
	}
	out := kept[:0]
	for i, v := range kept {
		if allowed[i] {
			out = append(out, v)
		}
	}
	return out, nil
}
