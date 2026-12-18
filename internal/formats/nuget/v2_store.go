package nuget

import (
	"cmp"
	"context"
	"encoding/base64"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/search"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/qname"
)

// The answers of a local repository's v2 feed (R-NUGET-042). A query never reaches the store as text: the store reads the
// versions of the IDs a query can name (the ID of the path, of id= or of the $filter, the IDs R-NUGET-010's search finds for a
// searchTerm, or every ID a batch at a time), and Go decides on each version what the request may see, which versions the function
// answers, what the $filter matches, the order and the page. Only the entries of the page are then read whole.
//
//	ID path ──► IDs ──► Store.V2Versions ──► mayRead, function, $filter ──► order, page ──► Store.V2Entries ──► entries
//
// Who may read what is the read scope of the decision point, as the v3 search asks it (R-AUTHZ-016), with the repository's patterns
// and the endpoint's exposure rules: an ID the caller may not read is an ID without versions, an empty feed (Q-NUGET-222), so a
// query never tells a package the caller cannot see from one that does not exist.

// v2IDBatch is the number of IDs whose versions one read of the store takes. The packages and versions one query looks at are
// bounded by the search's budget (maxSearchScan, Q-NUGET-76): a query that would look at more answers 400 and never a partial count.
const v2IDBatch = 500

// v2Match is a version a query matched: what the order needs and what the entry is completed with.
type v2Match struct {
	// rank is the place of the ID in the search's order, 0 for every ID of a query without a searchTerm.
	rank      int
	lowerID   string
	versionID int64
	// row holds the ID, the version and the latest flags; the texts the $filter compared are not kept.
	row odata.Row
	// downloads is the ID's download count over the versions the caller may read.
	downloads int64
}

// v2Local answers a query from the rows of a local repository.
func (f *Format) v2Local(ctx context.Context, rq *formats.Request, q odata.Query) (v2Answer, error) {
	key := rq.Repo.Name
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, []qname.Repo{key})
	if err != nil {
		return v2Answer{}, err
	}
	return f.v2FromRows(ctx, rq, q, scope, searchTarget{key: key, id: rq.RepoRef().ID, admits: patternsOf(rq.Repo)}, newScanBudget())
}

// v2FromRows answers a query from the rows of the repository t names: a local repository, a local member of the virtual repository
// rq addresses, or the versions a remote holds, whose delivery rules t carries (Q-NUGET-232). The read scope, the patterns of t and
// the exposure rules of the endpoint rq arrived on decide what the request may see; the entries name the repository rq addresses.
func (f *Format) v2FromRows(ctx context.Context, rq *formats.Request, q odata.Query, scope formats.ReadScope, t searchTarget, budget *scanBudget) (
	v2Answer, error,
) {
	st, err := searchStoreOf(rq.Host)
	if err != nil {
		return v2Answer{}, err
	}
	shape := scope.Shape(t.key)
	if shape == formats.ReadNone {
		return v2Answer{}, nil
	}
	view := viewOf(rq)
	s := &v2Selection{
		q: q, repoID: t.id, budget: budget,
		mayRead: func(lowerID, lowerVersion string) bool {
			if !t.admits.admits(lowerID) || view != nil && (!view.Package(lowerID) || !view.Version(lowerID, lowerVersion)) {
				return false
			}
			if t.delivers != nil && !t.delivers(lowerID, lowerVersion) {
				return false
			}
			return shape == formats.ReadAll || scope.MayRead(t.key, lowerID, lowerVersion)
		},
	}
	if q.Function == odata.PackageByKey {
		s.key = rq.Params.Get("version")
	}
	ids, every, err := s.ids(ctx, rq, st, shape, t, view == nil)
	if err != nil {
		return v2Answer{}, err
	}
	if every {
		err = s.readAll(ctx, st)
	} else {
		err = s.readIDs(ctx, st, ids)
	}
	if err != nil {
		return v2Answer{}, err
	}
	return s.page(ctx, rq, st)
}

