package rowfilter

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_API_029_AFingerprintNamesWhatAFilterDecides: the order of the alternatives, of their factors and of the factors' sets does not
// show in a filter's fingerprint, nor does one met twice, since none of it changes a decision; an expression in another place, another
// rule, another order of the rules and everything against nothing do. Unit tier, filters of a few expressions, microseconds.
func TestR_API_029_AFingerprintNamesWhatAFilterDecides(t *testing.T) {
	a, b, c := Set{NameInclude: "^a$"}, Set{NameInclude: "^b$", Spelled: true}, Set{PathExclude: "^/c$"}
	first, second := catalog.Rewrite{Pattern: "^(.+)$", Replacement: `\1/x`}, catalog.Rewrite{Pattern: "^y$", Replacement: "z"}
	of := func(alts ...[][]Set) Repo { return Repo{Document: Rules{first, second}, Alts: alts} }
	base := of([][]Set{{a, b}, {c}}, [][]Set{{c}})
	for name, same := range map[string]Repo{
		"the sets":           of([][]Set{{b, a}, {c}}, [][]Set{{c}}),
		"the factors":        of([][]Set{{c}, {a, b}}, [][]Set{{c}}),
		"the alternatives":   of([][]Set{{c}}, [][]Set{{a, b}, {c}}),
		"each of them twice": of([][]Set{{a, b, a}, {c}, {c, c}}, [][]Set{{c}}, [][]Set{{c}}),
	} {
		if same.Fingerprint() != base.Fingerprint() {
			t.Errorf("%s in another order changed the fingerprint", name)
		}
	}
	seen := map[[32]byte]string{}
	for name, r := range map[string]Repo{
		"the filter":                    base,
		"an alternative less":           of([][]Set{{a, b}, {c}}),
		"two factors for one":           of([][]Set{{a}, {b}, {c}}, [][]Set{{c}}),
		"a set without its spelling":    of([][]Set{{a, {NameInclude: "^b$"}}, {c}}, [][]Set{{c}}),
		"an include for an exclude":     of([][]Set{{a, b}, {{PathInclude: "^/c$"}}}, [][]Set{{c}}),
		"text that looks like two sets": of([][]Set{{{NameInclude: `^a$" "" "" "" "" "" false}{"^b$`, Spelled: true}}, {c}}, [][]Set{{c}}),
		"the rules in another order":    {Document: Rules{second, first}, Alts: base.Alts},
		"the rules of the spelling":     {Spelling: base.Document, Alts: base.Alts},
		"everything":                    All(),
		"nothing":                       None(),
		"a factor without a set":        {Alts: [][][]Set{{{}}}},
	} {
		if other, taken := seen[r.Fingerprint()]; taken {
			t.Errorf("%s has the fingerprint of %s", name, other)
		}
		seen[r.Fingerprint()] = name
	}
	if (Repo{}).Fingerprint() != None().Fingerprint() {
		t.Error("a filter without alternatives is not the filter that reads nothing")
	}
}
