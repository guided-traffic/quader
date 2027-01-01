package npm

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/textfold"
)

// npm's search, `GET -/v1/search?text=&size=&from=` (R-NPM-037, Q-NPM-99, Q-NPM-100): `npm search` and `pnpm search` (pnpm 10 hands
// the command to npm, pnpm 11.28.9 sends text and size and reads objects[].package as npm does). A local repository searches its
// packages, a remote its stored documents and never its upstream, a virtual the members of its plan (R-NPM-030), each name once, from
// the first member in resolution order that holds it for the caller. Every name is decided before it is counted: the caller's read
// (R-AUTHZ-007), the endpoint's exposure (R-NPM-048), a remote's delivery rules (R-NPM-049), the patterns, claims and pin rules that
// keep a name away from a member (R-REPO-005, R-REPO-019).

const (
	// searchDefaultSize, searchMaxSize and searchMaxFrom are the bounds of size and from (Q-NPM-100): npm's own default page, the
	// public registry's largest page, and its window, beyond which it answers its first page again.
	searchDefaultSize = 20
	searchMaxSize     = 250
	searchMaxFrom     = 5000
	// searchMaxTerms bounds the words and qualifiers of a text that count (Q-NPM-99).
	searchMaxTerms = 32
	// searchBatch is the page a scan asks the store for.
	searchBatch = 1000
	// maxSearchScan bounds the matches the scans of one request read where Go decides the names (Q-NPM-100, H-3531): a virtual
	// repository, a caller whose read is decided per name, a view or patterns. A query that matches more answers 400, never a count
	// that is partial.
	maxSearchScan = 50_000
)

// searchParams is a parsed search request: the query of every member, its page, and whether the page lies beyond the window.
type searchParams struct {
	query      rows.SearchQuery
	from, size int
	beyond     bool
}

// parseSearch reads the parameters of a search (Q-NPM-99, Q-NPM-100). text is split at white space; `scope:<scope>` (with or without
// "@") and `keywords:<k1,k2>` are qualifiers, every other term is free text, whose words are prefixes that must all occur in the
// name, the keywords or the description of the version latest names. The scopes of every scope: qualifier are alternatives, and so are
// the keywords of every keywords: qualifier, each compared whole. size outside 1 to 250 is the nearest bound, size that is
// no number 20; from below 0 or no number is 0, and a from beyond 5,000 is a page beyond the window. quality, popularity and
// maintenance are accepted and ignored.
func parseSearch(v url.Values) searchParams {
	p := searchParams{size: searchDefaultSize}
	if n, err := strconv.Atoi(v.Get("size")); err == nil {
		p.size = min(max(n, 1), searchMaxSize)
	}
	if n, err := strconv.Atoi(v.Get("from")); err == nil && n > 0 {
		p.from = n
	}
	p.beyond = p.from > searchMaxFrom
	terms := strings.Fields(v.Get("text"))
	if len(terms) > searchMaxTerms {
		terms = terms[:searchMaxTerms]
	}
	var free []string
	for _, t := range terms {
		key, value, ok := strings.Cut(t, ":")
		switch {
		case ok && strings.EqualFold(key, "scope"):
			if s := textfold.Fold(strings.TrimPrefix(value, "@")); s != "" && !slices.Contains(p.query.Scopes, s) {
				p.query.Scopes = append(p.query.Scopes, s)
			}
		case ok && strings.EqualFold(key, "keywords"):
			for _, k := range strings.Split(value, ",") {
				if f := textfold.Fold(strings.TrimSpace(k)); f != "" && !slices.Contains(p.query.Keywords, f) {
					p.query.Keywords = append(p.query.Keywords, f)
				}
			}
		default:
			free = append(free, t)
		}
	}
	p.query.Exact = strings.Join(free, " ")
	p.query.TSQuery = textfold.PrefixQuery(p.query.Exact)
	return p
}

// searchStoreOf finds the data port the replica was bound with.
func searchStoreOf(h formats.Host) (Store, error) {
	return storeOf(h.FormatData(ID))
}

