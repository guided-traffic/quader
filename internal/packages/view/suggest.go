package view

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The package suggestions of the search field (R-API-061, R-API-062, R-API-064). They are read without the aggregation of the
// list and without enumerating candidate versions: statement A takes the names that start with the text, statement B, while A
// leaves room, the names whose words begin with the words of the text, statement C, while A and B leave room, the names that hold
// the text or have a word like it (pg_trgm, the ladder of textfold.Match); each reads at most SuggestCandidates rows. While they leave
// room, rung D asks the formats with a wiki finder for at most SuggestCandidates versions whose wiki text matches and keeps those whose
// wiki the caller may read (Q-API-569). A candidate in a repository the caller reads whole is readable; one in a repository it reads in
// part is decided on the package's document and the repository's include and exclude patterns (Q-API-275). What a request's examination
// stored of a remote the caller does not decide is none of the statements' versions (Q-API-632).

// SuggestCandidates bounds the rows each package statement of a suggestion request reads.
const SuggestCandidates = 200

// SuggestQuery is the text of a request as the package statements take it; the API builds it (R-API-062).
type SuggestQuery struct {
	// Text is q trimmed and lower-cased.
	Text string
	// Low and High bound the names that start with Text in byte order; HasHigh is false when no upper bound exists, and then
	// statement A does not run.
	Low, High string
	HasHigh   bool
	// TSQuery is the to_tsquery text of the words of Text; "" when the text has no word, and then statement B does not run.
	TSQuery string
	// Contains is the LIKE pattern of a name that holds Text (textfold.Contains), "" for a text shorter than textfold.MinPart; Fuzzy
	// asks for the names that hold a word of the vocabulary like Text (a text of textfold.MinSimilar characters or more: SimilarRe).
	// Statement C runs when either finds something to ask.
	Contains string
	Fuzzy    bool
	// Limit is the number of packages the answer shows.
	Limit int
	// Decides reports whether the caller decides the requests of a remote repository, as in [ScopeRequest]; nil decides none.
	Decides func(repoID int64) bool
	// Virtual reports whether the caller reads a virtual repository; nil reads none.
	Virtual func(repoID int64) bool
}

// Suggestion is one package of the suggestions, placed in the first repository by qualified name that holds it and that the
// caller reads (R-API-062).
type Suggestion struct {
	ID     string
	Format string
	// Name is the display name; Key the stored, normalized name the rank is computed on.
	Name string
	Key  string
	Repo qname.Repo
	// Rank is 0 for a name equal to the text, 1 for a name that starts with it, 2 for a match by words, 3 for a name that holds it, 4
	// for a name with a word like it (R-API-062), 5 for a package found by a version's wiki text (wikiSuggestRank, Q-API-569).
	Rank int
	// score is the similarity of a suggestion of rank 4, the most similar first.
	score float32
	// Deprecated says that the latest version of the package in Repo is deprecated (R-API-085), as a row of the list marks it. It is
	// read for a repository the caller reads whole; one it reads in part decides on the package alone and marks nothing.
	Deprecated bool
}

// candidate is one row of the package statements.
type candidate struct {
	id, repo                  int64
	name, displayName, format string
	// byLadder marks a row of statement C, ranked by the ladder of its name and display name; score is its similarity.
	byLadder bool
	score    float32
	// byWiki marks a version rung D found by its wiki text, readable only with the wiki of version in its repository.
	byWiki  bool
	version string
}

// SimilarRank is the rank of a package whose name only holds a word like the text (R-API-062).
const SimilarRank = int(textfold.MatchSimilar)

// wikiSuggestRank is the rank of a package rung D found by a version's wiki text: below every match of its name (Q-API-569).
const wikiSuggestRank = 5

