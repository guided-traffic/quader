//go:build integration

package vulnfindings

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_VULN_010_AnAuditNamesTheCopiesTheCallerIsServed: npm's audit of a claimed name names the live versions copied from an upstream, one
// by one, and no version of the repository's own, through the repository and through a virtual one over it. Of a version two members hold,
// the first member the caller reads decides; a caller who reads the virtual repository and no member of it learns of none. One statement
// reads them, and a body without a claimed name runs none. The rows are inserted as a copy and a publish leave them. One replica, one
// advisory, five versions, no file; about 1 s past the stack.
func TestR_VULN_010_AnAuditNamesTheCopiesTheCallerIsServed(t *testing.T) {
	const name, other = "quader-test-audited", "quader-test-unclaimed"
	st := testenv.NewStack(t, testenv.StackOptions{Name: "vulnfind"})
	st.Repository("npm-first", "local", "npm", `{}`)
	st.Repository("npm-local", "local", "npm", `{}`)
	st.Repository("npm-all", "virtual", "npm", `{}`)
	for i, m := range []string{"npm-first", "npm-local"} {
		st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $1, m.id FROM repositories v, repositories m WHERE v.key = 'npm-all' AND m.key = $2`, i, m)
		st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, $2, 'manual', 'members' FROM repositories WHERE key = $1`, m, name)
	}
	token := func(user string, reads ...string) string {
		p := st.User(user)
		st.Policy("reads-of-"+user, []string{"read"}, reads, p)
		return st.Token(p, scope.Default())
	}
	all, second, none := token("reads-all", "npm-all", "npm-first", "npm-local"), token("reads-second", "npm-all", "npm-local"), token("reads-none", "npm-all")

	rt := testenv.NewRequestTransactions()
	e := &env{t: t, st: st}
	e.setComplete("npm", true)
	e.addAdvisory("npm", "GHSA-aaaa-aaaa-4113", "", "vulnerability", "high")
	for i, n := range []string{name, other} {
		e.addAffected("npm", "GHSA-aaaa-aaaa-4113", i, n, everyVersionRange, nil, true, nil)
	}
	e.addVersion("npm-first", name, "1.1.0")
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0", "2.0.0"} {
		e.addVersion("npm-local", name, v)
	}
	st.Exec(`UPDATE package_versions v SET arrived_by = 'copy', upstream = true, fetched = true, trashed_at = CASE WHEN v.version = '1.2.0' THEN now() END
		FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE p.id = v.package_id AND r.key = 'npm-local' AND v.version <> '2.0.0'`)
	e.rep = st.Start(t, testenv.ReplicaOptions{Name: "rep-a", Role: "web", Database: []postgres.Option{rt.Option()}})

	rt.Count(true)
	defer rt.Count(false)
	for _, c := range []struct {
		why, repo, token, pkg string
		want                  string // vulnerable_versions, "" for a name the answer does not hold
		statements            int
	}{
		{"the repository", "npm-local", all, name, "=1.0.0 || =1.1.0", 1},
		{"the virtual one, whose first member has a version of its own", "npm-all", all, name, "=1.0.0", 1},
		{"the virtual one without a read of the first member", "npm-all", second, name, "=1.0.0 || =1.1.0", 1},
		{"the virtual one without a read of any member", "npm-all", none, name, "", 1},
		{"a name nobody claims", "npm-all", all, other, "*", 0},
	} {
		a := st.Do(e.rep, http.MethodPost, "/api/npm/it/"+c.repo+"/-/npm/v1/security/advisories/bulk", c.token,
			map[string]any{c.pkg: []string{"1.0.0", "1.1.0", "1.2.0", "2.0.0"}})
		var got map[string][]struct {
			Versions string `json:"vulnerable_versions"`
		}
		if err := json.Unmarshal(a.Body, &got); err != nil || a.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", c.why, a.Status, a.Body)
		}
		var texts []string
		for _, x := range got[c.pkg] {
			texts = append(texts, x.Versions)
		}
		if want := slices.DeleteFunc([]string{c.want}, func(s string) bool { return s == "" }); !slices.Equal(texts, want) {
			t.Errorf("%s: the answer names %q, want %q", c.why, texts, want)
		}
		if notice := a.Header.Get("npm-notice"); (notice != "") != (c.want == "") {
			t.Errorf("%s: the notice is %q", c.why, notice)
		}
		if n := rt.Of(a.Header.Get("X-Request-Id")).Statements()["VulnCopiedVersions"]; n != c.statements {
			t.Errorf("%s: %d statements for the copies, want %d", c.why, n, c.statements)
		}
	}
}
