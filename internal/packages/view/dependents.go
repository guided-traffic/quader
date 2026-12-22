package view

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// MaxDependents bounds the dependents one read answers (R-API-086): the screen lists them and says how many more there are, which the
// package list filtered by dependsOn shows.
const MaxDependents = 50

// Dependent is a package that depends on another (R-API-086): named by its newest visible version whose range holds the version asked
// about, else by its newest visible version that depends (Q-API-456 as revised, Q-API-490), with that version's relations to it.
type Dependent struct {
	ID      string
	Format  string
	Name    string
	Key     string
	Version string
	// VersionID and Repo are the row of that version and its repository, whose malware state the entry carries (R-MAL-039).
	VersionID int64
	Repo      qname.Repo
	// Relations are the version's rows: the kind as its format names it ("" for a format with one list), the range as written, Via,
	// the name it asks for (the package's own, or a name the package provides: Debian's Provides), and whether the range holds the
	// version asked about.
	Relations []Relation
}

// Relation is one relation of a dependent's version.
type Relation struct {
	Kind  string
	Range string
	Via   string
	Holds Holds
}

// Dependents is the answer of [Service.Dependents].
type Dependents struct {
	Items []Dependent
	// Total counts the dependent packages the caller may read, each once, also those past the bound.
	Total int64
	// Whole is true when the caller reads every repository of the format (of the project, when one is asked) whole: the list is what the
	// installation holds, not only what the caller may read. It says nothing of a dependent and is the same for every package of the
	// format.
	Whole bool
}

// dependentRepos returns the physical repositories of a format the scope reads (whole or row by row), narrowed to a project when one is
// given, and whether the scope reads every physical repository of the format there whole.
func (sc Scope) dependentRepos(format, project string) (repos []int64, whole bool) {
	whole = true
	for _, id := range sc.topo.Physical() {
		r, ok := sc.topo.Repository(id)
		if !ok || r.Format != format || (project != "" && r.Name.Project != project) {
			continue
		}
		in := slices.Contains(sc.whole, id)
		if !in {
			whole = false
		}
		if in || slices.Contains(sc.rowRepos, id) || slices.Contains(sc.compiled, id) {
			repos = append(repos, id)
		}
	}
	return repos, whole
}

// ofFormats keeps the repositories of the formats.
func (sc Scope) ofFormats(repos []int64, formats []string) []int64 {
	var out []int64
	for _, id := range repos {
		if r, ok := sc.topo.Repository(id); ok && slices.Contains(formats, r.Format) {
			out = append(out, id)
		}
	}
	return out
}

// dependencyNames are the names a package is used under in the repositories: its own, and the names its visible versions provide.
func (s *Service) dependencyNames(ctx context.Context, sc Scope, qs *q.Queries, name string, repos, withheld []int64) ([]string, error) {
	provided, err := qs.PackageViewProvided(ctx, q.PackageViewProvidedParams{
		Repos: ids(repos), Name: name, Withheld: ids(withheld), Whole: ids(sc.whole), Rows: keys(sc.rows), Readable: sc.readableArg(),
	})
	if err != nil {
		return nil, err
	}
	return append([]string{name}, provided...), nil
}

// Dependents returns the packages of the format that depend on the package name in the repositories the caller may read (R-API-086,
// Q-API-456, Q-API-458), marked for its version (Q-API-490): each by its newest visible version whose range holds version, else by its
// newest visible version that depends, at most limit of them by name, with how many there are. found is false when the scope holds no
// such version, which the API answers 404 as every read of a version. The repositories are decided first, from the scope: a dependent
// in a repository the caller may not read is neither read nor counted. With a project, only that project's repositories count, as in
// the package list.
func (s *Service) Dependents(ctx context.Context, sc Scope, format, name, version, project string, limit int) (out Dependents, found bool, err error) {
	g, a, _, ok, err := s.oneVersionHeld(ctx, sc, format, name, version, false)
	if err != nil || !ok {
		return Dependents{}, false, err
	}
	repos, whole := sc.dependentRepos(format, project)
	out = Dependents{Items: []Dependent{}, Whole: whole}
	if len(repos) == 0 {
		return out, true, nil
	}
	withheld, err := s.withheld(ctx, sc, []string{format}, repos)
	if err != nil {
		return out, true, err
	}
	page := make([]int64, 0, len(g.rows))
	for _, r := range g.rows {
		page = append(page, r.VersionID)
	}
	var rows []q.PackageViewDependentsRow
	var cands []q.PackageViewDependentRangesRow
	var provided []q.PackageViewProvidedByRow
	err = s.read(ctx, func(qs *q.Queries) error {
		names, err := s.dependencyNames(ctx, sc, qs, name, repos, withheld)
		if err != nil {
			return err
		}
		rows, err = qs.PackageViewDependents(ctx, q.PackageViewDependentsParams{
			Repos: repos, Names: names, Self: name, Withheld: ids(withheld), Whole: ids(sc.whole), Rows: keys(sc.rows), Readable: sc.readableArg(),
			MaxRows: rows32(limit),
		})
		if err != nil || len(rows) == 0 {
			return err
		}
		if len(names) > 1 {
			if provided, err = qs.PackageViewProvidedBy(ctx, page); err != nil {
				return err
			}
		}
		shown := make([]string, len(rows))
		for i, r := range rows {
			shown[i] = r.Name
		}
		cands, err = qs.PackageViewDependentRanges(ctx, q.PackageViewDependentRangesParams{
			Names: names, Repos: repos, Dependents: shown, Withheld: ids(withheld), Whole: ids(sc.whole), Rows: keys(sc.rows), Readable: sc.readableArg(),
		})
		return err
	})
	if err != nil {
		return out, true, err
	}
	m := newMarker(a, name, version, provided)
	byName := candidatesByName(cands)
	for _, r := range rows {
		out.Total = r.Total
		newest := dependentVersion{version: r.Version, versionID: r.VersionID, repoID: r.RepoID}
		for i := range r.Kinds {
			if i < len(r.Ranges) && i < len(r.Vias) {
				newest.rels = append(newest.rels, Relation{Kind: r.Kinds[i], Range: r.Ranges[i], Via: r.Vias[i]})
			}
		}
		c := m.pick(byName[r.Name], newest)
		out.Items = append(out.Items, Dependent{
			ID: ID(format, r.Name), Format: format, Name: r.DisplayName, Key: r.Name, Version: c.version, VersionID: c.versionID,
			Repo: sc.topo.Name(c.repoID), Relations: c.rels,
		})
	}
	return out, true, nil
}