// handleSearch serves GET -/v1/search. The route's read of the repository ran (R-ARCH-011 step 2); which names the caller may see is
// decided here, before anything is counted.
func (f *Format) handleSearch(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	p := parseSearch(rq.URL.Query())
	st, err := searchStoreOf(rq.Host)
	if err != nil {
		return err
	}
	hits, total, err := f.runSearch(ctx, rq, st, p)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	return writeJSON(w, http.StatusOK, renderSearch(rq.Host.Links(rq).Page, hits, total, time.Now()))
}

// searchMember is one repository a search reads: the repository the client addressed, or a member of the plan of the virtual one.
type searchMember struct {
	ref formats.RepoRef
	// remote searches the stored documents; withGone keeps those of packages the upstream deleted (npm.serveRemovedVersions).
	remote, withGone bool
	// mayFill says that the caller may bring a remote member's content into its cache (formats.PlannedMember.MayFill).
	mayFill bool
	// admits is the member's include and exclude patterns (R-REPO-005); nil admits every name.
	admits func(name string, isPath bool) bool
	// delivers is the delivery rules of a remote (R-NPM-049); nil when it delivers everything.
	delivers tagView
}

// searchMembers returns the repositories the request searches, in resolution order: the addressed repository, or the members of
// the virtual repository's plan (R-NPM-030), which leaves out every member the caller cannot read.
func searchMembers(ctx context.Context, rq *formats.Request) ([]searchMember, error) {
	if rq.Repo.Class != formats.Virtual {
		m := searchMember{ref: rq.RepoRef(), remote: rq.Repo.Class == formats.Remote, delivers: rulesViewOf(rq), admits: rq.Repo.Admits}
		m.withGone = settingsOf(rq.Repo.Config).ServeRemovedVersions
		return []searchMember{m}, nil
	}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, formats.Path{}, formats.PathInfo{Kind: formats.PathVolatile})
	if err != nil || !plan.Admitted {
		return nil, err
	}
	out := make([]searchMember, 0, len(plan.Members))
	for _, pm := range plan.Members {
		m := searchMember{ref: pm.Member, remote: pm.Tier == formats.TierRemote}
		withRemoved := false
		m.admits, withRemoved = memberOf(rq, pm.Member.Name)
		if m.remote {
			m.withGone, m.mayFill = withRemoved, pm.MayFill
			if mr := memberWithRules(rq, pm.Member); mr != nil {
				m.delivers = setView{mr.Set}
			}
		}
		out = append(out, m)
	}
	return out, nil
}

// memberOf finds an effective member of the virtual repository by key and returns the include and exclude patterns that apply to
// the names it supplies, its own and those of each nested virtual repository it is reached through (R-REPO-018), and its
// npm.serveRemovedVersions; a key it does not find admits nothing.
func memberOf(rq *formats.Request, key qname.Repo) (admits func(name string, isPath bool) bool, servesRemoved bool) {
	for _, m := range rq.Repo.Members() {
		if m.Name != key {
			continue
		}
		through := rq.Repo.Through(key)
		return func(name string, isPath bool) bool {
			if !m.Admits(name, isPath) {
				return false
			}
			for _, c := range through {
				if !c.Admits(name, isPath) {
					return false
				}
			}
			return true
		}, settingsOf(m.Config).ServeRemovedVersions
	}
	return func(string, bool) bool { return false }, false
}

// candidate is a name the search keeps: the member that supplies it (its index), the version it is shown with and the score. moved is
// the hit of a package whose latest the caller may not see, shown with the newest version the caller may see (Q-NPM-114); nil for a
// package shown with its latest.
type candidate struct {
	member  int
	copied  bool // the version shown is a local member's copy of an upstream's
	name    string
	version string
	score   float64
	moved   *rows.SearchHit
}

// keptHits are the names a scan keeps, each once, and where each stands.
type keptHits struct {
	all []candidate
	at  map[string]int
}

