// Package rowfilter is the decision of which versions of a repository a caller may read, compiled into data that a statement of the
// database applies (api-and-ui.md R-API-029, Q-API-489): the package and path patterns of the caller's grants, of the token scope, of
// an endpoint's exposure rules and of the repository's own include and exclude lists, as regular expressions, with the rules that give
// a name its document's path and its other spelling. The decision point compiles it (authz.RowCompiler), the package view and the
// NuGet search pass it to their statements as one JSON value, and the database's functions readable_packages and row_readable
// (migration 00193) evaluate it. Evaluator is the same evaluation in Go: the tests hold the decision point, this evaluation and the database's to one answer.
// A caller's read set (formats.ReadSet) filters a document by it, and the format host makes the key the document is kept under from its
// Fingerprint.
//
// A filter of a repository is readable when one of its alternatives holds; an alternative holds when each of its factors has a set
// that holds; a set holds when the name, the document's path and the version pass each of its dimensions. An alternative without
// factors holds for every row, a repository without alternatives holds for none.
package rowfilter

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// Set is one resource set: an include and an exclude expression per dimension (repository.Regexp), "" for an empty list. The name
// dimension reads the normalized name, the path dimension "/" and the path of the package's document, the version dimension the
// version as stored. An include passes a value that matches it, an exclude refuses one that matches it. A row without a path passes the
// path dimension only when the set has no path expression (Q-AUTHZ-250). The path is compared as it is: a format whose paths the
// decision point compares in lower case (Q-AUTHZ-254) has lower-case canonical paths, so its document's path is one already, which the
// conformance kit checks (check 10).
type Set struct {
	NameInclude    string `json:"ni,omitempty"`
	NameExclude    string `json:"ne,omitempty"`
	PathInclude    string `json:"pi,omitempty"`
	PathExclude    string `json:"pe,omitempty"`
	VersionInclude string `json:"vi,omitempty"`
	VersionExclude string `json:"ve,omitempty"`
	// Spelled lets the other spelling of the name, and of the path in it, decide as well (formats/oci.md Q-OCI-279): an include
	// passes when either spelling matches, an exclude refuses when either does.
	Spelled bool `json:"sp,omitempty"`
}

// Unrestricted reports whether the set holds for every row: it has no expression.
func (s Set) Unrestricted() bool {
	return s.NameInclude == "" && s.NameExclude == "" && s.PathInclude == "" && s.PathExclude == "" && s.VersionInclude == "" &&
		s.VersionExclude == ""
}

// Repo is the filter of one repository.
type Repo struct {
	// Document gives a name its document's path, Spelling its other spelling: the first rule whose pattern matches (catalog.Rewrite).
	Document Rules `json:"d,omitempty"`
	Spelling Rules `json:"s,omitempty"`
	// Alts are the alternatives, each a list of factors, each a list of sets.
	Alts [][][]Set `json:"a"`
}

// Rules are rewrite rules; in JSON each is the pair [pattern, replacement].
type Rules []catalog.Rewrite

// MarshalJSON writes the pairs.
func (rs Rules) MarshalJSON() ([]byte, error) {
	out := make([][2]string, len(rs))
	for i, w := range rs {
		out[i] = [2]string{w.Pattern, w.Replacement}
	}
	return json.Marshal(out)
}

// UnmarshalJSON reads the pairs.
func (rs *Rules) UnmarshalJSON(b []byte) error {
	var in [][2]string
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	*rs = make(Rules, len(in))
	for i, w := range in {
		(*rs)[i] = catalog.Rewrite{Pattern: w[0], Replacement: w[1]}
	}
	return nil
}

// All is the filter that reads every row.
func All() Repo { return Repo{Alts: [][][]Set{{}}} }

// None is the filter that reads no row.
func None() Repo { return Repo{Alts: [][][]Set{}} }

// And returns the filter with the factor added to every alternative: a row must also pass one of its sets. A factor with an
// unrestricted set adds nothing; an empty factor leaves no alternative.
func (r Repo) And(factor []Set) Repo {
	for _, s := range factor {
		if s.Unrestricted() {
			return r
		}
	}
	out := r
	out.Alts = make([][][]Set, 0, len(r.Alts))
	if len(factor) == 0 {
		return out
	}
	for _, a := range r.Alts {
		out.Alts = append(out.Alts, append(append([][]Set(nil), a...), factor))
	}
	return out
}

