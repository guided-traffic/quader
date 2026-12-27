package deb

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/deb/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The upstream catalogue of a Debian remote (remote-curation.md R-CUR-007, formats/debian.md R-DEB-036). The archive format has no search
// and no listing: apt search is local, over the Packages indexes. Quader answers the same over the indexes the remote has parsed
// (R-DEB-023): the words AND-ed, each a case-insensitive substring of the name, its Provides or its short description, or of the name
// and Provides only (Q-CUR-16); the levels suite, component and architecture of the releases it holds; a package's rows with their
// sizes and digests. Nothing is read from the upstream but the release of a suite whose level lists nothing, which tells a suite,
// a component or an architecture the upstream does not have from one Quader holds no index of (Q-CUR-165).

// CatalogueStore is the upstream catalogue's part of the data port.
type CatalogueStore interface {
	// CatalogueSuites lists the release directories the remote holds a release of (not recorded absent), each with the binary indexes
	// it has parsed below it.
	CatalogueSuites(ctx context.Context, repoID int64) ([]rows.CatalogueSuite, error)
	// CatalogueSearch lists the distinct names of the parsed binary indexes that the query matches, in byte order after q.After, at
	// most q.Limit.
	CatalogueSearch(ctx context.Context, q rows.CatalogueQuery) ([]rows.CatalogueHit, error)
	// CatalogueRows lists every row of a name in the parsed binary indexes.
	CatalogueRows(ctx context.Context, repoID int64, name string) ([]rows.Entry, error)
}

var _ formats.Catalogue = remoteAdapter{}

// CataloguePattern is the pattern of a word: the word anywhere, in any case (textfold.Pattern, ha-and-helm.md Q-HA-511).
func CataloguePattern(word string) string { return textfold.Pattern(word) }

func (a remoteAdapter) catalogueStore(u discover.Upstream) (CatalogueStore, int64, error) {
	ider, ok := u.(discover.RepositoryIDer)
	st, ok2 := a.f.mirrorStoreOfBound().(CatalogueStore)
	if !ok || !ok2 {
		return nil, 0, errs.E(errs.Internal, errs.CodeInternal, "The catalogue of the Debian format has no data port or no repository to read.")
	}
	return st, ider.RepositoryID(), nil
}

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchIndex, SearchHint: discover.SearchHintAptIndex,
		Levels: []string{"suite", "component", "architecture"}, Sizes: "known",
	}, nil
}

// Search implements [discover.Catalogue]: one page of names by name, after the cursor's last name.
func (a remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	st, repoID, err := a.catalogueStore(u)
	if err != nil {
		return discover.SearchPage{}, err
	}
	words := strings.Fields(strings.ToLower(q.Text))
	if len(words) == 0 || len(words) > 10 {
		return discover.SearchPage{}, errs.RefusedField(errs.InvalidValue("q", errs.ReasonSyntax, "A search of a Debian remote takes 1 to 10 words."))
	}
	cq := rows.CatalogueQuery{RepoID: repoID, NamesOnly: q.NamesOnly, After: lastName(q.Cursor), Limit: pageSize(q.Limit, discover.MaxSearchHits)}
	for _, w := range words {
		if utf8.RuneCountInString(w) > 128 {
			return discover.SearchPage{}, errs.RefusedField(errs.InvalidValue("q", errs.ReasonSyntax, "A word of a search is at most 128 characters."))
		}
		cq.Patterns = append(cq.Patterns, CataloguePattern(w))
	}
	if len(q.Level.Path) > 0 {
		if cq.Dir, cq.IndexPath, err = indexOfLevel(q.Level); err != nil {
			return discover.SearchPage{}, err
		}
	}
	hits, next, done, err := a.names(ctx, st, cq)
	if err != nil {
		return discover.SearchPage{}, err
	}
	return discover.SearchPage{Hits: hits, Total: -1, Cursor: next, Done: done}, nil
}

