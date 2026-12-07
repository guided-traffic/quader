//go:build integration

package nuget

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// Autocomplete of a local repository (R-NUGET-011) against PostgreSQL: the statements of the search
// with the field name, which reads the ID alone and ranks it exact, prefix, token prefix, substring
// (Q-NUGET-172), and the id form's versions (Q-NUGET-173). One stack for every case: the seed of
// newSearchEnv and one package pushed for the rank of a token prefix over a substring.

type completion struct {
	TotalHits *int     `json:"totalHits"`
	Data      []string `json:"data"`
}

func (e *searchEnv) autocomplete(token, query string) completion {
	e.t.Helper()
	a := e.st.Do(e.r, "GET", "/api/nuget/it/nuget-search/v3/autocomplete?"+query, token, nil)
	if a.Status != 200 {
		e.t.Fatalf("autocomplete?%s: %d %s", query, a.Status, a.Body)
	}
	var c completion
	if err := json.Unmarshal(a.Body, &c); err != nil || c.Data == nil {
		e.t.Fatalf("autocomplete?%s: %v: %s", query, err, a.Body)
	}
	return c
}

// TestR_NUGET_011_AutocompleteCompletesIDsAndListsVersions: the service index announces the
// resource; q completes by the ID alone (a package whose description names the word is no
// completion) in the order exact, prefix, token prefix, substring, ties by lower_id; the filters
// and the caller's read apply as in a search; id lists the listed, untrashed versions in their
// full form, ascending.
func TestR_NUGET_011_AutocompleteCompletesIDsAndListsVersions(t *testing.T) {
	e := newSearchEnv(t)
	body, ct := form(t, nupkg(t, pkgSpec{id: "Contoso.OnTime", version: "1.0.0", description: "Clocks"}))
	if a := e.st.Do(e.r, "PUT", "/api/nuget/it/nuget-search/v3/package", e.tokPublisher, body, "Content-Type", ct); a.Status != 201 {
		t.Fatalf("push: %d %s", a.Status, a.Body)
	}
	idx := e.st.Do(e.r, "GET", "/api/nuget/it/nuget-search/v3/index.json", e.tokAll, nil)
	if !strings.Contains(string(idx.Body), `"@id":"`) || !strings.Contains(string(idx.Body), `/nuget-search/v3/autocomplete","@type":"SearchAutocompleteService/3.5.0"`) {
		t.Errorf("the service index does not announce autocomplete: %s", idx.Body)
	}
	for _, c := range []struct {
		token, query string
		want         []string
	}{
		{e.tokAll, "q=acme.w", []string{"Acme.Widgets"}},
		// Acme.Core's description names widgets: autocomplete reads the ID alone.
		{e.tokAll, "q=widg", []string{"Widgets", "Widgets.Extra", "Acme.Widgets"}},
		{e.tokAll, "q=WIDGETS", []string{"Widgets", "Widgets.Extra", "Acme.Widgets"}},
		// A token prefix (Contoso.OnTime) before a substring (newtONsoft), ties by lower_id.
		{e.tokAll, "q=on", []string{"Contoso.OnTime", "Newtonsoft.Json", "NewtonsoftJsonSchema"}},
		{e.tokAll, "q=tonsoft", []string{"Newtonsoft.Json", "NewtonsoftJsonSchema"}},
		{e.tokAll, "q=json+schema", []string{"NewtonsoftJsonSchema"}},
		{e.tokAll, "q=acme&packageType=DotnetTool", []string{"Acme.Tool"}},
		{e.tokAll, "q=acme.p", nil},
		{e.tokAll, "q=acme.p&prerelease=true", []string{"Acme.Preview"}},
		{e.tokAll, "q=acme.hidden&prerelease=true", nil},
		{e.tokCore, "q=acme", []string{"Acme.Core"}},
		{e.tokNoWidgets, "q=widg", []string{"Widgets", "Widgets.Extra"}},
	} {
		got := e.autocomplete(c.token, c.query)
		if !slices.Equal(got.Data, c.want) && len(got.Data)+len(c.want) > 0 || got.TotalHits == nil || *got.TotalHits != len(c.want) {
			t.Errorf("%s: %v (totalHits %v), want %v", c.query, got.Data, got.TotalHits, c.want)
		}
	}
	if got := e.autocomplete(e.tokAll, "q=acme&take=1&skip=1"); !slices.Equal(got.Data, []string{"Acme.Tool"}) || *got.TotalHits != 3 {
		t.Errorf("paging: %v (totalHits %d)", got.Data, *got.TotalHits)
	}
	for _, c := range []struct {
		token, query string
		want         []string
	}{
		{e.tokAll, "id=acme.widgets&prerelease=true&semVerLevel=2.0.0", []string{"1.0.0", "1.1.0", "1.2.0+build.7", "1.3.0-rc1", "2.0.0-beta.1"}},
		{e.tokAll, "id=Acme.Widgets", []string{"1.0.0", "1.1.0"}},
		{e.tokAll, "id=acme.core&prerelease=true", []string{"2.0.0"}}, // 3.0.0 is in the trash can
		{e.tokAll, "id=acme.hidden&prerelease=true", nil},
		{e.tokAll, "id=nope.nothing", nil},
		{e.tokNoWidgets, "id=acme.widgets", nil},
	} {
		got := e.autocomplete(c.token, c.query)
		if !slices.Equal(got.Data, c.want) && len(got.Data)+len(c.want) > 0 || got.TotalHits != nil {
			t.Errorf("%s: %v, want %v", c.query, got.Data, c.want)
		}
	}
}