// Suggest answers the package suggestions of a caller: at most q.Limit packages, best first, and whether a readable match was
// left out. rs is the caller's read scope on the request's index over the physical repositories of topo.
func (s *Service) Suggest(ctx context.Context, rs authz.ReadScope, topo Topology, sq SuggestQuery) ([]Suggestion, bool, error) {
	repos, whole := s.suggestRepos(rs, topo)
	if len(repos) == 0 || (!sq.HasHigh && sq.TSQuery == "" && sq.Contains == "" && !sq.Fuzzy) {
		return nil, false, nil
	}
	withheld, err := s.suggestWithheld(ctx, topo, repos)
	if err != nil {
		return nil, false, err
	}
	examined, err := s.examinedOf(ctx, topo, repos, sq.Decides)
	if err != nil {
		return nil, false, err
	}
	for _, w := range examined {
		withheld = append(withheld, w.IDs()...)
	}
	refused, err := s.refusedOf(ctx, topo, repos, sq.Decides, sq.Virtual)
	if err != nil {
		return nil, false, err
	}
	readable := suggestReadable(rs, topo, whole, examined, refused)
	found := map[string]Suggestion{}
	keep := func(rows []candidate) {
		for _, c := range rows {
			if !readable(c) {
				continue
			}
			k := c.format + "\x1f" + c.name
			cur, seen := found[k]
			if seen && !topo.Less(c.repo, topo.ID(cur.Repo)) {
				continue
			}
			rank := suggestionRank(sq.Text, c.name)
			switch {
			case c.byWiki:
				rank = wikiSuggestRank
			case c.byLadder:
				rank = ladderRank(sq.Text, c.name, c.displayName)
			}
			if seen && cur.Rank < rank {
				continue // the row of another repository ranks better through its own statement
			}
			found[k] = Suggestion{
				ID: ID(c.format, c.name), Format: c.format, Name: c.displayName, Key: c.name, Repo: topo.Name(c.repo),
				Rank: rank, score: c.score,
			}
		}
	}
	err = s.read(ctx, func(qs *q.Queries) error {
		return suggestStatements(ctx, qs, sq, ids(repos), ids(withheld), keep, func() int { return len(found) })
	})
	if err != nil {
		return nil, false, err
	}
	if len(found) <= sq.Limit {
		if err := s.suggestWiki(ctx, topo, repos, withheld, sq.Text, keep); err != nil {
			return nil, false, err
		}
	}
	out := make([]Suggestion, 0, len(found))
	for _, sg := range found {
		out = append(out, sg)
	}
	slices.SortFunc(out, func(a, b Suggestion) int {
		return cmp.Or(cmp.Compare(a.Rank, b.Rank), cmp.Compare(b.score, a.score), strings.Compare(a.Key, b.Key), strings.Compare(a.Format, b.Format))
	})
	more := len(out) > sq.Limit
	out = out[:min(sq.Limit, len(out))]
	if err := s.markDeprecated(ctx, topo, out, whole, withheld); err != nil {
		return nil, false, err
	}
	return out, more, nil
}

// suggestReadable decides a candidate for the caller of rs: whole are the repositories it reads whole, examined what the requests'
// examinations withhold from it, refused what the claims refuse its remotes. The statements leave the withheld versions out by their ids already; the check by name holds for a
// version an examination stored after examined was read.
func suggestReadable(rs authz.ReadScope, topo Topology, whole map[int64]bool, examined map[int64]rc.Withheld,
	refused refusedIn,
) func(candidate) bool {
	return func(c candidate) bool {
		if x := examined[c.repo]; refused.holds(c.repo, c.name) || x.Package(c.name) || c.byWiki && x.Version(c.name, c.version) {
			return false
		}
		if c.byWiki && !rs.MayReadWiki(topo.Name(c.repo), c.name, c.version) {
			return false // the wiki is never more open than the artifacts (R-AUTHZ-034): a reader of the wiki reads the version
		}
		return whole[c.repo] || topo.Admits(c.repo, c.name) && rs.MayRead(topo.Name(c.repo), c.name, "")
	}
}

// suggestRepos are the physical repositories of the formats the service serves that the caller reads, and of them those it reads
// whole (ReadAll without include or exclude patterns).
func (s *Service) suggestRepos(rs authz.ReadScope, topo Topology) ([]int64, map[int64]bool) {
	have := map[string]bool{}
	for _, f := range s.adapters.Formats() {
		have[f] = true
	}
	var repos []int64
	whole := map[int64]bool{}
	for _, id := range topo.Physical() {
		r, _ := topo.Repository(id)
		if !have[r.Format] {
			continue
		}
		switch shape := rs.Shape(r.Name); {
		case shape == authz.ReadAll && !topo.Restricts(id):
			whole[id] = true
			repos = append(repos, id)
		case shape != authz.ReadNone:
			repos = append(repos, id)
		}
	}
	return repos, whole
}

