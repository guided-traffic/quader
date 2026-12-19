package composer

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// readable is the one filter every list of the format goes through (R-COMPOSER-005, R-COMPOSER-027, R-AUTHZ-016): a package's documents
// list only the versions it keeps of vs, the live versions of the package name; the advisories' answer names only the packages
// listedName keeps.
//
//   - The view of the request's documents (formats.DocumentView): the exposure rules of its endpoint (R-EP-018) and the delivery rules of
//     its repository (R-CUR-003), on the name and the normalized version (versionCanon: a rule's version is written in that form), so
//     that a document names no version the same caller could not download there.
//   - The caller's read of the version's archive (R-AUTHZ-016: a list names only what the caller may read). A version is decided by its
//     archive, the file that is the version (FetchLeadFile).
func readable(ctx context.Context, rq *formats.Request, name string, vs []formats.VersionRow) ([]formats.VersionRow, error) {
	return keepReadable(ctx, rq, name, vs, false, func(v formats.VersionRow) (string, string) { return v.Version, archivePath(name, v.Version) })
}

// listedName reports whether the view of the request's documents (formats.DocumentView) lets a package's name through: the advisories'
// answer withholds a name an endpoint's rules or the repository's delivery rules hide, as its documents do (R-COMPOSER-027).
func listedName(rq *formats.Request, name string) bool {
	view := formats.DocumentView(rq)
	return view == nil || view.Package(name)
}

// visibleVersion reports whether the view of the request's documents lets a version of a package through, by its normalized version: an
// endpoint's rules and the repository's delivery rules compare a version in the format's canonical form (versionCanon), so 1.0.0 meets a
// rule's 1.0.0.0 (R-COMPOSER-027, R-EP-012).
func visibleVersion(view formats.ExposureView, name, version string) bool {
	if view == nil {
		return true
	}
	if n, ok := (versionCanon{}).Canonical(version); ok {
		version = n
	}
	return view.Package(name) && view.Version(name, version)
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
		if !visibleVersion(view, name, version) {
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
