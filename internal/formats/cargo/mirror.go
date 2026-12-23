package cargo

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The mirror's discovery (formats/cargo.md R-CARGO-018; repositories-and-proxy.md R-REPO-050 to R-REPO-052). The remote adapter implements
// discover.Lister, so that the catalog fact Mirror is true and a remote may run in mode mirror. A sparse index lists no crates and has no
// change feed, so a pass discovers by `names` alone: the crate names the include patterns name literally, to which the engine adds the
// crates the repository holds. A crate's plan is its index file, read through Upstream.Document in the spellings Cargo asks, and each
// line's .crate. Nothing here keeps state between calls.
//
//	names ─▶ the include patterns without a wildcard that are crate names the scope admits, canonical, sorted, Limit a page
//	plan  ─▶ <dir>/<lname> (u.Document) ─▶ each line's .crate, newest first by SemVer precedence

var _ discover.Lister = remoteAdapter{}

// mirrorDefaultLimit is the page size of a request that names none.
const mirrorDefaultLimit = 1000

// MirrorHosts is empty: an index file is the upstream's, a .crate is reached on its dl host under the remote's extra hosts.
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods offers names alone: no sparse index lists its crates (R-CARGO-018).
func (remoteAdapter) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodNames}, nil
}

// MirrorReach is ReachNames: the mirror reads no list of packages.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachNames }

// mirrorCursor is the position of a pass: the names already returned.
type mirrorCursor struct {
	Skip int `json:"skip,omitempty"`
}

// MirrorNames returns the next page of the include's crate names, canonical (R-CARGO-004); any other method is unavailable.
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
		if wildcard || names.Valid(literal) != nil {
			continue
		}
		name := names.Canonical(literal)
		if slices.Contains(all, name) || rq.Scope.Admits == nil || !rq.Scope.Admits(name) {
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

// MirrorPlan reads the crate's index file through the remote and plans each line's .crate, newest first by SemVer precedence, each version
// once; the engine keeps the versions its bounds keep (R-REPO-052), a yanked one included, which a Cargo.lock may pin. A crate the upstream
// does not have, or a name that is no crate name, is an empty plan. The index file names no size: a plan has none.
func (remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	plan := discover.Plan{Name: name}
	m := readMeter(ctx)
	defer m.Release()
	lines, found, err := catalogueLines(ctx, m, u, name)
	if err != nil || !found {
		return plan, err
	}
	slices.SortStableFunc(lines, func(a, b upstreamLine) int { return semver.CompareStrings(b.vers, a.vers) })
	seen := map[string]bool{}
	for _, l := range lines {
		if seen[l.versionCanon] {
			continue
		}
		seen[l.versionCanon] = true
		plan.Items = append(plan.Items, discover.Item{Version: l.vers, Path: names.CratePath(l.name, l.vers)})
	}
	return plan, nil
}
