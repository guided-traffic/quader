package pypi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/formats/pypi/names"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The mirror's discovery (formats/pypi.md R-PYPI-016, Q-PYPI-17, Q-PYPI-56, Q-PYPI-57; repositories-and-proxy.md R-REPO-050 to
// R-REPO-052). The remote adapter implements discover.Lister, so that the catalog fact Mirror is true and a remote may run in mode
// mirror. A simple index has no change feed, so a pass lists by `listing`, the index URL's own project list, or by `names`, the scope's
// exact names; a project's plan is the files its page lists. The list comes through Upstream.Get, the pages through Upstream.Document
// (the remote's stored page, revalidated as for a client), so the egress rules, the credential policy and the throttling of the pass
// apply. Nothing here keeps state between calls: every call is idempotent, and the engine may repeat it after a drain or a crash.
//
//	listing ─▶ GET <url> (Accept: v1+json first, at most 128 MiB) ─▶ the names the scope admits, sorted, Limit a page, after the cursor
//	names   ─▶ the include patterns without a wildcard
//	plan    ─▶ simple/<project>/ (u.Document) ─▶ every wheel and sdist of the page and each wheel's announced <file>.metadata,
//	                                              newest version first by PEP 440

var _ discover.Lister = remoteAdapter{}

const (
	// mirrorDefaultLimit is the page size of a request that names none.
	mirrorDefaultLimit = 1000
	// MaxListBytes bounds the upstream's project list a listing reads (R-PYPI-016): pypi.org's is 47,374,680 bytes of JSON
	// [V-live 2026-12-12], so the bound leaves it room to grow and still stops an upstream that streams without end.
	MaxListBytes = 128 << 20
)

// errBadCursor is the error of a cursor the format did not write.
var errBadCursor = errors.New("the mirror cursor is not one this format wrote")

// MirrorHosts is empty: the list is the index URL itself, the pages and the files are reached under the remote's host rules
// (R-PYPI-015).
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods offers listing and names: every simple index has its project list at its root (PEP 503), and none has a feed
// (Q-PYPI-17). An index that answers its list with 404 ends a listing pass with discovery_unavailable.
func (remoteAdapter) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodListing, discover.MethodNames}, nil
}

// MirrorReach is ReachList: every simple index has its project list.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachList }

// MirrorNames returns the next page of names of a pass by the method asked for.
func (remoteAdapter) MirrorNames(ctx context.Context, u discover.Upstream, rq discover.PageRequest) (discover.Page, error) {
	switch rq.Method {
	case discover.MethodListing:
		return mirrorListing(ctx, u, rq)
	case discover.MethodNames:
		return mirrorExactNames(rq)
	}
	return discover.Page{}, discover.ErrMethodUnavailable
}

// listCursor is the position of a listing pass: the last name of the page before (Q-PYPI-57).
type listCursor struct {
	After string `json:"after"`
}

// mirrorListing reads the upstream's project list and returns the names the scope admits, normalized, sorted and after the cursor, at
// most Limit of them (Q-PYPI-57). The list is read again for each page: the format keeps no state between calls, and a page holds up
// to the engine's 10,000 pending names. A scope whose every pattern is an exact name reads no list: the engine adds those names to
// every full pass, so the list could add nothing.
func mirrorListing(ctx context.Context, u discover.Upstream, rq discover.PageRequest) (discover.Page, error) {
	var cur listCursor
	if len(rq.Cursor) > 0 {
		if err := json.Unmarshal(rq.Cursor, &cur); err != nil {
			return discover.Page{}, errBadCursor
		}
	}
	if exactScope(rq.Scope.Include) {
		return discover.Page{Done: true}, nil
	}
	resp, err := u.Get(ctx, u.Base(), pageAccept, MaxListBytes)
	if err != nil {
		return discover.Page{}, err
	}
	switch {
	case resp.Status == http.StatusNotFound || resp.Status == http.StatusGone:
		return discover.Page{}, discover.ErrMethodUnavailable
	case resp.Status != http.StatusOK:
		return discover.Page{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, fmt.Sprintf("The upstream answered %d for its project list.", resp.Status))
	}
	all, err := admittedList(resp.Body, rq.Scope, cur.After)
	if err != nil {
		return discover.Page{}, err
	}
	limit := limitOf(rq)
	if len(all) <= limit {
		return discover.Page{Names: all, Done: true}, nil
	}
	page := discover.Page{Names: all[:limit]}
	page.Cursor, _ = json.Marshal(listCursor{After: all[limit-1]})
	return page, nil
}

