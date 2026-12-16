package pep440

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// MaxSpecifierLength bounds a specifier set as written (Q-PYPI-22): a Requires-Python or a delivery rule's range is a few dozen bytes;
// the bound keeps a hostile metadata line from becoming thousands of clauses.
const MaxSpecifierLength = 4096

// ErrInvalidSpecifier is the error of a string that is not a PEP 440 specifier set within [MaxSpecifierLength].
var ErrInvalidSpecifier = errors.New("not a PEP 440 version specifier")

// The comparison operators of PEP 440.
const (
	OpCompatible = "~="
	OpEqual      = "=="
	OpNotEqual   = "!="
	OpLessEq     = "<="
	OpGreaterEq  = ">="
	OpLess       = "<"
	OpGreater    = ">"
	OpArbitrary  = "==="
)

// operators returns the operators in the order a clause is tried: a longer operator before its prefix.
func operators() []string {
	return []string{OpArbitrary, OpCompatible, OpEqual, OpNotEqual, OpLessEq, OpGreaterEq, OpLess, OpGreater}
}

// Specifier is one clause of a specifier set: an operator and a version, `==` and `!=` also with a trailing `.*` (a prefix match).
type Specifier struct {
	// Op is the operator, one of the Op constants.
	Op string
	// Text is the version as written in the clause, without the operator, white space and a trailing ".*".
	Text string
	// Prefix is true for a clause `==V.*` or `!=V.*`.
	Prefix bool

	v Version // the parsed Text; the zero value for OpArbitrary
}

// SpecifierSet is a comma-separated list of clauses; a version matches it when it matches every clause. The empty set matches every
// version.
type SpecifierSet []Specifier

// ParseSpecifiers reads a specifier set such as ">=3.9, !=3.9.1" or "==2.5.*". Empty clauses between commas are ignored, as the
// packaging project ignores them; an empty or blank string is the empty set. Each clause is checked as PEP 440 says: `~=` needs at
// least two release segments, `.*` follows only an epoch and release segments of `==` or `!=`, a local label stands only in `==` and
// `!=`, and `===` takes any string without white space.
func ParseSpecifiers(s string) (SpecifierSet, error) {
	if len(s) > MaxSpecifierLength {
		return nil, fmt.Errorf("%w: longer than %d bytes", ErrInvalidSpecifier, MaxSpecifierLength)
	}
	var set SpecifierSet
	for clause := range strings.SplitSeq(s, ",") {
		clause = strings.Trim(clause, space)
		if clause == "" {
			continue
		}
		sp, err := parseClause(clause)
		if err != nil {
			return nil, err
		}
		set = append(set, sp)
	}
	return set, nil
}

func parseClause(clause string) (Specifier, error) {
	bad := func(why string) (Specifier, error) {
		return Specifier{}, fmt.Errorf("%w: %q %s", ErrInvalidSpecifier, clause, why)
	}
	var sp Specifier
	for _, op := range operators() {
		if strings.HasPrefix(clause, op) {
			sp.Op = op
			break
		}
	}
	if sp.Op == "" {
		return bad("does not start with an operator")
	}
	text := strings.Trim(clause[len(sp.Op):], space)
	if text == "" || strings.ContainsAny(text, space) {
		return bad("does not name one version")
	}
	if sp.Op == OpArbitrary {
		if strings.ContainsAny(text, ";)") {
			return bad("holds a character an arbitrary equality does not take")
		}
		sp.Text = text
		return sp, nil
	}
	if t, ok := strings.CutSuffix(text, ".*"); ok {
		if sp.Op != OpEqual && sp.Op != OpNotEqual {
			return bad("has a prefix match with an operator other than == and !=")
		}
		text, sp.Prefix = t, true
	}
	v, err := Parse(text)
	if err != nil {
		return bad("names no PEP 440 version")
	}
	switch {
	case sp.Prefix && (v.preL != "" || v.hasPost || v.hasDev || v.local != nil):
		return bad("has a prefix match after more than an epoch and release segments")
	case v.local != nil && sp.Op != OpEqual && sp.Op != OpNotEqual:
		return bad("names a local version with an operator other than == and !=")
	case sp.Op == OpCompatible && len(v.release) < 2:
		return bad("is a compatible release of a single release segment")
	}
	sp.Text, sp.v = text, v
	return sp, nil
}

// String returns the set in a normal spelling: the clauses as written, joined by ",".
func (s SpecifierSet) String() string {
	parts := make([]string, len(s))
	for i, sp := range s {
		parts[i] = sp.String()
	}
	return strings.Join(parts, ",")
}

// String returns the clause: operator, version as written, ".*" for a prefix match.
func (sp Specifier) String() string {
	if sp.Prefix {
		return sp.Op + sp.Text + ".*"
	}
	return sp.Op + sp.Text
}

// Match reports whether v matches every clause of the set. Pre-releases are judged like every other version here; [SpecifierSet.Admits]
// applies PEP 440's rule that a pre-release is excluded unless a clause names one.
func (s SpecifierSet) Match(v Version) bool {
	for _, sp := range s {
		if !sp.Match(v) {
			return false
		}
	}
	return true
}

