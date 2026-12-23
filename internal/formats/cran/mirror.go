package cran

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The mirror's discovery (formats/cran.md R-CRAN-019, Q-CRAN-26; repositories-and-proxy.md R-REPO-050 to R-REPO-052). The remote adapter
// implements discover.Lister, so that the catalog fact Mirror is true and a remote may run in mode mirror. A pass discovers by `names`
// alone: the package names the include patterns name literally, to which the engine adds the packages the repository holds. A pattern
// never mirrors a repository root: CRAN lists 26,163 names. A package's plan is the source index, read through Upstream.Document as R reads
// it, and each source package it lists of the name; binaries and archived versions come with the clients that ask for them (H-4426).
// Nothing here keeps state between calls but the parsed index, by its content.
//
//	names ─▶ the include patterns without a wildcard that are package names the scope admits, as written, sorted, Limit a page
//	plan  ─▶ src/contrib/PACKAGES.gz, else PACKAGES (u.Document) ─▶ each source package of the name, newest first by R's order, at
//	         src/contrib/<file> where a remote stores it (Q-CRAN-65)

var _ discover.Lister = remoteAdapter{}

// mirrorDefaultLimit is the page size of a request that names none.
const mirrorDefaultLimit = 1000

// MirrorHosts is empty: the index and the files are the upstream's.
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods offers names alone (Q-CRAN-26).
func (remoteAdapter) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodNames}, nil
}

// MirrorReach is ReachNames: the mirror reads no list of packages.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachNames }

// mirrorCursor is the position of a pass: the names already returned.
type mirrorCursor struct {
	Skip int `json:"skip,omitempty"`
}

// MirrorNames returns the next page of the include's package names, as written (R's names are case-sensitive, R-CRAN-003); any other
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
		if wildcard || !version.ValidName(name) || slices.Contains(all, name) || rq.Scope.Admits == nil || !rq.Scope.Admits(name) {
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

// MirrorPlan reads the source index through the remote and plans each source package it lists of the name, newest first by R's order
// (R-CRAN-003): CRAN lists one, the current; a repository written with write_PACKAGES(latestOnly = FALSE) lists more, which the engine's
// bounds keep or drop (R-REPO-051). R has no pre-releases. An upstream without a source index, a name it does not list and a name that is
// no package name are an empty plan. An index names no size: a plan has none.
func (a remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	plan := discover.Plan{Name: name}
	if !version.ValidName(name) {
		return plan, nil
	}
	x, err := a.f.mirrorIndex(ctx, u)
	if err != nil || x == nil {
		return plan, err
	}
	type planned struct {
		v    version.Version
		file string
	}
	var all []planned
	seen := map[string]bool{}
	for _, e := range x.entries {
		if e.name != name || e.file == "" || seen[e.file] {
			continue
		}
		v, err := version.Parse(e.version)
		if err != nil {
			continue
		}
		seen[e.file] = true
		all = append(all, planned{v: v, file: e.file})
	}
	slices.SortStableFunc(all, func(p, q planned) int { return version.Compare(q.v, p.v) })
	for _, p := range all {
		plan.Items = append(plan.Items, discover.Item{Version: p.v.String(), Path: dirSources + "/" + p.file})
	}
	return plan, nil
}

// mirrorIndex is the upstream's source index as the remote holds it, PACKAGES.gz else PACKAGES, read through the pass's upstream and
// parsed once per content; nil where the upstream has neither.
func (f *Format) mirrorIndex(ctx context.Context, u discover.Upstream) (*upstreamIndex, error) {
	for _, file := range []string{FilePackagesGz, FilePackages} {
		path := dirSources + "/" + file
		doc, found, err := u.Document(ctx, path, "")
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		key := docKey{path: path, digest: sha256.Sum256(doc)}
		if r, ok := u.(discover.RepositoryIDer); ok {
			key.repo = r.RepositoryID()
		}
		if x, ok := f.caches.indexes.get(key); ok {
			return x, nil
		}
		gz := file == FilePackagesGz
		release, err := workmem.Charge(ctx, readIndexCost(int64(len(doc)), gz))
		if err != nil {
			return nil, err
		}
		x, err := readUpstreamIndex(ctx, bytes.NewReader(doc), gz, contribDir{kind: dirSource})
		release()
		if err != nil {
			return nil, err
		}
		f.caches.indexes.put(key, x)
		return x, nil
	}
	return nil, nil
}
