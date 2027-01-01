package repository

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/rowfilter"
	"github.com/guided-traffic/quader/internal/textfold"
)

// RefusedNames is what [Routing.RemoteRefused] refuses of a remote repository's stored names, as data a statement of the database applies
// (Q-REPO-18850): a listing that reads rows by the thousand cannot ask it name by name. A test holds the two to one answer. A name its
// format cannot fold is none a row has, so it is not stated here. The zero value refuses nothing.
type RefusedNames struct {
	// Factors are the factors of a row decision that hold a refused name back, Spelling the rules of its other spelling they read
	// (rowfilter.Repo).
	Factors  [][]rowfilter.Set
	Spelling rowfilter.Rules
	// Exact and Prefixes are the names and the beginnings of names every refused name is one of or starts with, so that a statement
	// finds by an index whether the remote stores any.
	Exact    []string
	Prefixes []NameRange
}

// NameRange is the names that start with a text, in byte order from Low up to and without High.
type NameRange struct{ Low, High string }

// Empty reports whether no name is refused.
func (r RefusedNames) Empty() bool { return len(r.Factors) == 0 }

// Restrict adds the factors to a row decision of the repository.
func (r RefusedNames) Restrict(f rowfilter.Repo) rowfilter.Repo {
	for _, factor := range r.Factors {
		f = f.And(factor)
	}
	if len(f.Spelling) == 0 {
		f.Spelling = r.Spelling
	}
	return f
}

// patternsPerFactor bounds the patterns of one regular expression: the database refuses one that is too large, and a format may have
// MaxClaims global claims per repository.
const patternsPerFactor = 200

// RefusedNames states what RemoteRefused refuses of the remote's names addressed directly, except the names the pin rules of a virtual
// repository in through lead to the remote: through that repository the caller is served them.
func (rt *Routing) RefusedNames(ctx context.Context, remote Repository, through []Repository) (RefusedNames, error) {
	if remote.Class != Remote || !rt.refusal() {
		return RefusedNames{}, nil
	}
	idx, err := rt.index(ctx)
	if err != nil {
		return RefusedNames{}, err
	}
	return refusedNames(rt, idx, remote, through), nil
}

// refusedNames is RefusedNames on an explicit index, with the switch on.
func refusedNames(rt *Routing, idx *claimIndex, remote Repository, through []Repository) RefusedNames {
	var out RefusedNames
	claims := idx.globals(remote.Format)
	if len(claims) == 0 {
		return out
	}
	if info, ok := rt.cat.Lookup(remote.Format); ok && remote.spell != nil && info.SpellingRewrite != nil && remote.remote != nil {
		out.Spelling = info.SpellingRewrite(remote.remote.URL)
	}
	spelled := len(out.Spelling) > 0
	lifts := liftsThrough(remote, through, spelled)
	for some := range slices.Chunk(claims, patternsPerFactor) {
		for _, lifted := range lifts {
			out.Factors = append(out.Factors, append([]rowfilter.Set{{NameExclude: claimRegexp(some), Spelled: spelled}}, lifted...))
		}
	}
	for _, c := range claims {
		literals := []string{c.literal}
		if canonical, other := remote.Spellings(c.literal); other != "" {
			literals = []string{canonical, other}
		}
		for _, l := range literals {
			if c.kind == claimExact {
				out.Exact = append(out.Exact, l)
				continue
			}
			low, high, ok := textfold.PrefixBounds(l)
			if !ok {
				high = "\U0010FFFF"
			}
			out.Prefixes = append(out.Prefixes, NameRange{Low: low, High: high})
		}
	}
	return out
}

// nestedFactors bounds the repositories of a caller's way that reach the remote through nested ones and are stated in full: each doubles the
// factors. The rule of a further one that hands the name down is left out, which shows a name more and hides none that is served.
const nestedFactors = 3

// liftsThrough are the sets that hold for a name the refusal is lifted for through one of the virtual repositories (remoteRefused), as the
// factors that all have to hold: at least one factor, empty when no rule lifts anything. A direct member's rule names the remote, and its
// sets stand in every factor. One reached through nested repositories takes two conditions, the requested repository's own rule hands the
// name down and a rule on the way names the remote, so each such repository gives one factor with the one and one with the other.
func liftsThrough(remote Repository, through []Repository, spelled bool) [][]rowfilter.Set {
	lifts := [][]rowfilter.Set{nil}
	with := func(sets []rowfilter.Set) [][]rowfilter.Set {
		out := make([][]rowfilter.Set, 0, len(lifts))
		for _, l := range lifts {
			out = append(out, slices.Concat(l, sets))
		}
		return out
	}
	nested := 0
	for _, v := range through {
		if v.virt == nil {
			continue
		}
		chain := v.virt.chainOf(remote.Name)
		handed := pinnedTo(v, remote, handedRefs(v, remote, nextOnChain(chain, remote)), spelled)
		if len(handed) == 0 {
			continue
		}
		var named []rowfilter.Set
		for _, w := range slices.Concat([]Repository{v}, chain) {
			named = append(named, pinnedTo(w, remote, []string{MemberRef(w.Name.Project, remote.Name)}, spelled)...)
		}
		switch {
		case len(named) == 0:
		case len(chain) == 0 || nested == nestedFactors:
			lifts = with(named)
		default:
			nested++
			lifts = append(with(handed), with(named)...)
		}
	}
	return lifts
}

