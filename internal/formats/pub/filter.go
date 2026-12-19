package pub

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// readable is the one filter every list of the format goes through (R-PUB-007, R-AUTHZ-016): a listing lists only the versions it keeps
// of vs, the live versions of the package name.
//
//   - The view of the request's documents (formats.DocumentView): the exposure rules of its endpoint (R-EP-018) and the delivery rules of
//     its repository (R-CUR-003), on the name and the version as written, so that a listing names no version the same caller could not
//     download there.
//   - The caller's read of the version's archive (R-AUTHZ-016: a list names only what the caller may read), with the repository's include
//     and exclude patterns. A version is decided by its archive, the file that is the version (FetchLeadFile).
func readable(ctx context.Context, rq *formats.Request, name string, vs []formats.VersionRow) ([]formats.VersionRow, error) {
	view := formats.DocumentView(rq)
	candidates := make([]formats.VersionRow, 0, len(vs))
	paths := make([]string, 0, len(vs))
	for _, v := range vs {
		if view != nil && (!view.Package(name) || !view.Version(name, v.Version)) {
			continue
		}
		candidates, paths = append(candidates, v), append(paths, archivePath(name, v.Version))
	}
	if len(paths) == 0 {
		return nil, nil
	}
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return nil, err
	}
	out := candidates[:0]
	for i, v := range candidates {
		if allowed[i] {
			out = append(out, v)
		}
	}
	return out, nil
}
