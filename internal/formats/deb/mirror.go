package deb

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/deb/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The mirror's discovery (R-REPO-050 to R-REPO-052; debian.md "Mirror discovery", R-DEB-024, Q-DEB-91 to Q-DEB-95). The remote adapter
// implements discover.Lister, so that the catalog fact Mirror is true and a remote repository of the format may run in mode mirror.
//
// An APT archive has no list of its suites: the operator names them (deb.mirror), and what a pass keeps is the release documents of
// those suites, the Packages (and Sources) indexes of the named components and architectures, the named translations, the dep11 and cnf
// files (Q-DEB-12660), and the package files those indexes list. The adapter is a discover.IndexLister: the engine reads the indexes one
// by one before the first page of names (Q-DEB-91), through the data port ([MirrorStore.MirrorReadIndex]), which fetches them through the
// pass's upstream and parses them into rows in the pass, and stores the packages of the indexes it has read meanwhile (Q-DEB-182); the
// names and the plans are read from those rows. Nothing here keeps state between calls, so every call is idempotent and the engine may
// repeat it after a drain or a crash.

var _ discover.IndexLister = remoteAdapter{}

const (
	// mirrorDefaultLimit is the page size of a request that names none.
	mirrorDefaultLimit = 1000
)

// MirrorHosts is empty: the archive's documents and files are on the upstream origin.
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods reports what the upstream offers: listing, the Packages indexes of the scope, and names. An APT archive has no change
// feed, so no pass is incremental.
func (remoteAdapter) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodListing, discover.MethodNames}, nil
}

// MirrorReach is ReachList: the archive's Packages indexes list every package.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachList }

// repositoryIDer is implemented by the upstream of a pass and of a background run: the repository the call is for.
type repositoryIDer interface{ RepositoryID() int64 }

func (a remoteAdapter) mirrorScope(u discover.Upstream) (MirrorStore, rows.MirrorScope, error) {
	st := a.f.mirrorStoreOfBound()
	ider, ok := u.(repositoryIDer)
	if st == nil || !ok {
		return nil, rows.MirrorScope{}, errs.E(errs.Internal, errs.CodeInternal, "The mirror of the Debian format has no data port or no repository to read.")
	}
	m := SettingsOf(u.Settings()).Mirror
	return st, rows.MirrorScope{
		RepoID: ider.RepositoryID(), Suites: m.Suites, Components: m.Components, Architectures: m.Architectures,
		Translations: m.Translations, Sources: m.Sources,
	}, nil
}

var errBadCursor = errors.New("the mirror cursor is not one this format wrote")

// indexSep parts the suite and the path of an index in the engine's name for it; no suite holds the character.
const indexSep = "|"

// MirrorIndexes lists the indexes of the scope the pass reads before its names (discover.IndexLister).
func (a remoteAdapter) MirrorIndexes(ctx context.Context, u discover.Upstream) (discover.Indexes, error) {
	st, sc, err := a.mirrorScope(u)
	if err != nil {
		return discover.Indexes{}, err
	}
	list, notes, err := st.MirrorIndexes(ctx, u, sc)
	out := discover.Indexes{Notes: notes}
	for _, ix := range list {
		out.List = append(out.List, discover.Index(ix.Suite+indexSep+ix.Path))
	}
	return out, err
}

// indexScope is the scope of the pass narrowed to one of its indexes.
func (a remoteAdapter) indexScope(u discover.Upstream, ix discover.Index) (MirrorStore, rows.MirrorScope, error) {
	st, sc, err := a.mirrorScope(u)
	suite, path, ok := strings.Cut(string(ix), indexSep)
	if err == nil && !ok {
		err = errs.E(errs.Internal, errs.CodeInternal, "The index is not one this format named.")
	}
	sc.Index = &rows.MirrorIndex{Suite: suite, Path: path}
	return st, sc, err
}

// MirrorReadIndex reads one index into rows (discover.IndexLister).
func (a remoteAdapter) MirrorReadIndex(ctx context.Context, u discover.Upstream, ix discover.Index) (string, error) {
	st, sc, err := a.indexScope(u, ix)
	if err != nil {
		return "", err
	}
	return st.MirrorReadIndex(ctx, u, sc, *sc.Index)
}