// takes reports whether the scan keeps the name from a member: the first that supplies it does, and the hit of a remote member the caller
// may fill takes the place of a local member's that shows a copy, since what the upstream says of the package is not the copy's to say
// (R-NPM-031). A caller who may not fill it may not fetch the version it shows, and keeps the copy's.
func (k *keptHits) takes(name string, m searchMember) bool {
	i, ok := k.at[name]
	return !ok || m.remote && m.mayFill && k.all[i].copied
}

func (k *keptHits) add(c candidate) {
	if i, ok := k.at[c.name]; ok {
		k.all[i] = c
		return
	}
	k.at[c.name] = len(k.all)
	k.all = append(k.all, c)
}

// searchRun is one request's search over its members.
type searchRun struct {
	rq      *formats.Request
	st      Store
	members []searchMember
	scope   formats.ReadScope
	view    tagView
}

// runSearch returns the hits of the page and the number of names the caller may see that match. A local repository the caller
// reads whole, without a view or patterns, is counted and paged by the store; every other search reads the matches of
// its members in their order and decides each name (Q-NPM-100).
func (f *Format) runSearch(ctx context.Context, rq *formats.Request, st Store, p searchParams) ([]shownHit, int, error) {
	members, err := searchMembers(ctx, rq)
	if err != nil || len(members) == 0 {
		return nil, 0, err
	}
	keys := make([]qname.Repo, len(members))
	for i, m := range members {
		keys[i] = m.ref.Name
	}
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, keys)
	if err != nil {
		return nil, 0, err
	}
	s := &searchRun{rq: rq, st: st, members: members, scope: scope, view: viewOf(rq)}
	if s.whole() {
		return s.page(ctx, p)
	}
	kept, err := s.scan(ctx, p.query)
	if err != nil {
		return nil, 0, err
	}
	if p.beyond || p.from >= len(kept) {
		return nil, len(kept), nil
	}
	hits, err := s.hits(ctx, kept[p.from:min(p.from+p.size, len(kept))])
	return hits, len(kept), err
}

// whole reports whether the store may count and page: one local repository, read whole, no view, no patterns. A remote is always
// decided name by name: its delivery rules and a global claim under the remote refusal (R-REPO-023) keep names away.
func (s *searchRun) whole() bool {
	m := s.members[0]
	return len(s.members) == 1 && s.rq.Repo.Class == formats.Local && s.scope.Shape(m.ref.Name) == formats.ReadAll &&
		s.view == nil && !s.rq.Repo.Restricts()
}

// query is the store's query of a member.
func (s *searchRun) query(q rows.SearchQuery, m searchMember) rows.SearchQuery {
	q.RepoID, q.Remote, q.WithGone = m.ref.ID, m.remote, m.withGone
	return q
}

