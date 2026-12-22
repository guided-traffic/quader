//go:build integration

package packages

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// TestR_API_029_TheFilterNameKeepsThePackagesOfTheNamesInTheRepositoriesAsked: the read a version's page makes for the links of its
// dependencies (R-UI-221): the names of one format, in the repositories that hold the version. A name the repositories asked do not
// hold is not listed though another repository holds it; a name of a repository the caller may not read is not listed; a text that is
// no package name stands for nothing. The filter needs exactly one format and names at most 100 packages. Integration, area packages,
// the common seed of eight npm publishes of a few hundred bytes; about a second.
func TestR_API_029_TheFilterNameKeepsThePackagesOfTheNamesInTheRepositoriesAsked(t *testing.T) {
	e := newEnv(t)
	e.seed()
	asked := "&name=left-pad&name=@team-b/core&name=@team-a/ui&name=Not%20A%20Name"
	for _, c := range []struct {
		who, token, repository string
		want                   []string
	}{
		// npm-local holds left-pad and @team-a/ui; @team-b/core lies in npm-team only.
		{"erin", e.tokE, "it/npm-local", []string{"@team-a/ui", "left-pad"}},
		{"erin", e.tokE, "it/npm-team", []string{"@team-a/ui", "@team-b/core"}},
		// bob reads npm-local only: npm-team's packages are no answer for him.
		{"bob", e.tokB, "it/npm-team", nil},
	} {
		got := names(e.all(c.token, "/api/v1/packages?format=npm&repository="+c.repository+asked))
		if !slices.Equal(got, c.want) {
			t.Errorf("%s in %s: %v, want %v", c.who, c.repository, got, c.want)
		}
	}
	if got := names(e.all(e.tokE, "/api/v1/packages?format=npm&repository=it/npm-local&name=Not%20A%20Name")); len(got) != 0 {
		t.Errorf("a name that is no package name lists %v", got)
	}
	tooMany := "/api/v1/packages?format=npm" + strings.Repeat("&name=a", 101)
	for _, bad := range []string{"/api/v1/packages?name=left-pad", "/api/v1/packages?format=npm&format=nuget&name=left-pad", tooMany} {
		if a := e.get(e.tokE, bad); a.Status != http.StatusUnprocessableEntity {
			t.Errorf("GET %.80s: %d, want 422", bad, a.Status)
		}
	}
}
