//go:build integration

package nuget

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_NUGET_010_ARowLevelSearchListsWhatTheDecisionPointAllows: the search of a caller whose read is narrowed by package and path
// patterns lists and counts exactly the IDs the decision point allows it to read (POST /api/v1/authz/check on each stored ID), now that
// the scan's statement applies the caller's patterns itself (NuGetSearchScan with row_readable, api-and-ui.md Q-API-489, H-335): an
// include written in upper case (the name fold), an exclude, and a path exclude on the package's document "{lower_id}/index.json".
func TestR_NUGET_010_ARowLevelSearchListsWhatTheDecisionPointAllows(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "nugetagree"})
	mixed := st.User("mixed")
	tok := st.Token(mixed, scope.Default())
	st.Repository("nuget-ag", "local", "nuget", "{}")
	st.Policy("ag-mixed", []string{"read"}, []string{"nuget-ag"}, mixed)
	for dim, list := range map[string][][2]string{
		"package": {{"include", "Acme.*"}, {"exclude", "acme.secret*"}},
		"path":    {{"exclude", "acme.internal.*/**"}},
	} {
		for _, p := range list {
			st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) SELECT id, $1, $2, $3 FROM authz_policy WHERE name = 'ag-mixed'`, dim, p[0], p[1])
		}
	}
	stored := []string{"Acme.Widgets", "Acme.Secret.Thing", "Acme.Internal.Lib", "Acme.Tools", "Other.Tool"}
	for _, id := range stored {
		insert(st, "nuget-ag", seedPackage{display: id, title: id, description: "widget " + id, versions: vs("1.0.0", "2.0.0")})
	}
	st.FoldText()
	r := st.Start(t, testenv.ReplicaOptions{Name: "web-ag"})

	checks := make([]map[string]string, len(stored))
	for i, id := range stored {
		checks[i] = map[string]string{"repository": "it/nuget-ag", "package": strings.ToLower(id), "action": "read"}
	}
	a := st.Do(r, "POST", "/api/v1/authz/check", tok, map[string]any{"checks": checks})
	if a.Status != 200 {
		t.Fatalf("check: %d %s", a.Status, a.Body)
	}
	var answer struct {
		Results []struct {
			Allowed bool `json:"allowed"`
		} `json:"results"`
	}
	if err := json.Unmarshal(a.Body, &answer); err != nil || len(answer.Results) != len(stored) {
		t.Fatalf("check: %v %s", err, a.Body)
	}
	var allowed []string
	for i, id := range stored {
		if answer.Results[i].Allowed {
			allowed = append(allowed, id)
		}
	}
	slices.SortFunc(allowed, func(x, y string) int { return strings.Compare(strings.ToLower(x), strings.ToLower(y)) })
	if want := []string{"Acme.Tools", "Acme.Widgets"}; !slices.Equal(allowed, want) {
		t.Fatalf("the decision point allows %v, the fixture means %v", allowed, want)
	}
	for _, query := range []string{"", q("acme"), q("widget"), q("packageid:acme.secret.thing")} {
		s := st.Do(r, "GET", "/api/nuget/it/nuget-ag/v3/search?"+query, tok, nil)
		if s.Status != 200 {
			t.Fatalf("search?%s: %d %s", query, s.Status, s.Body)
		}
		var got found
		if err := json.Unmarshal(s.Body, &got); err != nil {
			t.Fatal(err)
		}
		var want []string
		for _, id := range allowed {
			if query == "" || query == q("widget") || query == q("acme") {
				want = append(want, id)
			}
		}
		ids := got.ids()
		slices.SortFunc(ids, func(x, y string) int { return strings.Compare(strings.ToLower(x), strings.ToLower(y)) })
		if !slices.Equal(ids, want) || got.TotalHits != len(want) {
			t.Errorf("search?%s lists %v (%d), the decision point allows %v", query, got.ids(), got.TotalHits, want)
		}
	}
}
