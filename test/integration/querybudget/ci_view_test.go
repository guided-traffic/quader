//go:build integration

package querybudget

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-CI-036, Q-CI-75: a page of the CI view costs a constant number of statements, whatever the number of mappings, policies
// and repositories: the issuers, the mappings with their bindings and the newest exchanges are one statement each, and the
// grants come from the grant index. Measured on 3 mappings over 3 repositories, then on 21 over 12, each page asked on one
// web replica (4 statements each on 2026-12-04); payloads of a few kilobytes, about 8 s, most of it the 21 mappings' saves.
func TestR_CI_036_APageOfTheCIViewCostsAConstantNumberOfStatements(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "querybudget"})
	rt := testenv.NewRequestTransactions()
	ops := st.User("ops")
	st.Bind("admin", ops)
	tok := st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	r := st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "web", Database: []postgres.Option{rt.Option()}})
	do := func(method, path string, body any, want int) testenv.Answer {
		t.Helper()
		a := st.Do(r, method, path, tok, body)
		if a.Status != want {
			t.Fatalf("%s %s: %d %s", method, path, a.Status, a.Body)
		}
		return a
	}
	do("POST", "/api/v1/ci/issuers", map[string]any{"name": "gitlab-main", "kind": "gitlab", "issuer": "https://gitlab-main.example.com", "validate": false}, 201)
	repos := 0
	addMappings := func(from, to int) {
		for i := from; i < to; i++ {
			repo := fmt.Sprintf("npm-%02d", i)
			st.Repository(repo, "local", "npm", "{}")
			repos++
			st.Policy("ci-read-"+repo, nil, []string{repo})
			for j, ref := range []string{"main", "release"} {
				if i < 3 && j > 0 {
					continue // the small installation: three mappings
				}
				do("POST", "/api/v1/ci/issuers/gitlab-main/mappings", map[string]any{
					"name": fmt.Sprintf("m-%02d-%s", i, ref), "priority": 10 + 2*i + j,
					"match": map[string]any{"all": []any{
						map[string]any{"claim": "project_id", "equals": strconv.Itoa(4000 + i)}, map[string]any{"claim": "ref", "equals": ref},
					}},
					"grants": map[string]any{
						"policies": []string{"ci-read-" + repo},
						"inline":   []any{map[string]any{"repositories": []string{"it/" + repo}, "packages": map[string]any{"include": []string{"*"}}, "actions": []string{"read"}}},
					},
				}, 201)
			}
			st.Exec(`INSERT INTO ci_token_issuances (token_id, issuer_id, mapping_ids, mapping_names, repository_id, repository_path, job_id, claims,
			                                        grants, granted_scope, issued_at, expires_at)
			         SELECT gen_random_uuid(), i.id, '{}', '{}', $1, $2, '9', '{}'::jsonb, '{}'::jsonb, 'read', now(), now() + interval '1 hour'
			           FROM ci_issuers i WHERE i.name = 'gitlab-main'`, strconv.Itoa(4000+i), "acme/"+repo)
		}
	}
	statements := func(path string) int {
		t.Helper()
		do("GET", path, nil, 200) // the first answer fills what the replica caches
		rt.Count(true)
		defer rt.Count(false)
		a := do("GET", path, nil, 200)
		n := 0
		for _, k := range rt.Of(a.Header.Get("X-Request-Id")).Statements() {
			n += k
		}
		return n
	}
	pages := []string{"/api/v1/ci/view/pipelines?limit=5", "/api/v1/ci/view/repositories?limit=5", "/api/v1/ci/view/pipelines?limit=5&writes=true&q=npm"}
	addMappings(0, 3)
	small := make([]int, len(pages))
	for i, p := range pages {
		small[i] = statements(p)
	}
	addMappings(3, 12)
	for i, p := range pages {
		large := statements(p)
		t.Logf("MEASURE %s: %d statements with 3 mappings, %d with 21 over %d repositories", p, small[i], large, repos)
		if large != small[i] {
			t.Errorf("%s costs %d statements with 3 mappings and %d with 21: not constant", p, small[i], large)
		}
		if large > 8 {
			t.Errorf("%s costs %d statements, more than the 8 of the issuers, the mappings, their policies, groups and suspension, the exchanges and the request's own", p, large)
		}
	}
}