// names runs a query one name beyond the page, to know whether another page follows.
func (remoteAdapter) names(ctx context.Context, st CatalogueStore, cq rows.CatalogueQuery) ([]discover.Hit, discover.Cursor, bool, error) {
	limit := cq.Limit
	cq.Limit = limit + 1
	got, err := st.CatalogueSearch(ctx, cq)
	if err != nil {
		return nil, nil, false, err
	}
	more := len(got) > limit
	if more {
		got = got[:limit]
	}
	hits := make([]discover.Hit, 0, len(got))
	for _, h := range got {
		hits = append(hits, discover.Hit{Name: h.Name, Description: h.Description, Latest: newest(h.Versions)})
	}
	if !more || len(hits) == 0 {
		return hits, nil, true, nil
	}
	return hits, nameCursor(hits[len(hits)-1].Name), false, nil
}

// newest is the highest version by dpkg's order.
func newest(vs []string) string {
	best := ""
	for _, v := range vs {
		if best == "" || version.Compare(v, best) > 0 {
			best = v
		}
	}
	return best
}

type nameCursorDoc struct {
	After string `json:"after"`
}

func nameCursor(after string) discover.Cursor {
	b, _ := json.Marshal(nameCursorDoc{After: after}) //nolint:errchkjson // a struct of a string always encodes
	return b
}

func lastName(c discover.Cursor) string {
	var d nameCursorDoc
	if len(c) == 0 || json.Unmarshal(c, &d) != nil {
		return ""
	}
	return d.After
}

func pageSize(limit, bound int) int {
	if limit <= 0 || limit > bound {
		return bound
	}
	return limit
}

// suiteName is the name of a release directory as a level: the suite below dists/, else the directory itself.
func suiteName(dir string) string { return strings.TrimPrefix(dir, "dists/") }

// suiteDir is the release directory of a suite's level name.
func suiteDir(name string) string {
	if strings.Contains(name, "/") && !strings.HasPrefix(name, "dists/") {
		return name
	}
	return "dists/" + strings.TrimPrefix(name, "dists/")
}

// indexOfLevel is the binary index a three-part level names: dists/<suite> and <component>/binary-<architecture>/Packages.
func indexOfLevel(l discover.LevelRef) (dir, index string, err error) {
	if len(l.Path) != 3 {
		return "", "", errs.RefusedField(errs.InvalidValue("level", errs.ReasonUnknown, "A search of a Debian remote is restricted to a suite, a component and an architecture."))
	}
	return suiteDir(l.Path[0]), l.Path[1] + "/binary-" + l.Path[2] + "/Packages", nil
}

// Children implements [discover.Catalogue]: the root lists the suites the remote holds a release of and those of its mirror, a suite
// the components of its parsed binary indexes and those its release names, a component their architectures and those the release names,
// and an architecture the names of its index. A level named but not parsed is Unread (Q-CUR-272): Read the index reads it.
func (a remoteAdapter) Children(ctx context.Context, u discover.Upstream, rq discover.LevelRequest) (discover.LevelPage, error) {
	st, repoID, err := a.catalogueStore(u)
	if err != nil {
		return discover.LevelPage{}, err
	}
	if len(rq.Level.Path) == 3 {
		dir, index, err := indexOfLevel(rq.Level)
		if err != nil {
			return discover.LevelPage{}, err
		}
		hits, next, done, err := a.names(ctx, st, rows.CatalogueQuery{
			RepoID: repoID, Dir: dir, IndexPath: index, After: lastName(rq.Cursor), Limit: pageSize(rq.Limit, discover.MaxLevelEntries),
		})
		if err != nil {
			return discover.LevelPage{}, err
		}
		if len(hits) == 0 && len(rq.Cursor) == 0 {
			return levelKnown(ctx, u, rq.Level.Path)
		}
		return discover.LevelPage{Packages: hits, Total: -1, Cursor: next, Done: done}, nil
	}
	suites, err := st.CatalogueSuites(ctx, repoID)
	if err != nil {
		return discover.LevelPage{}, err
	}
	read := parsedLevels(suites, rq.Level.Path)
	named, known, err := a.namedLevels(ctx, u, rq.Level.Path)
	if err != nil {
		if len(read) == 0 {
			return discover.LevelPage{}, err
		}
		// The release does not read now: the level lists what Quader parsed, as before the release named more.
		named, known = nil, true
	}
	unread := map[string]bool{}
	for _, n := range named {
		if !read[n] {
			unread[n] = true
		}
	}
	names := make([]string, 0, len(read)+len(unread))
	for n := range read {
		names = append(names, n)
	}
	for n := range unread {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) == 0 && len(rq.Level.Path) > 0 {
		if !known {
			return discover.LevelPage{Total: 0, Done: true, Unknown: &discover.UnknownLevel{}}, nil
		}
		return discover.LevelPage{Total: 0, Done: true}, nil
	}
	page, next, done := pageStrings(names, rq.Cursor, pageSize(rq.Limit, discover.MaxLevelEntries))
	var pageUnread []string
	for _, n := range page {
		if unread[n] {
			pageUnread = append(pageUnread, n)
		}
	}
	return discover.LevelPage{Levels: page, Total: len(names), Cursor: next, Done: done, Unread: pageUnread}, nil
}