// page is the search of a repository the store counts and pages.
func (s *searchRun) page(ctx context.Context, p searchParams) ([]shownHit, int, error) {
	m := s.members[0]
	q := s.query(p.query, m)
	if p.beyond {
		q.Offset, q.Limit = 0, 1
		ms, err := s.st.Search(ctx, q)
		return nil, totalOf(ms), err
	}
	q.Offset, q.Limit = p.from, p.size
	ms, err := s.st.Search(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	if len(ms) == 0 && p.from > 0 { // a page beyond the last match still says how many there are
		q.Offset, q.Limit = 0, 1
		first, err := s.st.Search(ctx, q)
		return nil, totalOf(first), err
	}
	kept := make([]candidate, len(ms))
	for i, x := range ms {
		kept[i] = candidate{name: x.Name, version: x.Version, score: x.Score}
	}
	hits, err := s.hits(ctx, kept)
	return hits, totalOf(ms), err
}

func totalOf(ms []rows.SearchMatch) int {
	if len(ms) == 0 {
		return 0
	}
	return ms[0].Total
}

// scan reads the matches of every member in resolution order and keeps each name once (keptHits.takes), then orders the kept names
// (order). At most maxSearchScan matches are read.
func (s *searchRun) scan(ctx context.Context, q rows.SearchQuery) ([]candidate, error) {
	kept := keptHits{at: map[string]int{}}
	read := 0
	for i, m := range s.members {
		if s.scope.Shape(m.ref.Name) == formats.ReadNone {
			continue
		}
		mq := s.query(q, m)
		mq.Limit = searchBatch
		for mq.Offset = 0; ; mq.Offset += searchBatch {
			batch, err := s.st.Search(ctx, mq)
			if err != nil {
				return nil, err
			}
			if read += len(batch); read > maxSearchScan {
				return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The search matches too many packages to decide which you may see. Narrow the search.")
			}
			var moved []rows.SearchMatch
			for _, x := range batch {
				if !kept.takes(x.Name, m) {
					continue
				}
				pkg, latest, err := s.admits(ctx, m, x.Name, x.Version)
				if err != nil {
					return nil, err
				}
				switch {
				case pkg && latest:
					kept.add(candidate{member: i, name: x.Name, version: x.Version, copied: x.Copied, score: x.Score})
				case pkg:
					moved = append(moved, x)
				}
			}
			found, err := s.newestSeen(ctx, i, m, mq, moved)
			if err != nil {
				return nil, err
			}
			for _, c := range found {
				kept.add(c)
			}
			if len(batch) < searchBatch {
				break
			}
		}
	}
	s.order(kept.all)
	return kept.all, nil
}

// order sorts the kept names by score, member and name (Q-NPM-100), on an endpoint with rules by score and name (R-EP-018).
func (s *searchRun) order(kept []candidate) {
	slices.SortFunc(kept, func(a, b candidate) int {
		byMember := cmp.Compare(a.member, b.member)
		if s.rq.Endpoint.Rules {
			byMember = 0
		}
		return cmp.Or(cmp.Compare(b.score, a.score), byMember, strings.Compare(a.name, b.name))
	})
}

// admits decides one match of a member for the caller: whether the package may be listed (pkg: the endpoint's exposure and the member's
// delivery rules of the package, the caller's read, the member's include and exclude patterns, and what keeps the name away from it,
// searchguard.KeepsPackage: through a virtual repository its claims and pin rules, on a remote addressed directly a global claim under the
// remote refusal), and whether the caller may see the version latest names (latest). A package listed whose latest the caller may not
// see is answered with the newest version the caller may see (newestSeen, Q-NPM-114).
func (s *searchRun) admits(ctx context.Context, m searchMember, name, version string) (pkg, latest bool, err error) {
	for _, v := range []tagView{s.view, m.delivers} {
		if v != nil && !v.Package(name) {
			return false, false, nil
		}
	}
	if s.scope.Shape(m.ref.Name) == formats.ReadNone {
		return false, false, nil
	}
	if m.admits != nil && !m.admits(name, false) {
		return false, false, nil
	}
	away, err := searchguard.KeepsPackage(ctx, s.rq, m.ref, name)
	if err != nil || away {
		return false, false, err
	}
	return true, s.sees(m, name, version), nil
}

// sees reports whether the caller may see a version of a member's package: the endpoint's exposure, the member's delivery rules and,
// where the read is decided per row, the caller's read of it.
func (s *searchRun) sees(m searchMember, name, version string) bool {
	for _, v := range []tagView{s.view, m.delivers} {
		if v != nil && !v.Version(name, version) {
			return false
		}
	}
	return s.scope.Shape(m.ref.Name) != formats.ReadRows || s.scope.MayRead(m.ref.Name, name, version)
}

// newestSeen answers the matches of a member whose latest the caller may not see (Q-NPM-114): each package by the newest
// version the caller may see, by the rule that moves latest in a filtered document (R-NPM-016, R-NPM-048: the highest that is no
// pre-release, else the highest), read in one statement for the batch. A local package is shown with that version's text and kept only
// where that text matches the query, so a hidden version's text decides no hit; a remote's stored versions keep no text of their own,
// and its package is found by its document's, which is the upstream's, and shown with the version and its time. A package without a
// version the caller may see is left out.
func (s *searchRun) newestSeen(ctx context.Context, member int, m searchMember, q rows.SearchQuery, moved []rows.SearchMatch) ([]candidate, error) {
	if len(moved) == 0 {
		return nil, nil
	}
	names := make([]string, len(moved))
	for i, x := range moved {
		names[i] = x.Name
	}
	vs, err := s.st.SearchVersions(ctx, m.ref.ID, m.remote, names)
	if err != nil {
		return nil, err
	}
	seen := map[string][]rows.SearchVersion{}
	for _, v := range vs {
		if s.sees(m, v.Name, v.Version) {
			seen[v.Name] = append(seen[v.Name], v)
		}
	}
	out := make([]candidate, 0, len(moved))
	for _, x := range moved {
		texts := make([]string, len(seen[x.Name]))
		for i, v := range seen[x.Name] {
			texts[i] = v.Version
		}
		newest, ok := highestText(texts)
		if !ok {
			continue
		}
		hit, copied := rows.SearchHit{Name: x.Name, Version: newest, Maintainers: []string{}}, false
		for _, v := range seen[x.Name] {
			if v.Publisher != "" && !slices.Contains(hit.Maintainers, v.Publisher) {
				hit.Maintainers = append(hit.Maintainers, v.Publisher)
			}
			if v.Version == newest {
				hit.Description, hit.Keywords, hit.Date, hit.Publisher = v.Description, v.Keywords, v.Date, v.Publisher
				copied = v.Copied
			}
		}
		slices.Sort(hit.Maintainers)
		if !m.remote && !textMatches(q, hit) {
			continue
		}
		out = append(out, candidate{member: member, name: x.Name, version: newest, copied: copied, score: x.Score, moved: &hit})
	}
	return out, nil
}

// textMatches reports whether a version's text answers the query as the statements match a package's (Q-NPM-99): every free word a prefix
// of a word of the name, the keywords or the description, and one of the keywords: qualifier's keywords among its keywords. The scope:
// qualifier is the name's, the same for every version.
func textMatches(q rows.SearchQuery, h rows.SearchHit) bool {
	if len(q.Keywords) > 0 && !slices.ContainsFunc(h.Keywords, func(k string) bool { return slices.Contains(q.Keywords, textfold.Fold(strings.TrimSpace(k))) }) {
		return false
	}
	have := textfold.Words(h.Name + " " + strings.Join(h.Keywords, " ") + " " + h.Description)
	for _, w := range textfold.Words(q.Exact) {
		if !slices.ContainsFunc(have, func(h string) bool { return strings.HasPrefix(h, w) }) {
			return false
		}
	}
	return true
}

// hits reads what the page shows, each name from the member that supplies it, in the page's order. A name gone since the scan is left
// out; a hit whose version is no longer the one the scan decided is left out too, since the decision was the scan's.
func (s *searchRun) hits(ctx context.Context, page []candidate) ([]shownHit, error) {
	byMember := map[int][]string{}
	for _, c := range page {
		if c.moved == nil {
			byMember[c.member] = append(byMember[c.member], c.name)
		}
	}
	found := map[int]map[string]rows.SearchHit{}
	for i, names := range byMember {
		m := s.members[i]
		hs, err := s.st.SearchHits(ctx, m.ref.ID, m.remote, names)
		if err != nil {
			return nil, err
		}
		found[i] = make(map[string]rows.SearchHit, len(hs))
		for _, h := range hs {
			found[i][h.Name] = h
		}
	}
	out := make([]shownHit, 0, len(page))
	for _, c := range page {
		h, ok := found[c.member][c.name]
		if c.moved != nil {
			h, ok = *c.moved, true
		}
		if !ok || h.Version != c.version {
			continue
		}
		m := s.members[c.member]
		if !m.remote && !s.rq.Uploaders {
			h.Publisher, h.Maintainers = "", nil // accounts of the installation, told to some callers only (Q-NPM-1830)
		}
		project := m.ref.Name.Project
		if s.rq.Endpoint.Rules {
			project = s.rq.Addressed().Project // no answer there tells which member a hit came from (R-EP-018)
		}
		out = append(out, shownHit{SearchHit: h, score: c.score, project: project})
	}
	return out, nil
}

// shownHit is a hit of the page with its score and the project its page is linked in: that of the repository that supplied it, on an
// endpoint with rules that of the addressed one.
type shownHit struct {
	rows.SearchHit
	score   float64
	project string
}

// The answer's shape, as npm's client (libnpmsearch, npm's format-search-stream) and pnpm 11 read it: objects[].package with name,
// version, description, keywords, date, links, publisher and maintainers (npm reads maintainers on every hit), score, searchScore,
// total and time.

type searchResult struct {
	Objects []searchResultObject `json:"objects"`
	Total   int                  `json:"total"`
	Time    string               `json:"time"`
}

type searchResultObject struct {
	Package     searchPackage `json:"package"`
	Score       searchScore   `json:"score"`
	SearchScore float64       `json:"searchScore"`
}

type searchPackage struct {
	Name        string            `json:"name"`
	Scope       string            `json:"scope"`
	Version     string            `json:"version"`
	Description string            `json:"description,omitempty"`
	Keywords    []string          `json:"keywords"`
	Date        string            `json:"date,omitempty"`
	Links       map[string]string `json:"links"`
	Publisher   *searchUser       `json:"publisher,omitempty"`
	Maintainers []searchUser      `json:"maintainers"`
}

type searchUser struct {
	Username string `json:"username"`
}

type searchScore struct {
	Final  float64            `json:"final"`
	Detail map[string]float64 `json:"detail"`
}

// renderSearch renders the answer (R-NPM-037). scope is the scope without "@", "unscoped" for an unscoped name, as the public
// registry writes it; links.npm is the package's page in the hit's project, built by page
// (formats.LinkBuilder.Page, Q-NPM-116), and left out on an endpoint that names no page (endpoints.md Q-EP-112). Quader keeps no quality, popularity or maintenance figures: the three details are 1, so a client
// that weighs them keeps the text's order (Q-NPM-99).
func renderSearch(page func(route string) string, hits []shownHit, total int, now time.Time) searchResult {
	out := searchResult{Objects: make([]searchResultObject, 0, len(hits)), Total: total, Time: now.UTC().Format("2006-01-02T15:04:05.000Z")}
	for _, h := range hits {
		pkg := searchPackage{
			Name: h.Name, Scope: "unscoped", Version: h.Version, Description: h.Description, Keywords: h.Keywords,
			Links: map[string]string{}, Maintainers: make([]searchUser, 0, len(h.Maintainers)),
		}
		if link := page(packageRoute(h.project, h.Name)); link != "" {
			pkg.Links["npm"] = link
		}
		if pkg.Keywords == nil {
			pkg.Keywords = []string{}
		}
		if s, _, ok := strings.Cut(strings.TrimPrefix(h.Name, "@"), "/"); ok && strings.HasPrefix(h.Name, "@") {
			pkg.Scope = s
		}
		if !h.Date.IsZero() {
			pkg.Date = h.Date.UTC().Format("2006-01-02T15:04:05.000Z")
		}
		if h.Publisher != "" {
			pkg.Publisher = &searchUser{Username: h.Publisher}
		}
		for _, m := range h.Maintainers {
			pkg.Maintainers = append(pkg.Maintainers, searchUser{Username: m})
		}
		out.Objects = append(out.Objects, searchResultObject{
			Package:     pkg,
			Score:       searchScore{Final: h.score, Detail: map[string]float64{"quality": 1, "popularity": 1, "maintenance": 1}},
			SearchScore: h.score,
		})
	}
	return out
}

// packageRoute is the route of a package's page in a project, "projects/<project>/packages/npm/<name>", every segment escaped: a
// scoped name is two segments, as the web interface's routes read it.
func packageRoute(project, name string) string {
	var b strings.Builder
	b.WriteString("projects/" + url.PathEscape(project) + "/packages/" + string(ID))
	for _, seg := range strings.Split(name, "/") {
		b.WriteString("/" + url.PathEscape(seg))
	}
	return b.String()
}
