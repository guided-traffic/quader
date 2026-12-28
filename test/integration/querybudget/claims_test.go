//go:build integration

package querybudget

import (
	"fmt"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-REPO-023: a write of a repository's claims removes all it removes with one statement, since the first publishes of the installation
// wait for its commit. A request that removes 2 automatic claims and one that removes 40 cost the same, whatever their number. Data: two
// repositories with 42 claims of a few bytes, one web replica, two requests; about 2 s, most of it the replica's start.
func TestR_REPO_023_RemovingClaimsCostsOneStatementWhateverTheirNumber(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "querybudget"})
	rt := testenv.NewRequestTransactions()
	ops := st.User("ops")
	st.Bind("admin", ops)
	tok := st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	counts := []int{2, 40}
	for _, n := range counts {
		repo := fmt.Sprintf("npm-%d", n)
		st.Repository(repo, "local", "npm", "{}")
		st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope)
			SELECT r.id, 'pkg-' || i, 'auto', 'members' FROM repositories r, generate_series(1, $2::int) i WHERE r.key = $1`, repo, n)
	}
	r := st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "web", Database: []postgres.Option{rt.Option()}})
	remove := func(n int) map[string]int {
		t.Helper()
		names := make([]string, n)
		for i := range names {
			names[i] = fmt.Sprintf("pkg-%d", i+1)
		}
		path := fmt.Sprintf("/api/v1/projects/it/repositories/npm-%d/claims", n)
		if a := st.Do(r, "GET", path, tok, nil); a.Status != 200 { // fills what the replica caches of the caller
			t.Fatalf("GET %s: %d %s", path, a.Status, a.Body)
		}
		rt.Count(true)
		defer rt.Count(false)
		a := st.Do(r, "PUT", path, tok, map[string]any{"claims": []any{}, "removeAuto": names}, "If-Match", "*")
		if a.Status != 200 {
			t.Fatalf("PUT %s: %d %s", path, a.Status, a.Body)
		}
		ran := rt.Of(a.Header.Get("X-Request-Id")).Statements()
		delete(ran, "SystemStateRead") // read again when the replica's copy is old, which no request decides
		return ran
	}
	few, many := describe(remove(counts[0])), describe(remove(counts[1]))
	if few != many {
		t.Errorf("removing %d claims: %s\nremoving %d claims: %s", counts[0], few, counts[1], many)
	}
	if n := st.Number(`SELECT count(*) FROM namespace_claims`); n != 0 {
		t.Errorf("%d claims are left, want none", n)
	}
}