// Filter is the filters of a request by repository ID.
type Filter map[int64]Repo

// Versioned reports whether a set of the filter has a version expression: the filter then tells one version of a package from another,
// and a statement decides it version by version (row_readable) instead of once per package (readable_packages).
func (r Repo) Versioned() bool {
	for _, a := range r.Alts {
		for _, f := range a {
			for _, s := range f {
				if s.VersionInclude != "" || s.VersionExclude != "" {
					return true
				}
			}
		}
	}
	return false
}

// Fingerprint names what the filter decides: two filters of one fingerprint are one evaluation, so they allow the same rows (architecture.md
// Q-ARCH-80570). It hashes the filter with its alternatives, the factors of each and the sets of each factor sorted and each once, since they
// are joined by "or", "and" and "or": the order the grants were met in does not show. The rules stay in their order, as the first that
// matches decides. Two wordings of one decision may have two fingerprints. It is no validator and never leaves the host: what a rendition key
// and an ETag carry is the read set's fingerprint, which the host makes of it with the installation's key (formats.ReadSet).
func (r Repo) Fingerprint() [sha256.Size]byte {
	text := "rowfilter 1\n" + rulesText(r.Document) + rulesText(r.Spelling) + sorted(r.Alts, func(a [][]Set) string {
		return sorted(a, func(f []Set) string { return sorted(f, Set.text) })
	})
	return sha256.Sum256([]byte(text))
}

// text is the set written so that no two sets share it: each expression quoted.
func (s Set) text() string {
	return fmt.Sprintf("{%q %q %q %q %q %q %t}", s.NameInclude, s.NameExclude, s.PathInclude, s.PathExclude, s.VersionInclude, s.VersionExclude, s.Spelled)
}

func rulesText(rs Rules) string {
	var b strings.Builder
	for _, w := range rs {
		fmt.Fprintf(&b, "{%q %q}", w.Pattern, w.Replacement)
	}
	return "[" + b.String() + "]"
}

// sorted writes the elements of in sorted by their text, each once.
func sorted[T any](in []T, text func(T) string) string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = text(v)
	}
	slices.Sort(out)
	return "[" + strings.Join(slices.Compact(out), "") + "]"
}

// marked is a repository's filter as the statements take it, with the member v of a versioned one.
type marked struct {
	Repo
	V bool `json:"v,omitempty"`
}

// JSON is the filter as the statements take it: an object keyed by the repository ID in decimal, a versioned filter marked with v. An
// empty filter is "{}".
func (f Filter) JSON() json.RawMessage {
	out := make(map[string]marked, len(f))
	for id, r := range f {
		if r.Alts == nil {
			r.Alts = [][][]Set{}
		}
		out[strconv.FormatInt(id, 10)] = marked{Repo: r, V: r.Versioned()}
	}
	b, err := json.Marshal(out)
	if err != nil {
		// Strings, booleans and slices of them always marshal.
		panic(err)
	}
	return b
}

// Evaluator is a filter of a repository with its expressions compiled, evaluated in Go as the database's row_readable evaluates it.
type Evaluator struct {
	document, spelling []rule
	alts               [][][]compiledSet
}

type rule struct {
	re          *regexp.Regexp
	replacement string
}

type compiledSet struct {
	nameIn, nameEx, pathIn, pathEx, versionIn, versionEx *regexp.Regexp
	spelled                                              bool
}

// Evaluator compiles the filter's expressions; an expression that does not compile matches nothing.
func (r Repo) Evaluator() *Evaluator {
	e := &Evaluator{document: rules(r.Document), spelling: rules(r.Spelling)}
	for _, a := range r.Alts {
		var alt [][]compiledSet
		for _, f := range a {
			var fac []compiledSet
			for _, s := range f {
				fac = append(fac, compiledSet{
					nameIn: compile(s.NameInclude), nameEx: compile(s.NameExclude), pathIn: compile(s.PathInclude), pathEx: compile(s.PathExclude),
					versionIn: compile(s.VersionInclude), versionEx: compile(s.VersionExclude), spelled: s.Spelled,
				})
			}
			alt = append(alt, fac)
		}
		e.alts = append(e.alts, alt)
	}
	return e
}

