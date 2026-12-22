package helm

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The mirror's discovery (formats/helm.md R-HELM-016; repositories-and-proxy.md R-REPO-050 to R-REPO-052). The remote adapter implements
// discover.Lister, so that the catalog fact Mirror is true and a remote may run in mode mirror. A chart repository has no change log, so a
// pass lists by `listing`, every chart of the upstream's index, or by `names`, the scope's exact names; a chart's plan is its entries.
// Each page of names reads the index through Upstream.Document, the remote's stored index revalidated once per pass, whose fill writes
// the rows the names and the plans are read from; a plan reads the rows alone, so a pass reads the index once per page of names and not
// once per chart. Nothing here keeps state between calls: every call is idempotent, and the engine may repeat it after a drain or a
// crash.
//
//	listing ─▶ index.yaml (u.Document) ─▶ the rows' chart names the scope admits, after the cursor, Limit a page
//	names   ─▶ index.yaml (u.Document) ─▶ the include patterns without a wildcard
//	plan    ─▶ the chart's rows ─▶ each version's archive, newest first by Helm's order

var _ discover.Lister = remoteAdapter{}

// mirrorDefaultLimit is the page size of a request that names none.
const mirrorDefaultLimit = 1000

// MirrorHosts is empty: the index is the upstream URL's, the archives are reached under the remote's host rules (R-HELM-013).
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods offers listing and names: every chart repository has its index, and none has a feed (R-HELM-016).
func (remoteAdapter) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodListing, discover.MethodNames}, nil
}

// MirrorReach is ReachList: every chart repository has its index.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachList }

// mirrorCursor is the position of a pass: the last name of the page before (listing) or the names already returned (names).
type mirrorCursor struct {
	After string `json:"after,omitempty"`
	Skip  int    `json:"skip,omitempty"`
}

// MirrorNames returns the next page of names of a pass by the method asked for, after the index is brought up to date. An upstream
// without an index ends a listing pass with discovery_unavailable.
func (a remoteAdapter) MirrorNames(ctx context.Context, u discover.Upstream, rq discover.PageRequest) (discover.Page, error) {
	if rq.Method != discover.MethodListing && rq.Method != discover.MethodNames {
		return discover.Page{}, discover.ErrMethodUnavailable
	}
	var cur mirrorCursor
	if len(rq.Cursor) > 0 {
		if err := json.Unmarshal(rq.Cursor, &cur); err != nil || cur.Skip < 0 {
			return discover.Page{}, errs.E(errs.Invalid, errs.CodeInvalidCursor, "The mirror cursor is not one this format wrote.")
		}
	}
	st, repoID, err := a.passPort(u)
	if err != nil {
		return discover.Page{}, err
	}
	_, found, err := u.Document(ctx, fileIndex, "")
	if err != nil {
		return discover.Page{}, err
	}
	limit := rq.Limit
	if limit <= 0 {
		limit = mirrorDefaultLimit
	}
	if rq.Method == discover.MethodNames {
		return mirrorExactNames(rq.Scope, cur.Skip, limit), nil
	}
	if !found {
		return discover.Page{}, discover.ErrMethodUnavailable
	}
	raw, err := st.RemoteChartNames(ctx, repoID, cur.After, limit)
	if err != nil {
		return discover.Page{}, err
	}
	// A page whose names the scope refuses all is empty and not done.
	page := discover.Page{Done: len(raw) < limit}
	for _, n := range raw {
		if rq.Scope.Admits != nil && rq.Scope.Admits(n) {
			page.Names = append(page.Names, n)
		}
	}
	if !page.Done {
		page.Cursor, _ = json.Marshal(mirrorCursor{After: raw[len(raw)-1]}) //nolint:errchkjson // a struct of a string always encodes
	}
	return page, nil
}

// mirrorExactNames returns the include patterns without a wildcard that are chart names the scope admits, sorted, in pages of limit.
// Every pass is full, and the engine adds the charts the repository holds.
func mirrorExactNames(sc discover.Scope, skip, limit int) discover.Page {
	var all []string
	for _, pattern := range sc.Include {
		name, wildcard := discover.LiteralPrefix(pattern)
		if wildcard || slices.Contains(all, name) || names.Check(name) != nil || sc.Admits == nil || !sc.Admits(name) {
			continue
		}
		all = append(all, name)
	}
	slices.Sort(all)
	from := min(skip, len(all))
	to := min(from+limit, len(all))
	page := discover.Page{Names: all[from:to], Done: to == len(all)}
	if !page.Done {
		page.Cursor, _ = json.Marshal(mirrorCursor{Skip: to}) //nolint:errchkjson // a struct of an int always encodes
	}
	return page
}

// MirrorPlan plans the archive of every version the rows of the stored index list of the chart, newest first by Helm's order
// (R-HELM-004), each with its canonical version; the engine keeps the versions its bounds keep (R-REPO-052). The index names no
// archive's size and no provenance file: a plan has neither. A chart the index does not list is an empty plan.
func (a remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	if valid := names.Check(name) == nil; !valid {
		return discover.Plan{Name: name}, nil
	}
	st, repoID, err := a.passPort(u)
	if err != nil {
		return discover.Plan{Name: name}, err
	}
	es, err := st.RemoteChartEntries(ctx, repoID, name)
	if err != nil {
		return discover.Plan{Name: name}, err
	}
	return planOf(name, es), nil
}

// planOf is the plan of a chart's rows: each version's archive, newest first.
func planOf(name string, es []rows.RemoteEntry) discover.Plan {
	type planned struct {
		v version.Version
		e *rows.RemoteEntry
	}
	all := make([]planned, 0, len(es))
	for i := range es {
		if v, err := version.Parse(es[i].Display); err == nil {
			all = append(all, planned{v: v, e: &es[i]})
		}
	}
	slices.SortStableFunc(all, func(x, y planned) int { return version.Order(x.v, x.e.Created, y.v, y.e.Created) })
	plan := discover.Plan{Name: name, Items: make([]discover.Item, len(all))}
	for i, p := range all {
		plan.Items[i] = discover.Item{Version: p.e.Version, Path: ArchivePath(name, p.e.Display)}
	}
	return plan
}

// passPort is the data port and the repository of a pass's upstream.
func (a remoteAdapter) passPort(u discover.Upstream) (Store, int64, error) {
	b := a.f.port.Load()
	ider, ok := u.(discover.RepositoryIDer)
	if b == nil || !ok {
		return nil, 0, errs.E(errs.Internal, errs.CodeInternal, "The mirror of the Helm format has no data port or no repository to read.")
	}
	return b.st, ider.RepositoryID(), nil
}
