package authz

import (
	"slices"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/rowfilter"
)

// The row decision of a listing compiled into data a statement applies (api-and-ui.md R-API-029, Q-API-165, H-299): the database
// returns only the versions the caller may read, so the time of a listing does not grow with the versions the caller cannot read and
// no bound refuses a reader of a large repository. CompileRows states, for one repository, what readScope.MayRead decides of every
// stored name and version, as evaluateWith decides a package-level read: the distribution of a Bastion, the gate of every nested
// virtual repository between the addressed one and the repository (a shut gate is "no row", Q-AUTHZ-25210), the endpoint's exposure, the
// level, content:bypass, content:metadata-read, the grants, the role, the repository's account and the token scope, each pattern by
// repository.Regexp. A CI token's grants are those of each of its contributions, met with the rows of the contribution's triggering user
// where it is bound to one (R-AUTHZ-014, R-CI-024). What CompileRows cannot state exactly it leaves to MayRead (ok false): a fixed subject
// (system, certificate, link), an exposure rule with a version range or without pre-releases on a format with the versions dimension (the
// format's version order decides those; a rule of a format without it holds prereleases true, endpoints.md Q-EP-117), a path pattern of a
// format that states no rule for its documents' paths, and a spelling of a format that states no rule for it.

// RowCompiler is the optional property of a [ReadScope] that compiles MayRead for the rows of one repository.
type RowCompiler interface {
	// CompileRows returns the filter that answers MayRead(repo, name, version) for every stored (normalized) name and version
	// (rowfilter.Evaluator, the database's readable_packages and row_readable); ok is false when the decision of some row is not one it can state.
	CompileRows(repo qname.Repo) (rowfilter.Repo, bool)
}

var _ RowCompiler = (*readScope)(nil)

// factor is one factor under construction: always holds for every row, otherwise a row must pass one of sets (none: no row).
type factor struct {
	always bool
	sets   []rowfilter.Set
}

var factorAlways = factor{always: true}

// alternative is a list of factors; one that never holds is dropped.
func alternative(fs ...factor) ([][]rowfilter.Set, bool) {
	out := [][]rowfilter.Set{}
	for _, f := range fs {
		switch {
		case f.always:
		case len(f.sets) == 0:
			return nil, false
		default:
			if slices.ContainsFunc(f.sets, rowfilter.Set.Unrestricted) {
				continue
			}
			out = append(out, f.sets)
		}
	}
	return out, true
}

// CompileRows implements [RowCompiler].
func (s *readScope) CompileRows(key qname.Repo) (rowfilter.Repo, bool) {
	allowed, ok := s.allowedRows(key)
	if !ok {
		return rowfilter.Repo{}, false
	}
	out := rowfilter.None()
	if len(allowed) == 0 {
		return out, true
	}
	c := rowCompiler{s: s, r: s.idx.repo(key)}
	ceiling, ok := c.ceiling()
	if !ok {
		return rowfilter.Repo{}, false
	}
	for _, a := range allowed {
		if alt, ok := alternative(append(a, ceiling)...); ok {
			out.Alts = append(out.Alts, alt)
		}
	}
	return c.finish(out)
}

// allowedRows is the decision of a read of a package of the repository before the endpoint's exposure, as alternatives of factors; none for
// a repository the subject reads no row of. ok is false where they cannot state it.
func (s *readScope) allowedRows(key qname.Repo) (alts [][]factor, ok bool) {
	sub := s.sub
	r := s.idx.repo(key)
	switch {
	case !s.idx.addressedReaches(s.addressed, key) || r == nil:
		return nil, true
	case r.Class == repository.Virtual:
		// A virtual repository holds no rows; MayRead decides a question about one.
		return nil, false
	case sub.Bastion != "" && (!s.idx.Distributes(sub.Bastion, key) || (!s.addressed.IsZero() && !s.idx.Distributes(sub.Bastion, s.addressed))):
		return nil, true
	case fixedSubject(sub):
		return nil, false
	case s.nestedGateShut(key):
		return nil, true
	}
	return rowCompiler{s: s, r: r}.allowed()
}

type rowCompiler struct {
	s *readScope
	r *repoInfo
}