// suggestStatements runs statements A, B and C of R-API-064 in their transaction, B and C only while the readable packages found so far
// (found) leave room, and hands each statement's rows to keep. A row of A or B is not read again by a later statement (skip).
func suggestStatements(ctx context.Context, qs *q.Queries, sq SuggestQuery, repos, withheld []int64, keep func([]candidate),
	found func() int,
) error {
	if err := qs.SearchCustomPlans(ctx); err != nil {
		return err
	}
	var skip []int64
	plain := func(id, repo int64, name, display, format string) candidate {
		skip = append(skip, id)
		return candidate{id: id, repo: repo, name: name, displayName: display, format: format}
	}
	if sq.HasHigh {
		rows, err := qs.SearchPackagesByPrefix(ctx, q.SearchPackagesByPrefixParams{
			Repos: repos, Low: sq.Low, High: sq.High, Withheld: withheld, MaxRows: SuggestCandidates,
		})
		if err != nil {
			return err
		}
		cands := make([]candidate, 0, len(rows))
		for _, r := range rows {
			cands = append(cands, plain(r.ID, r.RepoID, r.Name, r.DisplayName, r.Format))
		}
		keep(cands)
	}
	if sq.TSQuery != "" && found() <= sq.Limit {
		rows, err := qs.SearchPackagesByWords(ctx, q.SearchPackagesByWordsParams{
			Repos: repos, Query: sq.TSQuery, Skip: ids(skip), Withheld: withheld, MaxRows: SuggestCandidates,
		})
		if err != nil {
			return err
		}
		cands := make([]candidate, 0, len(rows))
		for _, r := range rows {
			cands = append(cands, plain(r.ID, r.RepoID, r.Name, r.DisplayName, r.Format))
		}
		keep(cands)
	}
	if (sq.Contains == "" && !sq.Fuzzy) || found() > sq.Limit {
		return nil
	}
	similar, near := "", ""
	if sq.Fuzzy {
		words, nearest, err := similarWords(ctx, qs, sq.Text)
		if err != nil {
			return err
		}
		similar, near = textfold.WholeWords(words), textfold.WholeWords(nearest)
	}
	if sq.Contains == "" && similar == "" {
		return nil
	}
	rows, err := qs.SearchPackagesByTrigram(ctx, q.SearchPackagesByTrigramParams{
		Repos: repos, NameText: sq.Text, Contains: sq.Contains, SimilarRe: similar, NearRe: near, Skip: ids(skip), Withheld: withheld,
		MaxRows: SuggestCandidates,
	})
	if err != nil {
		return err
	}
	cands := make([]candidate, 0, len(rows))
	for _, r := range rows {
		cands = append(cands, candidate{
			id: r.ID, repo: r.RepoID, name: r.Name, displayName: r.DisplayName, format: r.Format, byLadder: true, score: r.Score,
		})
	}
	keep(cands)
	return nil
}

// markDeprecated marks the suggestions whose package's latest version in the repository they are placed in is deprecated (R-API-085):
// the candidates of the latest version by the stored sort key (PackageViewLatest) for the suggestions placed in a repository the caller
// reads whole, and markLatestDeprecated over them. It reads nothing for an answer without such a suggestion.
func (s *Service) markDeprecated(ctx context.Context, topo Topology, out []Suggestion, whole map[int64]bool, withheld []int64) error {
	var pkgs []string
	var repos []int64
	for _, sg := range out {
		if id := topo.ID(sg.Repo); whole[id] {
			pkgs = append(pkgs, sg.Format+"\x1f"+sg.Key)
			repos = append(repos, id)
		}
	}
	if len(pkgs) == 0 {
		return nil
	}
	var rows []q.PackageViewLatestRow
	if err := s.read(ctx, func(qs *q.Queries) (err error) {
		rows, err = qs.PackageViewLatest(ctx, q.PackageViewLatestParams{
			Withheld: ids(withheld), Whole: ids(repos), Rows: []string{}, Readable: json.RawMessage("{}"), Packages: pkgs, Scope: ids(repos), HasRepos: true, Repos: ids(repos),
		})
		return err
	}); err != nil {
		return err
	}
	sc := Scope{topo: topo, whole: repos}
	return markLatestDeprecated(ctx, s.adapters, topo, out, rows, func(ctx context.Context, pkgIDs []int64, versions []string) ([]q.PackageViewVersionsRow, error) {
		return s.versionRows(ctx, sc, pkgIDs, versions, false, withheld)
	})
}

