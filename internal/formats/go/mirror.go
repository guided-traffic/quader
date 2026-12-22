package gomod

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The mirror's discovery (formats/go.md R-GO-013; repositories-and-proxy.md R-REPO-050 to R-REPO-052). The remote adapter implements
// discover.Lister, so that the catalog fact Mirror is true and a remote may run in mode mirror. A module proxy lists no modules and has no
// change feed, so a pass discovers by `names` alone: the module paths the include patterns name literally, to which the engine adds the
// modules the repository holds. A module's plan is its list, read through Upstream.Document as a client's list is, and each listed version's
// .mod and zip, as a probe names them. Nothing here keeps state between calls.
//
//	names ─▶ the include patterns without a wildcard that are module paths the scope admits, sorted, Limit a page
//	plan  ─▶ <emodule>/@v/list (u.Document) ─▶ each listed release's .mod and .zip, newest first; no pseudo-version, which no list names

var _ discover.Lister = remoteAdapter{}

// mirrorDefaultLimit is the page size of a request that names none.
const mirrorDefaultLimit = 1000

// MirrorHosts is empty: a list, a .mod and a zip are the upstream's, a redirected zip is reached under the remote's host rules.
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods offers names alone: no module proxy lists its modules (R-GO-013).
func (remoteAdapter) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodNames}, nil
}

// MirrorReach is ReachNames: the mirror reads no list of packages.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachNames }

// mirrorCursor is the position of a pass: the names already returned.
type mirrorCursor struct {
	Skip int `json:"skip,omitempty"`
}

// MirrorNames returns the next page of the include's module paths; any other method is unavailable.
func (remoteAdapter) MirrorNames(_ context.Context, _ discover.Upstream, rq discover.PageRequest) (discover.Page, error) {
	if rq.Method != discover.MethodNames {
		return discover.Page{}, discover.ErrMethodUnavailable
	}
	var cur mirrorCursor
	if len(rq.Cursor) > 0 {
		if err := json.Unmarshal(rq.Cursor, &cur); err != nil || cur.Skip < 0 {
			return discover.Page{}, errs.E(errs.Invalid, errs.CodeInvalidCursor, "The mirror cursor is not one this format wrote.")
		}
	}
	limit := rq.Limit
	if limit <= 0 {
		limit = mirrorDefaultLimit
	}
	var all []string
	for _, pattern := range rq.Scope.Include {
		name, wildcard := discover.LiteralPrefix(pattern)
		if wildcard || slices.Contains(all, name) || modpath.Check(name) != nil || rq.Scope.Admits == nil || !rq.Scope.Admits(name) {
			continue
		}
		all = append(all, name)
	}
	slices.Sort(all)
	from := min(cur.Skip, len(all))
	to := min(from+limit, len(all))
	page := discover.Page{Names: all[from:to], Done: to == len(all)}
	if !page.Done {
		page.Cursor, _ = json.Marshal(mirrorCursor{Skip: to}) //nolint:errchkjson // a struct of an int always encodes
	}
	return page, nil
}

// MirrorPlan reads the module's list through the remote and plans each listed release's .mod and zip, newest first by R-GO-004's order;
// the engine keeps the versions its bounds keep (R-REPO-052). A module the upstream does not have, or a path that is no module path, is an
// empty plan. The list names no size: a plan has none.
func (remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	vs, _, err := catalogueList(ctx, u, name)
	if err != nil {
		return discover.Plan{Name: name}, err
	}
	vs = slices.DeleteFunc(vs, version.IsPseudo)
	slices.SortFunc(vs, func(a, b string) int { return version.Compare(b, a) })
	plan := discover.Plan{Name: name}
	for _, v := range vs {
		for _, p := range versionFiles(name, v) {
			plan.Items = append(plan.Items, discover.Item{Version: v, Path: p.Path})
		}
	}
	return plan, nil
}