// Prereleases reports whether an inclusive clause of the set (`==`, `===`, `~=`, `>=`, `<=`) names a pre-release: such a set admits
// pre-releases (PEP 440, "Handling of pre-releases"), as the packaging project that pip and uv follow reads it. `!=`, `<` and `>` do not
// request one.
func (s SpecifierSet) Prereleases() bool {
	for _, sp := range s {
		switch sp.Op {
		case OpEqual, OpCompatible, OpGreaterEq, OpLessEq:
			if sp.v.IsPrerelease() {
				return true
			}
		case OpArbitrary:
			if v, err := Parse(sp.Text); err == nil && v.IsPrerelease() {
				return true
			}
		}
	}
	return false
}

// Admits reports whether v matches the set and is not a pre-release the set excludes: PEP 440's default for one candidate.
func (s SpecifierSet) Admits(v Version) bool {
	return s.Match(v) && (!v.IsPrerelease() || s.Prereleases())
}

// Filter returns the versions the set admits, in their order. When none is admitted only because pre-releases are excluded, it returns
// the pre-releases that match: PEP 440 accepts a pre-release when it is the only match.
func (s SpecifierSet) Filter(vs []Version) []Version {
	var admitted, pre []Version
	for _, v := range vs {
		switch {
		case !s.Match(v):
		case !v.IsPrerelease() || s.Prereleases():
			admitted = append(admitted, v)
		default:
			pre = append(pre, v)
		}
	}
	if len(admitted) == 0 {
		return pre
	}
	return admitted
}

// Match reports whether v matches the clause as PEP 440's section on its operator says.
func (sp Specifier) Match(v Version) bool {
	switch sp.Op {
	case OpArbitrary:
		return strings.EqualFold(v.String(), sp.Text)
	case OpCompatible:
		return Compare(publicOf(v), sp.v) >= 0 && prefixMatch(v, sp.v, len(sp.v.release)-1)
	case OpEqual, OpNotEqual:
		return sp.equal(v) == (sp.Op == OpEqual)
	case OpLessEq:
		return Compare(publicOf(v), sp.v) <= 0
	case OpGreaterEq:
		return Compare(publicOf(v), sp.v) >= 0
	case OpLess:
		// `<V` does not admit a pre-release of V's own release unless V is a pre-release.
		return Compare(v, sp.v) < 0 && (sp.v.IsPrerelease() || !v.IsPrerelease() || !sameBase(v, sp.v))
	case OpGreater:
		// `>V` admits neither a post-release of V's release unless V is one, nor a local version of V's release.
		if Compare(v, sp.v) <= 0 {
			return false
		}
		if !sp.v.hasPost && v.hasPost && sameBase(v, sp.v) {
			return false
		}
		return v.local == nil || !sameBase(v, sp.v)
	}
	return false
}

// equal is `==` without its negation: a prefix match on epoch and release, or the same version, the candidate's local label ignored
// when the clause names none.
func (sp Specifier) equal(v Version) bool {
	if sp.Prefix {
		return prefixMatch(v, sp.v, len(sp.v.release))
	}
	if sp.v.local == nil {
		v = publicOf(v)
	}
	return Compare(v, sp.v) == 0
}

// prefixMatch reports whether v has spec's epoch and, zero-padded, spec's first n release segments.
func prefixMatch(v, spec Version, n int) bool {
	if v.epoch != spec.epoch {
		return false
	}
	for i := range n {
		if segment(v.release, i) != segment(spec.release, i) {
			return false
		}
	}
	return true
}

func segment(release []string, i int) string {
	if i < len(release) {
		return release[i]
	}
	return "0"
}

// sameBase reports whether a and b have the same epoch and release, trailing zeros ignored.
func sameBase(a, b Version) bool {
	return a.epoch == b.epoch && prefixMatch(a, b, max(len(a.release), len(b.release)))
}

// publicOf returns v without its local label.
func publicOf(v Version) Version {
	v.local = nil
	return v
}

// Below reports whether no version from v on matches the set: a clause admits nothing from v on ("<w" with w at or below v; "<=w", "==w"
// and "===w" with w below v; "==w.*" and "~=w" when the release after their prefix is at or below v). It reads the bounds alone, so a
// pre-release from v on is outside too; the empty set is below nothing. The end of life of a runtime reads it: a Requires-Python wholly
// below the oldest release line of the data (vulnerability-scanning.md Q-VULN-378).
func (s SpecifierSet) Below(v Version) bool {
	for _, sp := range s {
		if sp.below(v) {
			return true
		}
	}
	return false
}

func (sp Specifier) below(v Version) bool {
	switch sp.Op {
	case OpLess:
		return Compare(sp.v, v) <= 0
	case OpLessEq:
		return Compare(publicOf(sp.v), v) < 0
	case OpEqual:
		if sp.Prefix {
			return afterPrefix(sp.v, len(sp.v.release), v)
		}
		return Compare(publicOf(sp.v), v) < 0
	case OpArbitrary:
		w, err := Parse(sp.Text)
		return err == nil && Compare(w, v) < 0
	case OpCompatible:
		return afterPrefix(sp.v, len(sp.v.release)-1, v)
	}
	return false
}

// afterPrefix reports whether the release after spec's first n release segments (the last of them one higher) is at or below v: then no
// version with that prefix reaches v.
func afterPrefix(spec Version, n int, v Version) bool {
	if n < 1 {
		return false
	}
	segs := make([]string, n)
	for i := range n {
		segs[i] = segment(spec.release, i)
	}
	last, err := strconv.ParseUint(segs[n-1], 10, 63)
	if err != nil {
		return false
	}
	segs[n-1] = strconv.FormatUint(last+1, 10)
	next, err := Parse(spec.epoch + "!" + strings.Join(segs, "."))
	return err == nil && Compare(next, v) <= 0
}
