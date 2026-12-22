package hex

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The mirror's discovery (R-HEX-018, Q-HEX-92; repositories-and-proxy.md R-REPO-050 to R-REPO-052). The remote adapter implements
// discover.Lister, so that the catalog fact Mirror is true and a remote may run in mode mirror. A Hex repository has no change log, so a
// pass lists by `listing`, the packages the upstream's signed names lists, or by `names`, the scope's exact names. names is read through
// Upstream.Document as every registry file of the remote: fetched once per attempt of a pass and again only after its period, verified
// before it is stored, and read from the stored copy for each page, so a long pass asks the upstream for it a few times and not once per
// page. Nothing here keeps state between calls: a pass cut at any page goes on after the last name of the page before.
//
//	listing ─▶ keys/*, names (u.Document) ─▶ the names the scope admits, sorted, after the cursor, Limit a page
//	names   ─▶ the include patterns without a wildcard
//	plan    ─▶ keys/*, packages/<name> (u.Document, whose fill writes the rows) ─▶ each release's tarball, the newest first

var _ discover.Lister = remoteAdapter{}

// mirrorDefaultLimit is the page size of a request that names none.
const mirrorDefaultLimit = 1000

// MirrorHosts is empty: a Hex repository serves every file below its own URL.
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods offers listing and names. An upstream without names ends a listing pass with discovery_unavailable.
func (remoteAdapter) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodListing, discover.MethodNames}, nil
}

// MirrorReach is ReachList: a Hex repository lists its names.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachList }

// mirrorCursor is the position of a pass: the last name of the page before.
type mirrorCursor struct {
	After string `json:"after"`
}

// MirrorNames returns the next page of names of a pass: those after the cursor's, at most Limit.
func (remoteAdapter) MirrorNames(ctx context.Context, u discover.Upstream, rq discover.PageRequest) (discover.Page, error) {
	var cur mirrorCursor
	if len(rq.Cursor) > 0 {
		if err := json.Unmarshal(rq.Cursor, &cur); err != nil {
			return discover.Page{}, errs.E(errs.Invalid, errs.CodeInvalidCursor, "The mirror cursor is not one this format wrote.")
		}
	}
	var after []string
	take := func(name string) {
		if name > cur.After && validName(name) && rq.Scope.Admits != nil && rq.Scope.Admits(name) {
			after = append(after, name)
		}
	}
	exact := exactNames(rq.Scope.Include, func(name string) {
		if rq.Method == discover.MethodNames {
			take(name)
		}
	})
	switch rq.Method {
	case discover.MethodNames:
	case discover.MethodListing:
		// A scope of exact names needs no list: the engine adds those names to every pass itself.
		if !exact {
			if err := upstreamNamesOf(ctx, u, take); err != nil {
				return discover.Page{}, err
			}
		}
	default:
		return discover.Page{}, discover.ErrMethodUnavailable
	}
	slices.Sort(after)
	after = slices.Compact(after)
	limit := rq.Limit
	if limit <= 0 {
		limit = mirrorDefaultLimit
	}
	if len(after) <= limit {
		return discover.Page{Names: after, Done: true}, nil
	}
	page := discover.Page{Names: after[:limit:limit]}
	page.Cursor, _ = json.Marshal(mirrorCursor{After: page.Names[limit-1]}) //nolint:errchkjson // a struct of a string always encodes
	return page, nil
}

// exactNames hands each include pattern without a wildcard to each, and reports whether the scope has no other pattern.
func exactNames(include []string, each func(name string)) bool {
	exact := len(include) > 0
	for _, p := range include {
		name, wildcard := discover.LiteralPrefix(p)
		if wildcard {
			exact = false
			continue
		}
		each(name)
	}
	return exact
}

// upstreamNamesOf reads the upstream's names through the pass's upstream and hands each name to each. The file is verified again as it is
// read, but for its freshness, which its fill checked. The memory it takes is charged to the replica's memory guard: the file, once
// compressed and once decompressed, and the names the scope admits.
func upstreamNamesOf(ctx context.Context, u discover.Upstream, each func(name string)) error {
	s := SettingsOf(u.Settings())
	lists, err := mirrorKeyLists(ctx, u, s)
	if err != nil {
		return err
	}
	doc, found, err := u.Document(ctx, pathNames, "")
	if err != nil {
		return err
	}
	if !found {
		return discover.ErrMethodUnavailable
	}
	release, err := workmem.Charge(ctx, decodeCost(int64(len(doc))))
	if err != nil {
		return err
	}
	defer release()
	_, file := splitFreshness(doc)
	_, err = readNames(s, lists, nil, file, time.Now(), func(p *registry.NamesPackage) { each(p.Name) })
	return err
}

// mirrorKeyLists reads the upstream's key lists through the pass's upstream, the intermediate first: the fills of a pass check a file with
// the lists the remote keeps, so they come before it.
func mirrorKeyLists(ctx context.Context, u discover.Upstream, s Settings) (registry.KeyListFiles, error) {
	if s.RootKeys == "" {
		return registry.KeyListFiles{}, nil
	}
	return keyListsOf(func(path string) ([]byte, error) {
		b, found, err := u.Document(ctx, path, "")
		if err == nil && !found {
			err = noKeyList(path)
		}
		return b, err
	})
}

// MirrorPlan reads the package's Package through the remote, whose fill writes its rows, and plans the tarball of each release it lists,
// the newest first by Elixir's order and a retired one too, as Mix still installs it. A documentation is fetched when a person asks for it:
// a Package does not say which release has one. A package the upstream does not have is an empty plan. A Package names no size.
func (remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	plan := discover.Plan{Name: name}
	if !validName(name) {
		return plan, nil
	}
	s := SettingsOf(u.Settings())
	lists, err := mirrorKeyLists(ctx, u, s)
	if err != nil {
		return plan, err
	}
	doc, found, err := u.Document(ctx, PackagePath(name), "")
	if err != nil || !found {
		return plan, err
	}
	release, err := workmem.Charge(ctx, decodeCost(int64(len(doc))))
	if err != nil {
		return plan, err
	}
	defer release()
	_, file := splitFreshness(doc)
	pkg, err := decodeUpstreamPackage(s, lists, name, nil, file)
	if err != nil {
		return plan, err
	}
	// The releases the fill wrote as rows, which a tarball's fetch is held to.
	up, err := upstreamRows(pkg)
	if err != nil {
		return plan, err
	}
	type planned struct {
		v    hexver.Version
		item discover.Item
	}
	all := make([]planned, 0, len(up.Releases))
	for _, r := range up.Releases {
		v, err := hexver.Parse(r.Version)
		if err != nil {
			continue
		}
		all = append(all, planned{v: v, item: discover.Item{
			Version: r.Version, Path: TarballPath(name, r.Version),
		}})
	}
	slices.SortStableFunc(all, func(a, b planned) int { return hexver.Compare(b.v, a.v) })
	for _, p := range all {
		plan.Items = append(plan.Items, p.item)
	}
	return plan, nil
}