// markLatestDeprecated marks each suggestion by its package's latest version among the candidates rows: the latest by latestOf, or the
// version its format names (namedLatest), as the list and the package's page choose it, and the formats' summaries of those versions.
// Each version goes to its format with its repository's id, name and class, as the list passes it (Topology.Version, R-HF-014).
func markLatestDeprecated(ctx context.Context, adapters Adapters, topo Topology, out []Suggestion, rows []q.PackageViewLatestRow, read rowsReader) error {
	byPkg := map[string][]q.PackageViewVersionsRow{}
	pkgOf := map[int64]int64{}
	for _, r := range rows {
		k := r.Format + "\x1f" + r.Name + "\x1f" + topo.Name(r.RepoID).String()
		byPkg[k] = append(byPkg[k], q.PackageViewVersionsRow{
			VersionID: r.VersionID, Format: r.Format, Name: r.Name, Version: r.Version, CreatedAt: r.CreatedAt, RepoID: r.RepoID,
		})
		pkgOf[r.VersionID] = r.PackageID
	}
	var picks []latestPick
	var picked []int
	for i, sg := range out {
		a, ok := adapters.For(sg.Format)
		if !ok {
			continue
		}
		// The candidates are one package row's: at most one version it ranks, chosen by the stored flag (PackageViewLatest), so the
		// adapter's answer of a pre-release decides nothing among them (Q-ARCH-1507).
		if l, ok := latestOf(a, byPkg[sg.Format+"\x1f"+sg.Key+"\x1f"+sg.Repo.String()]); ok {
			picks, picked = append(picks, latestPick{pkgID: pkgOf[l.VersionID], row: l}), append(picked, i)
		}
	}
	if err := namedLatest(ctx, adapters, topo, picks, read); err != nil {
		return err
	}
	latest := make([]int64, len(out))
	byFormat := map[string][]Version{}
	for j, i := range picked {
		l := picks[j].row
		latest[i] = l.VersionID
		byFormat[l.Format] = append(byFormat[l.Format], topo.Version(l.VersionID, l.Format, l.RepoID, l.Name, l.Version))
	}
	deprecated := map[int64]bool{}
	for format, vs := range byFormat {
		a, _ := adapters.For(format)
		got, err := a.Describe(ctx, vs, FieldSummary, func(string) bool { return true })
		if err != nil {
			return err
		}
		for id, d := range got {
			deprecated[id] = d.Deprecation != nil
		}
	}
	for i := range out {
		out[i].Deprecated = latest[i] != 0 && deprecated[latest[i]]
	}
	return nil
}

// suggestionRank is the rank of a package name (R-API-062): 0 equal to the text, 1 starts with it, 2 a match by words. It is
// computed on the name and not on the statement that found it, so a name that statement A left out for its bound and statement
// B found ranks as it should.
func suggestionRank(text, name string) int {
	folded := textfold.Fold(name)
	switch {
	case folded == text:
		return 0
	case strings.HasPrefix(folded, text):
		return 1
	}
	return 2
}

// ladderRank is the rank of a row of statement C by the ladder of textfold.Match, the better of its name and its display name: 0 equal,
// 1 prefix, 2 a word starts with the text, 3 holds it, 4 a word like it (the statement found it similar).
func ladderRank(text, name, displayName string) int {
	m := min(textfold.MatchOf(textfold.Fold(name), text), textfold.MatchOf(textfold.Fold(displayName), text))
	if int(m) >= SimilarRank {
		return SimilarRank
	}
	return int(m)
}

// suggestWiki is rung D (Q-API-569): the formats with a wiki finder name at most SuggestCandidates versions each whose wiki text matches
// the text, the ones they stored last, one statement reads their repositories and names, and keep decides each by the wiki of its
// version. A withheld version is none.
func (s *Service) suggestWiki(ctx context.Context, topo Topology, repos, withheld []int64, text string, keep func([]candidate)) error {
	f := Find{Repos: topo.Texts(repos), Text: text}
	var found []int64
	for _, fm := range s.adapters.Formats() {
		a, _ := s.adapters.For(fm)
		w, ok := a.(WikiFinder)
		if !ok {
			continue
		}
		got, err := w.FindWiki(ctx, f, SuggestCandidates)
		if err != nil {
			return err
		}
		found = append(found, got...)
	}
	rows, err := s.versionsByID(ctx, found)
	if err != nil {
		return err
	}
	cands := make([]candidate, 0, len(rows))
	for _, r := range rows {
		if !slices.Contains(withheld, r.ID) {
			cands = append(cands, candidate{id: r.ID, repo: r.RepoID, name: r.Name, displayName: r.DisplayName, format: r.Format, byWiki: true, version: r.Version})
		}
	}
	keep(cands)
	return nil
}

// suggestWithheld are the stored versions the formats of the repositories do not serve, as the list reads them.
func (s *Service) suggestWithheld(ctx context.Context, topo Topology, repos []int64) ([]int64, error) {
	formats := map[string]bool{}
	for _, id := range repos {
		r, _ := topo.Repository(id)
		formats[r.Format] = true
	}
	texts := topo.Texts(repos)
	var out []int64
	for _, f := range s.adapters.Formats() {
		a, ok := s.adapters.For(f)
		if !ok || !formats[f] {
			continue
		}
		got, err := a.Withheld(ctx, texts)
		if err != nil {
			return nil, err
		}
		out = append(out, got...)
	}
	return out, nil
}