// v2Selection is one query's walk over the versions of a repository.
type v2Selection struct {
	q       odata.Query
	repoID  int64
	mayRead func(lowerID, lowerVersion string) bool
	budget  *scanBudget
	// key is the URL form of the version Packages(Id,Version) names, "" for the other functions.
	key string
	// rank is the place of each ID in the search's order, nil without a searchTerm.
	rank    map[string]int
	matched []v2Match
}

// ids are the IDs the query can name, in the search's order for a searchTerm; every is true when the query names none and every
// ID of the repository is read.
func (s *v2Selection) ids(ctx context.Context, rq *formats.Request, st Store, shape formats.ReadShape, t searchTarget, noView bool) (
	ids []string, every bool, err error,
) {
	q := s.q
	filterID, hasFilterID := q.Filter.ID()
	var named string
	switch {
	case q.Function == odata.PackageByKey:
		named = rq.Params.Get("id")
	case q.Function == odata.FindPackagesByID:
		var ok bool
		if named, ok = lowerID(q.ID); !ok || hasFilterID && filterID != named {
			return nil, false, nil
		}
	case hasFilterID:
		var ok bool
		if named, ok = lowerID(filterID); !ok {
			return nil, false, nil
		}
	}
	if q.Function != odata.Search || len(q.Words) == 0 && len(q.Tags) == 0 {
		if named == "" {
			return nil, true, nil
		}
		return []string{named}, false, nil
	}
	terms, err := v2SearchTerms(q)
	if err != nil {
		return nil, false, err
	}
	found, err := s.searchIDs(ctx, st, shape, t, terms, noView)
	if err != nil {
		return nil, false, err
	}
	s.rank = make(map[string]int, len(found))
	for i, lowerID := range found {
		if named == "" || lowerID == named {
			s.rank[lowerID] = i
			ids = append(ids, lowerID)
		}
	}
	return ids, false, nil
}

// v2SearchTerms are the terms of R-NUGET-010's search for the words and the tags of a searchTerm, within its bounds. A tag:<t>
// is asked as a term over the tags and then held to a tag equal to <t> (tagsMatch); a tag with a double quote, which no phrase
// can hold, is left to that test alone.
func v2SearchTerms(q odata.Query) ([]rows.SearchTerm, error) {
	if len(q.SearchTerm) > search.MaxQueryBytes {
		return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The searchTerm is longer than "+strconv.Itoa(search.MaxQueryBytes)+" bytes.")
	}
	text := strings.Join(q.Words, " ")
	for _, tag := range q.Tags {
		if !strings.Contains(tag, `"`) {
			text += ` ` + search.FieldTags + `:"` + tag + `"`
		}
	}
	terms, more := search.Parse(text)
	if more {
		return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The searchTerm holds more than "+strconv.Itoa(search.MaxTerms)+" terms.")
	}
	return terms, nil
}

// searchIDs returns the IDs whose latest version the request may see under includePrerelease and semVerLevel satisfies the terms,
// in the search's rank order (R-NUGET-010). A caller who reads the repository whole, with no pattern and no exposure rule, is
// served by the store's count and order; any other caller's read is decided per version in a scan, as the v3 search decides it.
func (s *v2Selection) searchIDs(ctx context.Context, st Store, shape formats.ReadShape, t searchTarget, terms []rows.SearchTerm, noView bool) (
	[]string, error,
) {
	sq := rows.SearchQuery{RepoID: t.id, Terms: terms, Prerelease: s.q.IncludePrerelease, SemVer2: s.q.SemVer2}
	if shape == formats.ReadAll && !t.admits.restricts() && noView && t.delivers == nil {
		total, err := st.SearchCount(ctx, sq)
		if err != nil || total == 0 {
			return nil, err
		}
		if !s.budget.spend(total) {
			return nil, errScanTooLarge()
		}
		sq.KeysOnly, sq.Limit = true, total
		hits, err := st.Search(ctx, sq)
		if err != nil {
			return nil, err
		}
		ids := make([]string, len(hits))
		for i, h := range hits {
			ids[i] = h.LowerID
		}
		return ids, nil
	}
	sq.KeysOnly, sq.PerVersion = true, true
	versionTerms := versionTermsOf(terms)
	var (
		ids   []string
		spent int
	)
	start := func() {
		s.budget.refund(spent)
		ids, spent = nil, 0
	}
	visit := func(batch []rows.SearchHit) (bool, error) {
		spent += len(batch)
		if !s.budget.spend(len(batch)) {
			return false, errScanTooLarge()
		}
		for _, h := range batch {
			readable, latest := readableVersions(h, s.mayRead)
			if latest >= 0 && matchedAt(h, latest) && namesReadable(versionTerms, readable) {
				ids = append(ids, h.LowerID)
			}
		}
		return true, ctx.Err()
	}
	if err := scanAll(ctx, st, sq, start, visit); err != nil {
		return nil, err
	}
	return ids, nil
}