// parsedLevels is what the remote parsed below a level: at the root the suites it holds a parsed index of, at a suite the components of
// its parsed binary indexes, at a component their architectures.
func parsedLevels(suites []rows.CatalogueSuite, path []string) map[string]bool {
	set := map[string]bool{}
	if len(path) == 0 {
		for _, s := range suites {
			set[suiteName(s.Dir)] = true
		}
		return set
	}
	dir := suiteDir(path[0])
	for _, s := range suites {
		if s.Dir != dir {
			continue
		}
		for _, idx := range s.Indexes {
			comp, rest, ok := strings.Cut(idx, "/binary-")
			arch, _, ok2 := strings.Cut(rest, "/")
			switch {
			case !ok || !ok2:
			case len(path) == 1:
				set[comp] = true
			case comp == path[1]:
				set[arch] = true
			}
		}
	}
	return set
}

// namedLevels is what the upstream names below a level, read or not: at the root the suites of the mirror (no request), at a suite the
// Components of its release, at a component the release's Architectures, at most the two requests of the release (the stored copy while
// it is fresh). known is false when the upstream has no release of the suite, or the release's Components does not name the component;
// a release without the field, or one that does not read, names nothing and leaves the level known (as [levelKnown] does).
func (a remoteAdapter) namedLevels(ctx context.Context, u discover.Upstream, path []string) (names []string, known bool, err error) {
	if len(path) == 0 {
		for _, s := range SettingsOf(u.Settings()).Mirror.Suites {
			names = append(names, suiteName(s))
		}
		return names, true, nil
	}
	text, found, err := suiteRelease(ctx, u, suiteDir(path[0]))
	switch {
	case err != nil:
		return nil, false, err
	case !found:
		return nil, false, nil
	case text == nil:
		return nil, true, nil
	}
	p, err := control.Parse(text)
	if err != nil {
		return nil, true, nil //nolint:nilerr // a release that does not parse names nothing; the remote's own read reports it
	}
	comps := strings.Fields(p.Value("Components"))
	if len(path) == 1 {
		return comps, true, nil
	}
	if len(comps) > 0 && !containsString(comps, path[1]) {
		return nil, false, nil
	}
	return strings.Fields(p.Value("Architectures")), true, nil
}

// levelKnown is the page of a suite, a component or an architecture that lists nothing (Q-CUR-165): unknown when the upstream has no
// release of the suite (neither InRelease nor Release, the stored copy first, as the remote reads them; at most two requests), or when
// the release's Components or Architectures field does not name the component or the architecture; empty otherwise, and where the
// release does not say (a flat repository has no Components).
func levelKnown(ctx context.Context, u discover.Upstream, path []string) (discover.LevelPage, error) {
	empty := discover.LevelPage{Total: 0, Done: true}
	unknown := discover.LevelPage{Total: 0, Done: true, Unknown: &discover.UnknownLevel{}}
	text, found, err := suiteRelease(ctx, u, suiteDir(path[0]))
	switch {
	case err != nil:
		return discover.LevelPage{}, err
	case !found:
		return unknown, nil
	case len(path) < 2 || text == nil:
		return empty, nil
	}
	p, err := control.Parse(text)
	if err != nil {
		return empty, nil //nolint:nilerr // a release that does not parse says nothing about the level; the remote's own read reports it
	}
	if comps := strings.Fields(p.Value("Components")); len(comps) > 0 && !containsString(comps, path[1]) {
		return unknown, nil
	}
	if archs := strings.Fields(p.Value("Architectures")); len(path) == 3 && len(archs) > 0 && !containsString(archs, path[2]) {
		return unknown, nil
	}
	return empty, nil
}

