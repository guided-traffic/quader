//go:build integration

package search

import (
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_023_ThePackageScreensLeaveOutAClaimedNameOfARemote: web/mirror stored three packages before web/own claimed @acme/* for the
// whole format. Of the claimed ones the package list, the lookup, the package's page and the suggestions show a reader of the remote
// nothing (Q-REPO-18850), one who reads it only in part included; the reader of the virtual repository whose pin rule names the remote for
// a name sees that package, which the repository serves; who manages the remote sees all three, to delete them. Integration, area search,
// three package rows without a file; about 5 s, the start of its stack included.
func TestR_REPO_023_ThePackageScreensLeaveOutAClaimedNameOfARemote(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "searchclaims"})
	f := &fixture{t: t, st: st}
	st.RepositoryIn("web", "own", "local", "npm", `{}`)
	st.RepositoryIn("web", "mirror", "remote", "npm", `{"remote":{"url":"https://mirror.corp.example/"}}`)
	st.RepositoryIn("web", "all", "virtual", "npm", `{}`)
	for i, m := range []string{"own", "mirror"} {
		st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id) SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = 'all' AND m.key = $1`, m, i)
	}
	st.Exec(`INSERT INTO virtual_pin_rules (virtual_id, position, package_patterns) SELECT id, 0, ARRAY['@acme/walrus-pinned'] FROM repositories WHERE key = 'all'`)
	st.Exec(`INSERT INTO virtual_pin_members (virtual_id, position, member_id) SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = 'all' AND m.key = 'mirror'`)
	st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, '@acme/*', 'manual', 'global' FROM repositories WHERE key = 'own'`)
	const claimed, pinned, free = "@acme/walrus", "@acme/walrus-pinned", "walrus-free"
	for _, n := range []string{claimed, pinned, free} {
		f.pkg("web/mirror", n)
	}

	reader, partly, through, manager := st.User("reader"), st.User("partly"), st.User("through"), st.User("manager")
	st.Policy("mirror-read", []string{"read"}, []string{"web/mirror"}, reader, through)
	st.Policy("all-read", []string{"read"}, []string{"web/all"}, through)
	st.Policy("mirror-manage", []string{"read", "manage"}, []string{"web/mirror"}, manager)
	f.narrowed("partly-acme", "mirror", partly, "@acme/*")
	f.r = st.Start(t, testenv.ReplicaOptions{Name: "web1"})

	callers := []struct {
		who  testenv.Person
		name string
		want []string
	}{
		{manager, "who manages the remote", []string{claimed, pinned, free}},
		{reader, "a reader of the remote", []string{free}},
		{partly, "a reader of a part of the remote", nil},
		{through, "a reader of the virtual repository that pins a name to the remote", []string{pinned, free}},
	}
	for _, c := range callers {
		t.Run("R-REPO-023 "+c.name, func(t *testing.T) {
			f := f.at(t)
			token := f.st.Token(c.who, scope.Default())
			var listed []string
			for _, i := range f.st.Do(f.r, "GET", "/api/v1/packages?format=npm&sort=name", token, nil).JSON(t)["items"].([]any) {
				listed = append(listed, i.(map[string]any)["name"].(string))
			}
			if !slices.Equal(listed, c.want) {
				t.Errorf("the package list: %v, want %v", listed, c.want)
			}
			for _, n := range []string{claimed, pinned, free} {
				want := 404
				if slices.Contains(c.want, n) {
					want = 200
				}
				for _, path := range []string{"/api/v1/packages/lookup?format=npm&name=" + url.QueryEscape(n), "/api/v1/packages/" + view.ID("npm", n) + "/versions"} {
					if a := f.st.Do(f.r, "GET", path, token, nil); a.Status != want {
						t.Errorf("GET %s (%s): %d, want %d", path, n, a.Status, want)
					}
				}
			}
			suggested := f.suggest(token, "walrus", "&kind=package").pkgs()
			for i := range suggested {
				suggested[i] = suggested[i][:len(suggested[i])-len("@web/mirror")]
			}
			slices.Sort(suggested)
			if !slices.Equal(suggested, c.want) {
				t.Errorf("the suggestions: %v, want %v", suggested, c.want)
			}
		})
	}
}