// dependentVersion is a version of a dependent the marks choose from, with its relations to the package.
type dependentVersion struct {
	version   string
	versionID int64
	repoID    int64
	rels      []Relation
}

// candidatesByName groups the rows of PackageViewDependentRanges by dependent and version, in their order: newest version first.
func candidatesByName(rows []q.PackageViewDependentRangesRow) map[string][]dependentVersion {
	out := map[string][]dependentVersion{}
	for _, r := range rows {
		cs := out[r.Name]
		if len(cs) == 0 || cs[len(cs)-1].versionID != r.VersionID {
			cs = append(cs, dependentVersion{version: r.Version, versionID: r.VersionID, repoID: r.RepoID})
		}
		cs[len(cs)-1].rels = append(cs[len(cs)-1].rels, Relation{Kind: r.Kind, Range: r.Range, Via: r.Via})
		out[r.Name] = cs
	}
	return out
}

// marker answers whether a relation holds the version on the page (Q-API-490), each distinct relation read once.
type marker struct {
	ranges   RangeReader
	self     string
	version  string
	provided map[string][]string
	seen     map[[2]string]Holds
}

func newMarker(a Adapter, self, version string, provided []q.PackageViewProvidedByRow) *marker {
	rr, _ := a.(RangeReader)
	m := &marker{ranges: rr, self: self, version: version, provided: map[string][]string{}, seen: map[[2]string]Holds{}}
	for _, p := range provided {
		m.provided[p.Name] = append(m.provided[p.Name], p.Version)
	}
	return m
}

// holds answers one relation: a range on the package's own name is held against the version; a range on a name the version provides
// against each version its Provides names for that name ("" for a name provided without one, which the format's rule decides), holding
// when one of them does; and a name the version does not provide (another version of the package does) holds nothing.
func (m *marker) holds(rel Relation) Holds {
	key := [2]string{rel.Via, rel.Range}
	if h, ok := m.seen[key]; ok {
		return h
	}
	h := HoldsUnknown
	switch {
	case m.ranges == nil:
	case rel.Via == m.self:
		h = m.ranges.RangeHolds(rel.Range, m.version)
	default:
		h = HoldsNo
		for _, v := range m.provided[rel.Via] {
			if got := m.ranges.RangeHolds(rel.Range, v); got == HoldsYes {
				h = HoldsYes
				break
			} else if got == HoldsUnknown {
				h = HoldsUnknown
			}
		}
	}
	m.seen[key] = h
	return h
}

// pick returns the newest of a dependent's candidates one of whose relations holds the version on the page, else newest, the newest
// version that depends; each with its relations marked.
func (m *marker) pick(cands []dependentVersion, newest dependentVersion) dependentVersion {
	for _, c := range cands {
		if marked, ok := m.mark(c); ok {
			return marked
		}
	}
	marked, _ := m.mark(newest)
	return marked
}

// mark marks the relations of a candidate and says whether one of them holds the version on the page.
func (m *marker) mark(c dependentVersion) (dependentVersion, bool) {
	rels := make([]Relation, len(c.rels))
	holds := false
	for i, r := range c.rels {
		r.Holds = m.holds(r)
		holds = holds || r.Holds == HoldsYes
		rels[i] = r
	}
	c.rels = rels
	return c, holds
}

// dependentVersions returns the versions of the format in the repositories that depend on the package name (the filter dependsOn of the
// list, R-API-086), bounded as a search is.
func (s *Service) dependentVersions(ctx context.Context, sc Scope, name string, repos []int64) ([]int64, error) {
	var out []int64
	err := s.read(ctx, func(qs *q.Queries) error {
		names, err := s.dependencyNames(ctx, sc, qs, name, repos, nil)
		if err != nil {
			return err
		}
		out, err = qs.PackageViewDependentVersions(ctx, q.PackageViewDependentVersionsParams{
			Repos: ids(repos), Names: names, Self: name, MaxRows: rows32(s.maxMatches + 1),
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(out) > s.maxMatches {
		return nil, tooBroad("dependsOn", "The filter dependsOn")
	}
	return out, nil
}
