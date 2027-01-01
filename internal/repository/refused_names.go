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

// MayRefuse reports whether the name is one of Exact or starts with one of Prefixes, as every refused name is: a name it denies needs no
// question to the factors.
func (r RefusedNames) MayRefuse(name string) bool {
	return slices.Contains(r.Exact, name) || slices.ContainsFunc(r.Prefixes, func(p NameRange) bool { return p.Low <= name && name < p.High })
}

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

// RefusedNames states what RemoteRefused refuses of the remote's names addressed directly, except the names a pin rule of a virtual
// repository in through leaves to the remote: through that repository the caller is served them.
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
	var pinned []rowfilter.Set
	for _, v := range through {
		if v.virt == nil {
			continue
		}
		for _, w := range slices.Concat([]Repository{v}, v.virt.chainOf(remote.Name)) {
			pinned = append(pinned, pinnedTo(w, remote, spelled)...)
		}
	}
	for some := range slices.Chunk(claims, patternsPerFactor) {
		out.Factors = append(out.Factors, append([]rowfilter.Set{{NameExclude: claimRegexp(some), Spelled: spelled}}, pinned...))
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

// pinnedTo are the sets that hold for a name the virtual repository's pin rules leave to the remote: one per pattern of a rule that names
// it, without the names a more specific pattern of a rule that does not name it takes (R-REPO-023 "most specific wins"). In a remote whose
// names have two spellings the patterns are compared on the canonical name, as pinFor does; two that tie leave the name to the remote, since
// the name as typed decides and either may be typed. A pattern as written is matched against either spelling of a row, so its set also
// leaves out what outranks its long form.
func pinnedTo(v, remote Repository, spelled bool) []rowfilter.Set {
	if v.virt == nil || v.virt.pins == nil {
		return nil
	}
	ref := MemberRef(v.Name.Project, remote.Name)
	var to []ClaimPattern
	var away []rankedPattern
	for _, es := range v.virt.pins.pats.byLiteral {
		for _, e := range es {
			if slices.Contains(v.virt.pins.rules[e.val].Members, ref) {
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
