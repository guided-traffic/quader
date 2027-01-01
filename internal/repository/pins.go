package repository

import (
	"log/slog"
	"slices"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
)

type patEntry[T any] struct {
	pat ClaimPattern
	val T
}

// patSet finds the claim or pin-rule patterns that match a name without testing every pattern (R-REPO-023): a pattern that matches has
// a literal part that is a prefix of the name, so the set asks for the name's prefix once per length its literals have. An entry holds
// its literal once, however long it is. A set is immutable once built.
type patSet[T any] struct {
	byLiteral map[string][]patEntry[T]
	// lengths are the lengths of the literals, ascending, each once.
	lengths []int
}

func (s *patSet[T]) add(pat ClaimPattern, v T) {
	if s.byLiteral == nil {
		s.byLiteral = map[string][]patEntry[T]{}
	}
	s.byLiteral[pat.literal] = append(s.byLiteral[pat.literal], patEntry[T]{pat: pat, val: v})
	if i, held := slices.BinarySearch(s.lengths, len(pat.literal)); !held {
		s.lengths = slices.Insert(s.lengths, i, len(pat.literal))
	}
}

// matches returns the entries whose pattern matches name, those of a shorter literal first.
func (s *patSet[T]) matches(name string) []patEntry[T] {
	var out []patEntry[T]
	for _, n := range s.lengths {
		if n > len(name) {
			break
		}
		for _, e := range s.byLiteral[name[:n]] {
			if e.pat.Match(name) {
				out = append(out, e)
			}
		}
	}
	return out
}

// at returns the entries whose literal is exactly lit.
func (s *patSet[T]) at(lit string) []patEntry[T] { return s.byLiteral[lit] }

// any reports whether an entry satisfies ok.
func (s *patSet[T]) any(ok func(T) bool) bool {
	for _, es := range s.byLiteral {
		if slices.ContainsFunc(es, func(e patEntry[T]) bool { return ok(e.val) }) {
			return true
		}
	}
	return false
}

// pinIndex is the pin rules of one virtual repository, ready to select the rule
// of a name (R-REPO-023).
type pinIndex struct {
	rules []PinRule
	// pats holds the index of the rule that lists each pattern.
	pats patSet[int]
}

// newPinIndex compiles the patterns of the rules, folded with the name rule of
// the format. A pattern that does not parse cannot have been stored by this
// package; the rule then selects nothing it names, which leaves the names to the
// claims, and the error is logged.
func newPinIndex(cat *catalog.Registry, format string, rules []PinRule, log *slog.Logger, key string) *pinIndex {
	p := &pinIndex{rules: rules}
	for i, r := range rules {
		for _, raw := range r.Packages {
			pat, err := parseFolded(cat, format, raw)
			if err != nil {
				log.Error("repository: a stored pin-rule pattern does not parse", "virtual", key, "pattern", raw, "error", err)
				continue
			}
			p.pats.add(pat, i)
		}
	}
	return p
}

// pinMatch is the rule a name selects.
type pinMatch struct {
	rule    PinRule
	pattern ClaimPattern
}

// best returns the rule whose pattern is the most specific match for name. Two
// rules never share a pattern (validation refuses it); if a stored pair did, the
// earlier rule wins.
func (p *pinIndex) best(name string) (pinMatch, bool) {
	if p == nil || name == "" {
		return pinMatch{}, false
	}
	var best patEntry[int]
	found := false
	for _, e := range p.pats.matches(name) {
		if !found || e.pat.moreSpecific(best.pat) || (e.pat.sameRank(best.pat) && e.val < best.val) {
			best, found = e, true
		}
	}
	if !found {
		return pinMatch{}, false
	}
	return pinMatch{rule: p.rules[best.val], pattern: best.pat}, true
}

// names reports whether the rule lists the member.
func (m pinMatch) names(memberKey string) bool { return slices.Contains(m.rule.Members, memberKey) }

// handsTo reports whether the rule, of the virtual repository v, lists the member or the repository v reaches it through (nextOnChain).
func (m pinMatch) handsTo(v, member Repository, next qname.Repo) bool {
	return slices.ContainsFunc(handedRefs(v, member, next), m.names)
}

// handedRefs are the references of which a pin rule of v lists one where it leaves a name to the member reached through next.
func handedRefs(v, member Repository, next qname.Repo) []string {
	return []string{MemberRef(v.Name.Project, next), MemberRef(v.Name.Project, member.Name)}
}
