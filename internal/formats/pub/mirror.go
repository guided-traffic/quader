package pub

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The mirror's discovery (formats/pub.md R-PUB-017, Q-PUB-24; repositories-and-proxy.md R-REPO-050 to R-REPO-052). The remote adapter
// implements discover.Lister, so that the catalog fact Mirror is true and a remote may run in mode mirror. A pass discovers by `names`
// alone: the package names the include patterns name literally, to which the engine adds the packages the repository holds. The
// repository specification lists no names, and pub.dev's own list of every name would plan a whole registry, which no include of a team
// asks for. A package's plan is its listing, read through Upstream.Document as dart pub reads it, and each version's archive. Nothing
// here keeps state between calls.
//
//	names ─▶ the include patterns without a wildcard that are package names the scope admits, as written, sorted, Limit a page
//	plan  ─▶ api/packages/<name> (u.Document) ─▶ each version's archive, newest first by pub's order

var _ discover.Lister = remoteAdapter{}

// mirrorDefaultLimit is the page size of a request that names none.
const mirrorDefaultLimit = 1000

// MirrorHosts is empty: the listing is the upstream's, an archive is reached on its host under the remote's extra hosts.
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods offers names alone (Q-PUB-24).
func (remoteAdapter) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodNames}, nil
}

// MirrorReach is ReachNames: the mirror reads no list of packages.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachNames }

// mirrorCursor is the position of a pass: the names already returned.
type mirrorCursor struct {
	Skip int `json:"skip,omitempty"`
}

// MirrorNames returns the next page of the include's package names, as written (a name is its own identity, R-PUB-003); any other
// method is unavailable.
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
		literal, wildcard := discover.LiteralPrefix(pattern)
		name := strings.TrimSpace(literal)
		if wildcard || !validName(name) || slices.Contains(all, name) || rq.Scope.Admits == nil || !rq.Scope.Admits(name) {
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

// MirrorPlan reads the package's listing through the remote and plans each version's archive, newest first by pub's order (R-PUB-003);
// the engine keeps the versions its bounds keep (R-REPO-051), a pre-release counting as one. A retracted version is planned as any: a
// lockfile may hold it. A package the upstream does not have, or a name that is no package name, is an empty plan. A listing names no
// size: a plan has none.
func (remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	plan := discover.Plan{Name: name}
	m := readMeter(ctx)
	defer m.Release()
	up, found, err := catalogueListing(ctx, m, u, name)
	if err != nil || !found {
		return plan, err
	}
	entries := slices.Clone(up.entries)
	slices.SortStableFunc(entries, func(a, b upstreamEntry) int { return pubver.CompareStrings(b.version, a.version) })
	for _, e := range entries {
		if _, err := pubver.Parse(e.version); err != nil {
			continue
		}
		plan.Items = append(plan.Items, discover.Item{Version: e.version, Path: archivePath(up.name, e.version)})
	}
	return plan, nil
}