// MirrorIndexNames returns the names one read index lists (discover.IndexLister); a translation, a dep11 and a cnf file list none.
func (a remoteAdapter) MirrorIndexNames(ctx context.Context, u discover.Upstream, ix discover.Index, after string, limit int) ([]string, error) {
	st, sc, err := a.indexScope(u, ix)
	if err != nil {
		return nil, err
	}
	return st.MirrorNames(ctx, sc, after, limit)
}

// MirrorIndexPlan returns the files one read index lists of a package (discover.IndexLister).
func (a remoteAdapter) MirrorIndexPlan(ctx context.Context, u discover.Upstream, ix discover.Index, name string) (discover.Plan, error) {
	st, sc, err := a.indexScope(u, ix)
	if err != nil || !ValidPackage(name) {
		return discover.Plan{Name: name}, err
	}
	return mirrorPlan(ctx, st, sc, name)
}

// MirrorNames returns the next page of names of a pass, from the rows of the suites whose release a key verifies.
func (a remoteAdapter) MirrorNames(ctx context.Context, u discover.Upstream, rq discover.PageRequest) (discover.Page, error) {
	if rq.Method != discover.MethodListing && rq.Method != discover.MethodNames {
		return discover.Page{}, discover.ErrMethodUnavailable
	}
	st, sc, err := a.mirrorScope(u)
	if err != nil {
		return discover.Page{}, err
	}
	var c struct {
		Last string `json:"last"`
		Skip int    `json:"skip"`
	}
	if len(rq.Cursor) > 0 {
		if err := json.Unmarshal(rq.Cursor, &c); err != nil || c.Skip < 0 {
			return discover.Page{}, errBadCursor
		}
	}
	limit := rq.Limit
	if limit <= 0 {
		limit = mirrorDefaultLimit
	}
	if rq.Method == discover.MethodNames {
		return mirrorExactNames(rq, c.Skip, limit), nil
	}
	raw, err := st.MirrorNames(ctx, sc, c.Last, limit)
	if err != nil {
		return discover.Page{}, err
	}
	page := discover.Page{Done: len(raw) < limit}
	for _, n := range raw {
		if ValidPackage(n) && rq.Scope.Admits != nil && rq.Scope.Admits(n) {
			page.Names = append(page.Names, n)
		}
	}
	if !page.Done {
		page.Cursor, _ = json.Marshal(map[string]string{"last": raw[len(raw)-1]})
	}
	return page, nil
}

// mirrorExactNames returns the include patterns without a wildcard as package names, sorted, in pages of limit.
func mirrorExactNames(rq discover.PageRequest, skip, limit int) discover.Page {
	var all []string
	for _, pattern := range rq.Scope.Include {
		name, wildcard := discover.LiteralPrefix(pattern)
		if wildcard || slices.Contains(all, name) || !ValidPackage(name) || rq.Scope.Admits == nil || !rq.Scope.Admits(name) {
			continue
		}
		all = append(all, name)
	}
	sort.Strings(all)
	from := min(skip, len(all))
	to := min(from+limit, len(all))
	page := discover.Page{Names: all[from:to], Done: to == len(all)}
	if !page.Done {
		page.Cursor, _ = json.Marshal(map[string]int{"skip": to})
	}
	return page
}

// MirrorPlan returns the files of a package name: per version the package files of the mirrored architectures and of "all" and, with
// sources, the files of its source package, newest version first by dpkg order. A version counts once however many files it has; the
// digests reach the engine through the gate of R-DEB-022 from the same rows.
func (a remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	st, sc, err := a.mirrorScope(u)
	if err != nil {
		return discover.Plan{}, err
	}
	return mirrorPlan(ctx, st, sc, name)
}

func mirrorPlan(ctx context.Context, st MirrorStore, sc rows.MirrorScope, name string) (discover.Plan, error) {
	entries, err := st.MirrorEntries(ctx, sc, name)
	if err != nil {
		return discover.Plan{}, err
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if c := version.Compare(entries[i].Version, entries[j].Version); c != 0 {
			return c > 0
		}
		return entries[i].Path < entries[j].Path
	})
	plan := discover.Plan{Name: name}
	seen := map[string]bool{}
	for _, e := range entries {
		if seen[e.Path] {
			continue
		}
		seen[e.Path] = true
		plan.Items = append(plan.Items, discover.Item{Version: e.Version, Path: e.Path, Size: e.Size})
	}
	return plan, nil
}