// ceiling is the endpoint's exposure (ceilingRefuses, ExposureCeiling.Admits) as a factor; ok is false for a ceiling it cannot state.
func (c rowCompiler) ceiling() (factor, bool) {
	e, idx, endpoint := c.s.e, c.s.idx, c.s.sub.Endpoint
	switch cl := e.o.Ceiling.(type) {
	case nil, NoCeiling:
		return factorAlways, true
	case *ExposureCeiling:
		if endpoint == "" || cl.Mode(endpoint) == ExposureModeAll {
			return factorAlways, true
		}
		addressed := c.s.addressed
		if addressed.IsZero() {
			addressed = c.r.Name
		}
		ra := idx.repo(addressed)
		if ra == nil {
			return factor{}, true
		}
		x := cl.exposure(ra.Format)
		ee := idx.exposure[endpoint]
		if !x.Exposable || ee == nil {
			return factor{}, true
		}
		var f factor
		for _, rule := range ee.byRepo[ra.ID] {
			if !rule.enabled {
				continue
			}
			if rule.vrange != "" || !rule.prereleases {
				// The format's version order decides a range and a pre-release (catalog.Versioning): Go decides the rows.
				return factor{}, false
			}
			set := setOf(resourceSet{packages: rule.packages, paths: rule.paths}, ra.namesIn(c.r))
			if rule.constrainsVersions && x.Versioning == nil {
				// A version cannot be judged without the format's versioning, so the rule refuses every version (compiledRule.evaluate).
				set.VersionInclude = "(?s)^$"
			} else {
				set.VersionInclude, set.VersionExclude = repository.Regexp(rule.versions.include), repository.Regexp(rule.versions.exclude)
			}
			f.sets = append(f.sets, set)
		}
		return f, true
	}
	return factor{}, false
}

// allowed is allowedAction for a read of a package of the repository, as alternatives of factors; ok is false where the rows of a CI
// token's triggering user are not ones they can state.
func (c rowCompiler) allowed() ([][]factor, bool) {
	st, r := c.s.st, c.r
	if st.bypass {
		return [][]factor{{}}, true
	}
	sc := c.scope()
	var alts [][]factor
	if lv, ok := leveledBy(st, Read, r, Coordinate{Part: PartArtifacts}); ok && !r.unlisted {
		// An unlisted repository's level reads no package row (unlistedReads, R-GENERIC-018).
		if lv == LevelPublic {
			return [][]factor{{}}, true
		}
		alts = append(alts, []factor{sc})
	}
	if st.metadata {
		alts = append(alts, []factor{sc})
	}
	if st.isCI {
		// A CI token's grants are its contributions' alone (R-AUTHZ-014): no role, no account of its own.
		granted, ok := c.contributed(sc)
		return append(alts, granted...), ok
	}
	if g, ok := st.idx.accountGrantOf(st.sub, r.ID); ok && g.actions.Has(Read) {
		alts = append(alts, []factor{sc})
	}
	if roleActions(st.roleIn(r.proj), r).Has(Read) {
		alts = append(alts, []factor{sc})
	}
	var grants factor
	for _, p := range st.pset {
		for _, g := range st.idx.grantsFor(r.ID, p) {
			if g.actions.Has(Read) {
				grants.sets = append(grants.sets, setOf(g.res, r))
			}
		}
	}
	if len(grants.sets) > 0 {
		alts = append(alts, []factor{grants, sc})
	}
	return alts, true
}

// contributed is ciGrantedBy for a read of a package of the repository under the token's scope: the grants of each contribution of the CI
// token as one factor, met with each alternative of its triggering user's own rows where it is bound to one (userAllows). The user is asked on
// the token's endpoint and through its Bastion, whose exposure CompileRows adds to every alternative. ok is false where that user's rows
// cannot be stated.
func (c rowCompiler) contributed(sc factor) (alts [][]factor, ok bool) {
	st := c.s.st
	for i := range st.ci.contributions {
		cb := &st.ci.contributions[i]
		granted := c.contribution(cb)
		switch {
		case !granted.always && len(granted.sets) == 0, cb.bound && cb.user == nil:
			// It gives no read here, or its user allows nothing.
		case !cb.bound:
			alts = append(alts, []factor{granted, sc})
		default:
			user := &readScope{e: c.s.e, idx: st.idx, sub: *cb.user, addressed: c.s.addressed, st: c.s.e.newEvalState(st.idx, *cb.user), read: c.s.read}
			own, ok := user.allowedRows(c.r.Name)
			if !ok {
				return nil, false
			}
			for _, a := range own {
				alts = append(alts, append(a, granted, sc))
			}
		}
	}
	return alts, true
}

