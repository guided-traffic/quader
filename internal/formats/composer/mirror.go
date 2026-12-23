package composer

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The mirror's discovery (formats/composer.md R-COMPOSER-018; repositories-and-proxy.md R-REPO-050 to R-REPO-052). The remote adapter
// implements discover.Lister, so that the catalog fact Mirror is true and a remote may run in mode mirror. A pass discovers by `names`
// alone: the package names the include patterns name literally, to which the engine adds the packages the repository holds. Packagist's
// list of every name (list.json, some 400,000) and its change feed would plan a whole registry, which no include of a team asks for. A
// package's plan is its two documents, read through Upstream.Document as Composer reads them, and each entry's archive. Nothing here
// keeps state between calls.
//
//	names ─▶ the include patterns without a wildcard that are package names the scope admits, in lower case, sorted, Limit a page
//	plan  ─▶ p2/<name>.json and p2/<name>~dev.json (u.Document) ─▶ each entry's archive, newest first by Composer's order

var _ discover.Lister = remoteAdapter{}

// mirrorDefaultLimit is the page size of a request that names none.
const mirrorDefaultLimit = 1000

// MirrorHosts is empty: the documents are the upstream's, an archive is reached on its host under the remote's extra hosts.
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods offers names alone (R-COMPOSER-018).
func (remoteAdapter) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodNames}, nil
}

// MirrorReach is ReachNames: the mirror reads no list of packages.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachNames }

// mirrorCursor is the position of a pass: the names already returned.
type mirrorCursor struct {
	Skip int `json:"skip,omitempty"`
}

// MirrorNames returns the next page of the include's package names, in lower case (R-COMPOSER-003); any other method is unavailable.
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
		if wildcard {
			continue
		}
		name, ok := lookupName(literal)
		if !ok || slices.Contains(all, name) || rq.Scope.Admits == nil || !rq.Scope.Admits(name) {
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

// MirrorPlan reads the package's two documents through the remote and plans each entry's archive, newest first by Composer's order, each
// version once and named as the catalogue names it (Q-COMPOSER-41); the engine keeps the versions its bounds keep (R-REPO-052), a
// version below stable, a dev branch among them, counting as a pre-release. A package the upstream does not have, or a name that is no
// package's name, is an empty plan. A document names no size: a plan has none.
func (a remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	plan := discover.Plan{Name: name}
	lname, ok := lookupName(name)
	if !ok {
		return plan, nil
	}
	mem := newMeter(ctx)
	defer mem.Release()
	entries, found, err := a.catalogueEntries(ctx, mem, u, lname)
	if err != nil || !found {
		return plan, err
	}
	slices.SortStableFunc(entries, func(x, y remoteEntry) int { return compareEntries(y, x) })
	seen := map[string]bool{}
	for _, e := range entries {
		if seen[e.normalized] {
			continue
		}
		seen[e.normalized] = true
		plan.Items = append(plan.Items, discover.Item{Version: semver.Display(e.normalized), Path: e.path()})
	}
	return plan, nil
}
