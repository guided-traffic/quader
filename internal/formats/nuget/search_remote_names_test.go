package nuget

import (
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/search"
)

// TestR_NUGET_016_TheWithheldRuleAsksAboutEveryNameAQueryCarries: the names the withheld-query
// rule hands to KeepsAway (Q-NUGET-80): a term's value without its field, a phrase word by word,
// and inside a word every run of the characters an ID may hold, with and without separators at
// its ends, so that `acme!`, `acme*`, `"acme,"` and `unknown:acme` ask about `acme`.
func TestR_NUGET_016_TheWithheldRuleAsksAboutEveryNameAQueryCarries(t *testing.T) {
	for q, want := range map[string][]string{
		"acme":                    {"acme"},
		"packageid:Acme.Payments": {"acme.payments"},
		`"Tools for ACME"`:        {"tools", "for", "acme"},
		"acme!":                   {"acme!", "acme"},
		"acme*":                   {"acme*", "acme"},
		`"acme, inc"`:             {"acme,", "acme", "inc"},
		"unknown:acme":            {"unknown:acme", "unknown", "acme"},
		"acme.":                   {"acme.", "acme"},
		"version:1.0.0":           {"1.0.0"},
	} {
		terms, _ := search.Parse(q)
		if got := withheldNames(terms); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", q, got, want)
		}
	}
}

// TestR_NUGET_016_AnIncludeListWithholdsNoQuery: a query for one ID the virtual repository's include list does not name is not withheld from
// a member's upstream: the list says what the repository delivers, and another term of the query may match a package it names (R-CUR-002).
func TestR_NUGET_016_AnIncludeListWithholdsNoQuery(t *testing.T) {
	m := memberAt(20, "remote", formats.TierRemote, 0)
	h := virtualHost(t, &mergeResolver{scope: allScope(), plan: &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{m}}}, listOf())
	withMembers(h, []formats.PlannedMember{m})
	h.SetPatterns(t, []string{"Json.*"}, nil)
	rq, err := h.NewRequest(t.Context(), http.MethodGet, "v3/search", nil)
	if err != nil {
		t.Fatal(err)
	}
	terms, _ := search.Parse("packageid:Left.Pad packageid:Json.Net")
	if away, err := keepsQuery(t.Context(), searchSource{rq: rq, ref: m.Member}, terms); err != nil || away {
		t.Errorf("the query is withheld: %v %v", away, err)
	}
}