// contribution is what one contribution of a CI token gives of a read of a package of the repository, before its bound: the policy grants of
// its principals (principalGrants), an account's grant on its repository (accountGrant), and its inline grants (inlineAllows).
func (c rowCompiler) contribution(cb *ciContribution) factor {
	idx, r := c.s.idx, c.r
	if !cb.admits(Read) {
		return factor{}
	}
	if _, ok := cb.accountGrant(idx, r, Read); ok {
		return factorAlways
	}
	var f factor
	for _, id := range cb.principalsFor(Read) {
		for _, g := range idx.grantsFor(r.ID, id) {
			if cb.countsPolicy(g) && g.actions.Has(Read) {
				f.sets = append(f.sets, setOf(g.res, r))
			}
		}
	}
	for _, ig := range cb.inlineFor(r) {
		if res, ok := c.s.e.inlineSet(qname.Context{}, ig, Read, r); ok {
			f.sets = append(f.sets, setOf(res, r))
		}
	}
	return f
}

// scope is the token scope (scopeAdmits, scopeAdmitsThrough) for a read of a package of the repository.
func (c rowCompiler) scope() factor {
	sc := c.s.sub.Scope
	if sc == nil || sc.Inherit {
		return factorAlways
	}
	f := factor{}
	f.sets = c.scopeSets(sc.Repositories, c.r, c.r)
	addressed := c.s.addressed
	if addressed.IsZero() || addressed == c.r.Name {
		return f
	}
	v := c.s.idx.repo(addressed)
	if v == nil || v.Class != repository.Virtual || !c.s.idx.reaches(v, c.r.Name) {
		return f
	}
	name := v.Name.String()
	var exact []scope.Grant
	for _, el := range sc.Repositories {
		if slices.Contains(el.Repositories, name) {
			exact = append(exact, el)
		}
	}
	f.sets = append(f.sets, c.scopeSets(exact, v, v.namesIn(c.r))...)
	return f
}

// scopeSets are the sets of the elements of a token scope that admit a read on the repository r, in the names of the repository names
// (scopeAdmitsIn).
func (c rowCompiler) scopeSets(elements []scope.Grant, r, names *repoInfo) []rowfilter.Set {
	e := c.s.e
	var out []rowfilter.Set
	for _, el := range elements {
		acts, bad := ParseActions(el.Actions)
		if len(bad) > 0 || !acts.Has(Read) || !e.compile.selectorsMatch(el.Repositories, instanceContext, r.repoView) {
			continue
		}
		pkgs, err := e.compile.set(dimPackage, el.Packages.Include, el.Packages.Exclude, r.Format, e.namesOf(r.Format))
		if err != nil {
			continue
		}
		paths, err := e.compile.set(dimPath, el.Paths.Include, el.Paths.Exclude, r.Format, pathFoldIn(e.o.Formats, r.Format))
		if err != nil {
			continue
		}
		out = append(out, setOf(resourceSet{packages: pkgs, paths: paths}, names))
	}
	return out
}

// setOf is a resource set of the repository r (matchesIn): the name and the path in it may have a second spelling there. The fold of
// the path dimension (res.paths.names, Q-AUTHZ-254) needs no part: it is the fold of a format whose canonical paths, its documents'
// among them, are lower case already (rowfilter.Set).
func setOf(res resourceSet, r *repoInfo) rowfilter.Set {
	return rowfilter.Set{
		NameInclude: repository.Regexp(res.packages.include), NameExclude: repository.Regexp(res.packages.exclude),
		PathInclude: repository.Regexp(res.paths.include), PathExclude: repository.Regexp(res.paths.exclude),
		Spelled: r.spell != nil,
	}
}

// finish adds the rules of the document's path and of the spelling the sets need; ok is false where the format states none.
func (c rowCompiler) finish(out rowfilter.Repo) (rowfilter.Repo, bool) {
	var paths, spelled bool
	for _, a := range out.Alts {
		for _, f := range a {
			for _, s := range f {
				paths = paths || s.PathInclude != "" || s.PathExclude != ""
				spelled = spelled || s.Spelled && (s.NameInclude != "" || s.NameExclude != "" || s.PathInclude != "" || s.PathExclude != "")
			}
		}
	}
	if paths {
		en, _ := c.s.e.o.Formats.Lookup(c.r.Format)
		if en.DocumentPath != nil && en.DocumentRewrite == nil {
			return rowfilter.Repo{}, false
		}
		out.Document = en.DocumentRewrite
	}
	if spelled {
		if out.Spelling = c.r.spellRules; out.Spelling == nil {
			return rowfilter.Repo{}, false
		}
	}
	return out, true
}