// pinnedTo are the sets that hold for a name the virtual repository's pin rules leave to one of refs, by the remote's names: one per pattern
// of a rule that lists one, without the names a more specific pattern of a rule that lists none takes (R-REPO-023 "most specific wins"). In a remote whose
// names have two spellings the patterns are compared on the canonical name, as pinFor does; two that tie leave the name to the remote, since
// the name as typed decides and either may be typed. A pattern as written is matched against either spelling of a row, so its set also
// leaves out what outranks its long form.
func pinnedTo(v, remote Repository, refs []string, spelled bool) []rowfilter.Set {
	if v.virt == nil || v.virt.pins == nil {
		return nil
	}
	var to []ClaimPattern
	var away []rankedPattern
	for _, es := range v.virt.pins.pats.byLiteral {
		for _, e := range es {
			if slices.ContainsFunc(v.virt.pins.rules[e.val].Members, func(m string) bool { return slices.Contains(refs, m) }) {
				to = append(to, e.pat)
			} else {
				away = append(away, remote.ranked(e.pat)...)
			}
		}
	}
	slices.SortFunc(to, comparePatterns)
	slices.SortFunc(away, compareRanked)
	var out []rowfilter.Set
	for _, p := range to {
		forms := remote.ranked(p)
		for i, form := range forms {
			var above []ClaimPattern
			for _, a := range away {
				if slices.ContainsFunc(forms[i:], func(f rankedPattern) bool { return a.rank > f.rank && a.Overlaps(f.ClaimPattern) }) {
					above = append(above, a.ClaimPattern)
				}
			}
			out = append(out, rowfilter.Set{NameInclude: claimRegexp([]ClaimPattern{form.ClaimPattern}), NameExclude: claimRegexp(above), Spelled: spelled})
		}
	}
	return out
}

// rankedPattern is a pattern with its rank on the canonical name of what it matches.
type rankedPattern struct {
	ClaimPattern
	rank int
}

// ranked is the pattern as it covers canonical names of the repository: as written first and, where names have two spellings and it can match a
// short one, with what the canonical name has more. A short name has one segment, so the second form never crosses a `/`.
func (r Repository) ranked(p ClaimPattern) []rankedPattern {
	out := []rankedPattern{{p, p.rank()}}
	probe, ok := r.spelled("a")
	if !ok || probe.typedExtra == 0 || strings.Contains(p.literal, "/") {
		return out
	}
	long := ClaimPattern{literal: probe.second[:probe.typedExtra] + p.literal, kind: p.kind}
	rank := long.rank()
	if long.kind == claimGlobstar {
		long.kind = claimStar
	}
	return append(out, rankedPattern{long, rank})
}

func compareRanked(a, b rankedPattern) int {
	return cmp.Or(comparePatterns(a.ClaimPattern, b.ClaimPattern), cmp.Compare(a.rank, b.rank))
}

// globals are the patterns of the format's global claims, each once, sorted.
func (x *claimIndex) globals(format string) []ClaimPattern {
	t := x.byFormat[format]
	if t == nil {
		return nil
	}
	var out []ClaimPattern
	for _, es := range t.byLiteral {
		for _, e := range es {
			if e.val.scope == ScopeGlobal && (x.gone == nil || !x.gone(e.val.repoID)) {
				out = append(out, e.pat)
			}
		}
	}
	slices.SortFunc(out, comparePatterns)
	return slices.Compact(out)
}

// comparePatterns orders patterns by their literal and form, so that an expression reads the same on every request and the database keeps it
// compiled.
func comparePatterns(a, b ClaimPattern) int {
	return cmp.Or(cmp.Compare(a.literal, b.literal), cmp.Compare(a.kind, b.kind))
}

// claimRegexp is one expression that matches what any of the patterns matches ([Regexp]), "" for none.
func claimRegexp(ps []ClaimPattern) string {
	out := make([]*Pattern, 0, len(ps))
	for _, p := range ps {
		if c, err := CompilePattern(SubjectName, p.String()); err == nil { // it parsed as one before
			out = append(out, c)
		}
	}
	return Regexp(out)
}