// admittedList parses a project list and keeps the names the scope admits that sort after after, normalized, once each, sorted. A name
// that is no project name by PEP 508 is passed over, as pip would never ask for it.
func admittedList(body []byte, sc discover.Scope, after string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	err := index.ParseList(body, func(raw string) {
		name, ok := admitted(sc, raw)
		if !ok || name <= after || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, name)
	})
	if err != nil {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's project list is no list of a simple index: "+err.Error()+".", errs.WithCause(err))
	}
	sort.Strings(out)
	return out, nil
}

// exactScope reports whether the scope names projects only: at least one pattern, none with a wildcard.
func exactScope(include []string) bool {
	if len(include) == 0 {
		return false
	}
	for _, p := range include {
		if _, wildcard := discover.LiteralPrefix(p); wildcard {
			return false
		}
	}
	return true
}

// admitted normalizes a project name by PEP 503 and reports whether the scope admits it. A scope without the check admits nothing: a
// name that was not checked is never returned.
func admitted(sc discover.Scope, raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if !names.Valid(raw) || sc.Admits == nil {
		return "", false
	}
	name := names.Normalize(raw)
	return name, sc.Admits(name)
}

// limitOf is the number of names a page may hold.
func limitOf(rq discover.PageRequest) int {
	if rq.Limit > 0 {
		return rq.Limit
	}
	return mirrorDefaultLimit
}

// mirrorExactNames returns the include patterns without a wildcard as project names, sorted, in pages of Limit. Every pass is full,
// and the engine adds the projects the repository holds.
func mirrorExactNames(rq discover.PageRequest) (discover.Page, error) {
	var c struct {
		Skip int `json:"skip"`
	}
	if len(rq.Cursor) > 0 {
		if err := json.Unmarshal(rq.Cursor, &c); err != nil || c.Skip < 0 {
			return discover.Page{}, errBadCursor
		}
	}
	var all []string
	for _, pattern := range rq.Scope.Include {
		prefix, wildcard := discover.LiteralPrefix(pattern)
		if wildcard {
			continue
		}
		if name, ok := admitted(rq.Scope, prefix); ok && !slices.Contains(all, name) {
			all = append(all, name)
		}
	}
	sort.Strings(all)
	from := min(c.Skip, len(all))
	to := min(from+limitOf(rq), len(all))
	page := discover.Page{Names: all[from:to], Done: to == len(all)}
	if !page.Done {
		page.Cursor, _ = json.Marshal(map[string]int{"skip": to})
	}
	return page, nil
}

// MirrorPlan reads the project's page through the remote engine (the stored page, revalidated as for a client, R-REPO-051) and plans
// every wheel and sdist it lists, a yanked one included (Q-PYPI-56), and each wheel's announced core metadata after it (entryPaths, of
// unknown size), newest version first by PEP 440's order and each version's files in the page's order; the engine keeps the versions its
// bounds keep. A version is what the download ahead stores of it (R-REPO-065). A project the upstream does not have is an empty plan.
func (remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	project, pg, found, err := catalogPage(ctx, u, name)
	if err != nil || !found {
		return discover.Plan{Name: name}, err
	}
	return planOf(project, pg), nil
}

// planOf is the plan of a project's page.
func planOf(project string, pg index.Page) discover.Plan {
	type planned struct {
		item  discover.Item
		order pep440.Version
	}
	var all []planned
	for _, f := range pg.Files {
		d, err := dist.ParseFor(f.Filename, project)
		if err != nil {
			continue
		}
		for i, p := range entryPaths(project, f) {
			it := discover.Item{Version: d.Version.Canonical(), Path: p.Path}
			if i == 0 {
				it.Size = f.Size // the page gives the file's size, not its core metadata's
			}
			all = append(all, planned{item: it, order: d.Version})
		}
	}
	slices.SortStableFunc(all, func(a, b planned) int { return pep440.Compare(b.order, a.order) })
	plan := discover.Plan{Name: project, Items: make([]discover.Item, len(all))}
	for i, p := range all {
		plan.Items[i] = p.item
	}
	return plan
}
