//go:build integration

package querybudget

import (
	"fmt"
	"strings"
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

// R-REPO-023: a save of claims costs the same number of statements whatever it adds and reserves, and resolves a reference of an owner once.
// A save that adds 2 claims reserved for two owners and one that adds 40 for the same two cost the same; so do the saves that then change
// an owner of each reservation, and those that take the reservations away. A save that names an older version of the claims or a pattern
// that is none is refused before it takes a lock. Data: two repositories with 42 claims of a few bytes, one web replica, eight saves; about
// 2 s, most of it the replica's start.
func TestR_REPO_023_AddingAndReservingClaimsCostsTheSameWhateverTheirNumber(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "querybudget"})
	rt := testenv.NewRequestTransactions()
	ops := st.User("ops")
	st.User("ann")
	st.User("ben")
	st.User("cleo")
	st.Bind("admin", ops)
	tok := st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	counts := []int{2, 40}
	for _, n := range counts {
		st.Repository(fmt.Sprintf("npm-%d", n), "local", "npm", `{"local":{"packageOwnership":"enforce"}}`)
	}
	r := st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "web", Database: []postgres.Option{rt.Option()}})
	save := func(n int, owners ...string) map[string]int {
		t.Helper()
		claims := make([]any, n)
		for i := range claims {
			c := map[string]any{"pattern": fmt.Sprintf("@team%d/*", i)}
			if len(owners) > 0 {
				c["reservation"] = map[string]any{"owners": owners}
			}
			claims[i] = c
		}
		path := fmt.Sprintf("/api/v1/projects/it/repositories/npm-%d/claims", n)
		if a := st.Do(r, "GET", path, tok, nil); a.Status != 200 { // fills what the replica caches of the caller
			t.Fatalf("GET %s: %d %s", path, a.Status, a.Body)
		}
		rt.Count(true)
		defer rt.Count(false)
		a := st.Do(r, "PUT", path, tok, map[string]any{"claims": claims}, "If-Match", "*")
		if a.Status != 200 {
			t.Fatalf("PUT %s: %d %s", path, a.Status, a.Body)
		}
		ran := rt.Of(a.Header.Get("X-Request-Id")).Statements()
		delete(ran, "SystemStateRead") // read again when the replica's copy is old, which no request decides
		return ran
	}
	for _, step := range []struct {
		what   string
		owners []string
		stored int64 // the owners of a reservation after the step
	}{
		{"adding reserved claims", []string{"user:ann", "user:ben"}, 2},
		{"changing an owner of each reservation", []string{"user:ann", "user:cleo"}, 2},
		{"taking the reservations away", nil, 0},
	} {
		few, many := describe(save(counts[0], step.owners...)), describe(save(counts[1], step.owners...))
		if few != many {
			t.Errorf("%s, %d claims: %s\n%s, %d claims: %s", step.what, counts[0], few, step.what, counts[1], many)
		}
		if got, want := st.Number(`SELECT count(*) FROM namespace_claim_owners`), step.stored*int64(counts[0]+counts[1]); got != want {
			t.Errorf("%s: %d owners are stored, want %d", step.what, got, want)
		}
		if got, want := st.Number(`SELECT count(*) FROM namespace_claims WHERE reserved`), int64(counts[0]+counts[1]); (got == want) != (step.stored > 0) {
			t.Errorf("%s: %d claims are reserved", step.what, got)
		}
	}

	rt.Count(true)
	defer rt.Count(false)
	for _, refused := range []struct {
		pattern, match string
		status         int
	}{{"@team/*", `"1"`, 412}, {"a*b", "*", 422}} {
		body := map[string]any{"claims": []any{map[string]any{"pattern": refused.pattern}}}
		a := st.Do(r, "PUT", "/api/v1/projects/it/repositories/npm-2/claims", tok, body, "If-Match", refused.match)
		if a.Status != refused.status {
			t.Errorf("a save of %s with If-Match %s: %d %s, want %d", refused.pattern, refused.match, a.Status, a.Body, refused.status)
		}
		ran := rt.Of(a.Header.Get("X-Request-Id")).Statements()
		if ran["GetRepositoryByName"] == 0 || ran["LockRepositoryForClaims"] != 0 || strings.Contains(describe(ran), "pg_advisory") {
			t.Errorf("the refusal %d ran %s, want the plain read and no lock", refused.status, describe(ran))
		}
	}
}