// readIDs reads the versions of the IDs a batch at a time.
func (s *v2Selection) readIDs(ctx context.Context, st Store, ids []string) error {
	for chunk := range slices.Chunk(ids, v2IDBatch) {
		versions, err := st.V2Versions(ctx, rows.V2Query{RepoID: s.repoID, LowerIDs: chunk})
		if err != nil {
			return err
		}
		if err := s.take(versions); err != nil {
			return err
		}
	}
	return nil
}

// readAll reads the versions of every ID of the repository, v2IDBatch IDs at a time in ID order.
func (s *v2Selection) readAll(ctx context.Context, st Store) error {
	after := ""
	for {
		versions, err := st.V2Versions(ctx, rows.V2Query{RepoID: s.repoID, After: after, Limit: v2IDBatch})
		if err != nil || len(versions) == 0 {
			return err
		}
		if err := s.take(versions); err != nil {
			return err
		}
		ids := 1
		for i := 1; i < len(versions); i++ {
			if versions[i].LowerID != versions[i-1].LowerID {
				ids++
			}
		}
		if ids < v2IDBatch {
			return ctx.Err()
		}
		after = versions[len(versions)-1].LowerID
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

// take decides on the versions of one read, which the store returns ID by ID.
func (s *v2Selection) take(versions []rows.V2Version) error {
	if !s.budget.spend(len(versions)) {
		return errScanTooLarge()
	}
	for len(versions) > 0 {
		n := 1
		for n < len(versions) && versions[n].LowerID == versions[0].LowerID {
			n++
		}
		s.takeID(versions[:n])
		versions = versions[n:]
	}
	return nil
}

// takeID decides on the versions of one ID: the latest flags over the versions the request may see (R-NUGET-041), then for each
// version whether the function answers it and whether the $filter matches it.
func (s *v2Selection) takeID(versions []rows.V2Version) {
	lowerID := versions[0].LowerID
	readable := make([]rows.V2Version, 0, len(versions))
	entries := make([]rows.VersionEntry, 0, len(versions))
	var downloads int64
	for _, v := range versions {
		if s.mayRead(lowerID, v.LowerVersion) {
			readable = append(readable, v)
			entries = append(entries, v.VersionEntry)
			downloads += v.Downloads
		}
	}
	latest, absolute := odata.LatestOf(entries, s.q.SemVer2)
	for i := range readable {
		v := &readable[i]
		if !s.answers(v) {
			continue
		}
		pv, err := version.Parse(v.FullVersion)
		if err != nil {
			continue
		}
		row := odata.Row{
			ID: v.DeclaredID, Version: pv, Title: v.Title, Description: v.Description, Tags: v.Tags,
			IsLatestVersion: v.LowerVersion == latest, IsAbsoluteLatestVersion: v.LowerVersion == absolute,
		}
		if !s.q.Filter.Match(&row) {
			continue
		}
		row.Title, row.Description, row.Tags = "", "", nil
		s.matched = append(s.matched, v2Match{rank: s.rank[lowerID], lowerID: lowerID, versionID: v.VersionID, row: row, downloads: downloads})
	}
}

// answers reports whether the function answers a version the request may read (R-NUGET-042): Packages(Id,Version) its one version,
// listed or not and of any SemVer level; FindPackagesById every version, the unlisted ones included; Search() and Packages() the
// listed ones; and a SemVer 2.0.0 version only with semVerLevel 2.0.0, a pre-release in Search() only with includePrerelease, and a
// tag:<t> of the searchTerm only where the version holds the tag.
func (s *v2Selection) answers(v *rows.V2Version) bool {
	if s.q.Function == odata.PackageByKey {
		return v.LowerVersion == s.key
	}
	if v.IsSemver2 && !s.q.SemVer2 {
		return false
	}
	switch s.q.Function {
	case odata.Search:
		return v.Listed && (s.q.IncludePrerelease || !v.IsPrerelease) && tagsMatch(v.Tags, s.q.Tags)
	case odata.Packages:
		return v.Listed
	}
	return true
}

// tagsMatch reports whether every tag a searchTerm names (tag:<t>) is one of a version's tags, compared without case.
func tagsMatch(tags, named []string) bool {
	for _, n := range named {
		if !slices.ContainsFunc(tags, func(t string) bool { return strings.EqualFold(t, n) }) {
			return false
		}
	}
	return true
}

// window orders what matched and cuts the page the query asks for. Without $orderby the order is the search's rank, then the ID,
// then the versions newest first (R-NUGET-042); with one it is the order asked, then the ID and the version, so a page boundary loses
// and repeats no entry.
func (s *v2Selection) window() (window []v2Match, total int) {
	order := s.q.OrderBy
	slices.SortFunc(s.matched, func(a, b v2Match) int {
		if order != odata.OrderNone {
			return order.Compare(&a.row, &b.row)
		}
		if c := cmp.Compare(a.rank, b.rank); c != 0 {
			return c
		}
		if c := strings.Compare(a.lowerID, b.lowerID); c != 0 {
			return c
		}
		return version.Compare(b.row.Version, a.row.Version)
	})
	total = len(s.matched)
	from := min(s.q.Skip, total)
	return s.matched[from:min(from+s.q.Limit(), total)], total
}

// page orders what matched, cuts the page the query asks for and reads its entries whole.
func (s *v2Selection) page(ctx context.Context, rq *formats.Request, st Store) (v2Answer, error) {
	window, total := s.window()
	if len(window) == 0 {
		return v2Answer{total: total}, nil
	}
	ids := make([]int64, len(window))
	for i, m := range window {
		ids[i] = m.versionID
	}
	read, err := st.V2Entries(ctx, s.repoID, ids)
	if err != nil {
		return v2Answer{}, err
	}
	byID := make(map[int64]*rows.V2Entry, len(read))
	for i := range read {
		byID[read[i].VersionID] = &read[i]
	}
	w := newV2Writer(rq)
	entries := make([]odata.Entry, 0, len(window))
	for _, m := range window {
		r, ok := byID[m.versionID]
		if !ok { // a version removed since it was selected drops out
			continue
		}
		e, err := w.entry(m, r.RegistrationVersion, r.SHA512, r.Size)
		if err != nil {
			return v2Answer{}, err
		}
		entries = append(entries, e)
	}
	return v2Answer{entries: entries, total: total}, nil
}

// v2Writer writes the entries of an answer for the repository the request addressed.
type v2Writer struct {
	links odata.Links
	pages rows.VersionPages
}

func newV2Writer(rq *formats.Request) *v2Writer {
	return &v2Writer{links: odata.Links{Feed: rq.Host.Links(rq).Registry(servingName(rq)) + FeedSegment + "/"}, pages: versionPages(rq)}
}

// entry writes the entry of a selected version from its row: the latest flags and the ID's download count of the selection, and the
// SHA-512 and the size of its package where Quader stores it or the upstream announced it (R-NUGET-041).
func (w *v2Writer) entry(m v2Match, r rows.RegistrationVersion, sha512 []byte, size int64) (odata.Entry, error) {
	links := w.links
	links.Page = w.pages(m.lowerID, r.LowerVersion)
	e, err := odata.EntryOf(r, links)
	if err != nil {
		return odata.Entry{}, err
	}
	e.IsLatestVersion, e.IsAbsoluteLatestVersion = m.row.IsLatestVersion, m.row.IsAbsoluteLatestVersion
	e.DownloadCount = m.downloads
	if len(sha512) > 0 {
		e.PackageHash, e.PackageSize = base64.StdEncoding.EncodeToString(sha512), size
	}
	return e, nil
}