// Allows is [Evaluator.Allows] of a filter compiled for the one row.
func (r Repo) Allows(name, version string) bool { return r.Evaluator().Allows(name, version) }

// DocumentPath is the path of the document of a name by the filter's rules, ok false for none.
func (r Repo) DocumentPath(name string) (string, bool) { return apply(rules(r.Document), name) }

// OtherSpelling is the other spelling of a name by the filter's rules, ok false for none.
func (r Repo) OtherSpelling(name string) (string, bool) { return apply(rules(r.Spelling), name) }

// Allows evaluates the filter on a row: the name as stored (normalized) and the version as stored.
func (e *Evaluator) Allows(name, version string) bool {
	path, hasPath := apply(e.document, name)
	alt, hasAlt := apply(e.spelling, name)
	altPath, hasAltPath := "", false
	if hasAlt && hasPath {
		if rest, ok := strings.CutPrefix(path, name+"/"); ok {
			altPath, hasAltPath = alt+"/"+rest, true
		}
	}
	v := value{name: name, alt: alt, hasAlt: hasAlt, path: "/" + path, hasPath: hasPath, altPath: "/" + altPath, hasAltPath: hasAltPath, version: version}
	for _, a := range e.alts {
		if v.holds(a) {
			return true
		}
	}
	return false
}

type value struct {
	name, alt, path, altPath, version string
	hasAlt, hasPath, hasAltPath       bool
}

func (v value) holds(factors [][]compiledSet) bool {
	for _, f := range factors {
		if !slices.ContainsFunc(f, v.passes) {
			return false
		}
	}
	return true
}

func (v value) passes(s compiledSet) bool {
	if !dimension(s.nameIn, s.nameEx, v.name, v.alt, s.spelled && v.hasAlt) {
		return false
	}
	if !v.hasPath {
		if s.pathIn != nil || s.pathEx != nil {
			return false
		}
	} else if !dimension(s.pathIn, s.pathEx, v.path, v.altPath, s.spelled && v.hasAltPath) {
		return false
	}
	return v.version == "" || dimension(s.versionIn, s.versionEx, v.version, "", false)
}

// dimension is one dimension of a set: no exclude matches the value (or, with spelled, its other spelling), and the include, if any,
// matches one of them.
func dimension(include, exclude *regexp.Regexp, val, alt string, spelled bool) bool {
	if exclude != nil && (exclude.MatchString(val) || spelled && exclude.MatchString(alt)) {
		return false
	}
	return include == nil || include.MatchString(val) || spelled && include.MatchString(alt)
}

// compile compiles an expression; nil for "" (no list), one that matches nothing for one that does not compile.
func compile(expr string) *regexp.Regexp {
	if expr == "" {
		return nil
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		// A word boundary that is none: an expression that matches nothing.
		return regexp.MustCompile(`\b\B`)
	}
	return re
}

func rules(rs Rules) []rule {
	out := make([]rule, 0, len(rs))
	for _, w := range rs {
		if re, err := regexp.Compile(w.Pattern); err == nil {
			out = append(out, rule{re: re, replacement: goReplacement(w.Replacement)})
		}
	}
	return out
}

// apply applies the first rule whose pattern matches s; ok is false when none does or the result is empty.
func apply(rs []rule, s string) (string, bool) {
	for _, w := range rs {
		if w.re.MatchString(s) {
			out := w.re.ReplaceAllString(s, w.replacement)
			return out, out != ""
		}
	}
	return "", false
}

// goReplacement turns the \1 to \9 of a replacement into Go's ${1} to ${9}, and a "$" into "$$".
func goReplacement(rep string) string {
	var b strings.Builder
	for i := 0; i < len(rep); i++ {
		c := rep[i]
		switch {
		case c == '\\' && i+1 < len(rep) && rep[i+1] >= '1' && rep[i+1] <= '9':
			b.WriteString("${" + string(rep[i+1]) + "}")
			i++
		case c == '$':
			b.WriteString("$$")
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
