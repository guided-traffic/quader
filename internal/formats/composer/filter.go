package composer

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// readable is the one filter every list of the format goes through (R-COMPOSER-005, R-AUTHZ-016): a package's documents list only the
// versions it keeps of vs, the live versions of the package name.
//
//   - The view of the request's documents (formats.DocumentView): the exposure rules of its endpoint (R-EP-018) and the delivery rules of
//     its repository (R-CUR-003), on the name and the version as written, so that a document names no version the same caller could not
//     download there.
//   - The caller's read of the version's archive (R-AUTHZ-016: a list names only what the caller may read). A version is decided by its
//     archive, the file that is the version (FetchLeadFile).
func readable(ctx context.Context, rq *formats.Request, name string, vs []formats.VersionRow) ([]formats.VersionRow, error) {
	return keepReadable(ctx, rq, name, vs, false, func(v formats.VersionRow) (string, string) { return v.Version, archivePath(name, v.Version) })
}

// keepReadable is readable over any list of a package's versions, each named by its version as written and its archive's path (of a
// remote's entry, `dist/…`). all says that the caller reads every file of the repository (its read scope's ReadAll), so that no path is
// asked.
func keepReadable[T any](ctx context.Context, rq *formats.Request, name string, vs []T, all bool, of func(T) (version, path string)) ([]T, error) {
	view := formats.DocumentView(rq)
	candidates := make([]T, 0, len(vs))
	paths := make([]string, 0, len(vs))
	for _, v := range vs {
		version, path := of(v)
		if view != nil && (!view.Package(name) || !view.Version(name, version)) {
			continue
		}
		candidates, paths = append(candidates, v), append(paths, path)
	}
	if len(paths) == 0 || all {
		return candidates, nil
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
