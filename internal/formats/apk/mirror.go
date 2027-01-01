package apk

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The mirror's discovery (formats/alpine.md R-APK-017, Q-APK-41; repositories-and-proxy.md R-REPO-050 to R-REPO-052). The remote adapter
// implements discover.Lister, so that the catalog fact Mirror is true and a remote may run in mode mirror. An apk tree has no change log
// and no list of its directories, so a pass lists by `listing` the packages of the indexes of apk.mirror.directories, or by `names` the
// scope's exact names; a package's plan is its file in every directory the mirror stores from whose index lists it (mirrorDirs,
// Q-APK-108070). A page of names and a plan read the directories' indexes through Upstream.Document, whose fills write the rows the names
// and the plans are read from. Nothing here keeps state between calls.
//
//	listing ─▶ the indexes of apk.mirror.directories (u.Document) ─▶ the rows' names the scope admits, after the cursor, Limit a page
//	names   ─▶ the include patterns without a wildcard
//	plan    ─▶ the name's rows in apk.mirror.directories, else in the directories in effect ─▶ each version's file in each directory, newest first by apk's order

var _ discover.Lister = remoteAdapter{}

// mirrorDefaultLimit is the page size of a request that names none.
const mirrorDefaultLimit = 1000

// MirrorHosts is empty: every file is below the upstream URL.
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods offers listing where apk.mirror.directories names directories, and names always.
func (remoteAdapter) MirrorMethods(_ context.Context, u discover.Upstream) ([]discover.Method, error) {
	if len(SettingsOf(u.Settings()).MirrorDirectories) == 0 {
		return []discover.Method{discover.MethodNames}, nil
	}
	return []discover.Method{discover.MethodListing, discover.MethodNames}, nil
}

// MirrorReach is ReachUpstream: a list only where apk.mirror.directories names directories.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachUpstream }

// mirrorCursor is the position of a pass: the last name of the page before (listing) or the names already returned (names).
type mirrorCursor struct {
	After string `json:"after,omitempty"`
	Skip  int    `json:"skip,omitempty"`
}

// MirrorNames returns the next page of names of a pass by the method asked for. A listing without directories ends the pass with
// discovery_unavailable.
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
	limit := rq.Limit
	if limit <= 0 {
		limit = mirrorDefaultLimit
	}
	if rq.Method == discover.MethodNames {
		return mirrorExactNames(rq.Scope, cur.Skip, limit), nil
	}
	// A pass keeps what the directories hold: one the upstream refuses ends it and is not skipped.
	dirs := SettingsOf(u.Settings()).MirrorDirectories
	if len(dirs) == 0 {
		return discover.Page{}, discover.ErrMethodUnavailable
	}
	refusal, err := readDirectories(ctx, u, dirs, everyIndex)
	if err := cmp.Or(err, refusal); err != nil {
		return discover.Page{}, err
	}
	st, repoID, err := a.passPort(u)
	if err != nil {
		return discover.Page{}, err
	}
	raw, err := st.RemoteNames(ctx, repoID, dirs, cur.After, limit)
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

// mirrorExactNames returns the include patterns without a wildcard that are package names the scope admits, sorted, in pages of limit.
func mirrorExactNames(sc discover.Scope, skip, limit int) discover.Page {
	var all []string
	for _, pattern := range sc.Include {
		name, wildcard := discover.LiteralPrefix(pattern)
		if wildcard || slices.Contains(all, name) || !apkfile.ValidName(name) || sc.Admits == nil || !sc.Admits(name) {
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

// mirrorDirs are the directories a mirror stores a name's files from: those it keeps whole, or, where it keeps the names its include
// patterns spell out alone, the tree's in effect. What another reader stored an index of is no directory of the mirror.
func mirrorDirs(u discover.Upstream) []string {
	if kept := SettingsOf(u.Settings()).MirrorDirectories; len(kept) > 0 {
		return kept
	}
	return namedDirs(u)
}

// MirrorPlan plans the file of every version the indexes of mirrorDirs list of the name, in every directory that lists it, newest first
// by apk's order (R-APK-005), each with the size its index names; the engine keeps the versions its bounds keep (R-REPO-052). A name none
// of them lists is an empty plan; a directory the upstream refuses fails it.
func (a remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	es, refusal, err := a.nameRows(ctx, u, name, mirrorDirs(u), everyIndex)
	if err := cmp.Or(err, refusal); err != nil {
		return discover.Plan{Name: name}, err
	}
	plan := discover.Plan{Name: name, Items: make([]discover.Item, len(es))}
	for i, e := range es {
		plan.Items[i] = discover.Item{Version: e.Version, Path: e.Dir + "/" + FileName(name, e.Version), Size: e.Size}
	}
	return plan, nil
}
