package rubygems

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The mirror's discovery (formats/rubygems.md R-GEMS-018; repositories-and-proxy.md R-REPO-050 to R-REPO-052). The remote adapter
// implements discover.Lister, so that the catalog fact Mirror is true and a remote may run in mode mirror. A pass discovers by `names`
// alone: the gem names the include patterns name literally, to which the engine adds the gems the repository holds. rubygems.org's list of
// every name (names, some 190,000) and versions would plan a whole registry, which no include of a team asks for (Q-GEMS-50). A gem's plan
// is its info file, read through Upstream.Document as Bundler reads it, and each line's .gem. Nothing here keeps state between calls.
//
//	names ─▶ the include patterns without a wildcard that are gem names the scope admits, as written, sorted, Limit a page
//	plan  ─▶ info/<name> (u.Document) ─▶ each line's .gem, newest version first by RubyGems' order, a version's pure gem first

var _ discover.Lister = remoteAdapter{}

// mirrorDefaultLimit is the page size of a request that names none.
const mirrorDefaultLimit = 1000

// MirrorHosts is empty: the compact index is on the index host, which the preset names among its extra hosts, and the .gem on the source.
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods offers names alone (R-GEMS-018).
func (remoteAdapter) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodNames}, nil
}

// MirrorReach is ReachNames: the mirror reads no list of packages.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachNames }

// mirrorCursor is the position of a pass: the names already returned.
type mirrorCursor struct {
	Skip int `json:"skip,omitempty"`
}

// MirrorNames returns the next page of the include's gem names, as written (a gem's name is its identity, R-GEMS-003); any other method is
// unavailable.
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

// MirrorPlan reads the gem's info file through the remote and plans each line's .gem, newest version first by RubyGems' order (R-GEMS-003)
// and within a version the pure gem first, then the platforms in the file's order; the engine keeps the versions its bounds keep
// (R-REPO-052), a prerelease by RubyGems' rule counting as one. A gem the upstream does not have, or a name that is no gem name, is an
// empty plan. An info file names no size: a plan has none.
func (remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	plan := discover.Plan{Name: name}
	if !validName(name) {
		return plan, nil
	}
	m := readMeter(ctx)
	defer m.Release()
	lines, found, err := catalogueLines(ctx, m, u, name)
	if err != nil || !found {
		return plan, err
	}
	type file struct {
		version gemver.Version
		full    names.Full
	}
	var files []file
	for _, l := range lines {
		v, err := gemver.Parse(l.version)
		if err != nil {
			continue
		}
		f := names.Full{Name: name, Version: v, Platform: gemver.Ruby}
		if l.platform != "" {
			f.Platform = l.platform
		}
		files = append(files, file{version: v, full: f})
	}
	slices.SortStableFunc(files, func(x, y file) int {
		if c := gemver.Compare(y.version, x.version); c != 0 {
			return c
		}
		// The pure gem first: a client without a platform's file installs it.
		switch {
		case x.full.IsRuby() && !y.full.IsRuby():
			return -1
		case y.full.IsRuby() && !x.full.IsRuby():
			return 1
		}
		return 0
	})
	seen := map[string]bool{}
	for _, f := range files {
		p := names.GemPath(f.full)
		if seen[p] {
			continue
		}
		seen[p] = true
		plan.Items = append(plan.Items, discover.Item{Version: f.version.String(), Path: p})
	}
	return plan, nil
}