// suiteRelease reads the release of a suite's directory through the catalogue's upstream: the signed text of its InRelease, else its
// Release; found is false when the upstream has neither. text is nil for an InRelease that is no cleartext message.
func suiteRelease(ctx context.Context, u discover.Upstream, dir string) (text []byte, found bool, err error) {
	doc, found, err := u.Document(ctx, joinDir(dir, FileInRelease), "")
	if err != nil {
		return nil, false, err
	}
	if found {
		text, err := openpgp.ClearText(doc, openpgp.Limits{})
		if err != nil {
			return nil, true, nil //nolint:nilerr // the release is there; whether it reads is the remote's to report
		}
		return text, true, nil
	}
	return u.Document(ctx, joinDir(dir, FileRelease), "")
}

// pageStrings pages a list held whole by an offset cursor.
func pageStrings(all []string, c discover.Cursor, limit int) ([]string, discover.Cursor, bool) {
	from := min(discover.Offset(c), len(all))
	to := min(from+limit, len(all))
	if to < len(all) {
		return all[from:to], discover.OffsetCursor(to), false
	}
	return all[from:to], nil, true
}

// Package implements [discover.Catalogue]: the rows of the name in the parsed binary indexes, one version per row group, newest first by
// dpkg's order, with the size and the digest of its first architecture and every architecture as its platforms.
func (a remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	st, repoID, err := a.catalogueStore(u)
	if err != nil {
		return discover.PackageInfo{}, err
	}
	entries, err := st.CatalogueRows(ctx, repoID, strings.ToLower(strings.TrimSpace(name)))
	if err != nil {
		return discover.PackageInfo{}, err
	}
	if len(entries) == 0 {
		// The archive looks no name up: the answer is what the parsed indexes list, and says whether there are any (Q-CUR-287).
		suites, err := st.CatalogueSuites(ctx, repoID)
		read := slices.ContainsFunc(suites, func(s rows.CatalogueSuite) bool { return len(s.Indexes) > 0 })
		info := discover.PackageInfo{Indexed: true, IndexesRead: read}
		if !read {
			// None is read: the lookup names the suite a first read takes (Q-CUR-297). Debian names no level after it: its tab lists the
			// components and architectures with Read the index beside each (Q-CUR-272, Q-CUR-301).
			if suite := firstIndex(u); suite != nil {
				info.UnreadIndexes = [][]string{suite}
			}
		}
		return info, err
	}
	byVersion := map[string]*discover.VersionFacts{}
	var order []string
	for _, e := range entries {
		f, ok := byVersion[e.Version]
		if !ok {
			f = &discover.VersionFacts{Version: e.Version, Size: e.Size, Digest: "sha256:" + hexOf(e.SHA256)}
			byVersion[e.Version] = f
			order = append(order, e.Version)
		}
		if p := e.Architecture; !containsString(f.Platforms, p) {
			f.Platforms = append(f.Platforms, p)
		}
	}
	sort.Slice(order, func(i, j int) bool { return version.Compare(order[i], order[j]) > 0 })
	all := make([]discover.VersionFacts, 0, len(order))
	for _, v := range order {
		f := byVersion[v]
		sort.Strings(f.Platforms)
		all = append(all, *f)
	}
	info := discover.PackageInfo{Found: true, Name: entries[0].Package, Description: newestDescription(entries, all)}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(all, rq)
	return info, nil
}

// newestDescription is the short description of the newest version's rows, which the parse of the indexes kept (R-DEB-036,
// remote-curation.md R-CUR-028): no request. The long description, the homepage and the relations of the index's paragraph are not
// kept by the parse, so the tab Upstream does not show them before a version is stored (Q-CUR-262).
func newestDescription(entries []rows.Entry, newestFirst []discover.VersionFacts) string {
	if len(newestFirst) == 0 {
		return ""
	}
	for _, e := range entries {
		if e.Version == newestFirst[0].Version && e.Description != "" {
			return e.Description
		}
	}
	return ""
}

func containsString(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func hexOf(b [32]byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 64)
	for i, c := range b {
		out[2*i], out[2*i+1] = digits[c>>4], digits[c&15]
	}
	return string(out)
}
