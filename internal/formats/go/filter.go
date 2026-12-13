package gomod

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// readable is the one filter every list of the format goes through (R-AUTHZ-016: a list names only what the caller may read): the
// versions of module whose zip the caller may read, in the order given. A version is decided by its zip, the file that is the version
// (FetchLeadFile).
func readable(ctx context.Context, rq *formats.Request, module string, versions []formats.VersionRow) ([]formats.VersionRow, error) {
	if len(versions) == 0 {
		return nil, nil
	}
	paths := make([]string, 0, len(versions))
	kept := make([]formats.VersionRow, 0, len(versions))
	for _, v := range versions {
		if p, ok := ZipPath(module, v.Version); ok {
			paths = append(paths, p)
			kept = append(kept, v)
		}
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
