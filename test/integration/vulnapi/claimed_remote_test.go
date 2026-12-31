//go:build integration

package vulnapi

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_VULN_019_AClaimedNameOfARemoteIsInNoReadersReport: npm-mirror, a public remote, stored @acme/x, @acme/pinned and free with a
// finding each before npm-local claims @acme/* for the whole format. alice reads the remote: her list, the summary's count, the detail,
// the package's report and the picture of its badge leave the claimed names out, as the package screens do (repositories-and-proxy.md
// R-REPO-023, Q-REPO-18850); a resolved finding of a claimed package whose row is gone is left out too. vera also reads npm-pins, whose
// pin rule leaves @acme/pinned to the remote, and sees that one. lena, who manages the remote, sees all. Rows of a few bytes; a second
// beside the stack.
func TestR_VULN_019_AClaimedNameOfARemoteIsInNoReadersReport(t *testing.T) {
	var lena, vera testenv.Person
	e := newEnvWith(t, func(st *testenv.Stack) {
		st.Repository("npm-pins", "virtual", "npm", "")
		st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id) SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = 'npm-pins' AND m.key = 'npm-mirror'`)
		st.Exec(`INSERT INTO virtual_pin_rules (virtual_id, position, package_patterns) SELECT id, 0, ARRAY['@acme/pinned'] FROM repositories WHERE key = 'npm-pins'`)
		st.Exec(`INSERT INTO virtual_pin_members (virtual_id, position, member_id) SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = 'npm-pins' AND m.key = 'npm-mirror'`)
		st.Exec("UPDATE project SET visibility = 'public'")
		st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = 'npm-mirror'")
		lena, vera = st.User("lena"), st.User("vera")
		st.Policy("mirror-managers", []string{"read", "manage"}, []string{"npm-mirror"}, lena)
		st.Policy("pins-readers", []string{"read"}, []string{"npm-mirror", "npm-pins"}, vera)
	})
	tokLena, tokVera := e.st.Token(lena, scope.Default()), e.st.Token(vera, scope.Default())
	const claimed, pinned, free, gone = "@acme/x", "@acme/pinned", "free", "@acme/gone"
	ids := map[string]string{}
	for _, n := range []string{claimed, pinned, free} {
		e.addVersion("npm-mirror", n, "1.0.0")
		ids[n] = e.addFinding(finding{Repo: "npm-mirror", Package: n, Severity: "critical"})
	}
	ids[gone] = e.addFinding(finding{Repo: "npm-mirror", Package: gone, Status: "resolved"})

	inMirror := q("repository", testenv.DefaultProject+"/npm-mirror", "sort", "package")
	if got := e.list(e.r, e.tokAlice, inMirror).packages(); !slices.Equal(got, []string{pinned, claimed, free}) {
		t.Fatalf("before the claim alice's list holds %v", got)
	}
	claims := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/npm-local/claims"
	if a := e.st.Do(e.r, "PUT", claims, e.tokRita, map[string]any{"claims": []any{map[string]any{"pattern": "@acme/*", "scope": "global"}}}, "If-Match", "*"); a.Status != 200 {
		t.Fatalf("the claim: %d %s", a.Status, a.Body)
	}
	// The package screens say when the replica has the claim.
	testenv.WaitFor(t, "the claim on the replica", 30*time.Second, func() bool {
		return e.get(e.r, "/api/v1/packages/lookup?format=npm&name="+url.QueryEscape(claimed), e.tokAlice).Status == 404
	})

	callers := []struct {
		who, token string
		sees       []string
	}{
		{"a reader of the remote", e.tokAlice, []string{free}},
		{"a reader of the virtual repository that pins a name to the remote", tokVera, []string{pinned, free}},
		{"who manages the remote", tokLena, []string{pinned, claimed, free}},
	}
	for _, c := range callers {
		t.Run("R-VULN-019 "+c.who, func(t *testing.T) {
			e := e.at(t)
			if got := e.list(e.r, c.token, inMirror).packages(); !slices.Equal(got, c.sees) {
				t.Errorf("the list: %v, want %v", got, c.sees)
			}
			var s struct {
				BySeverity struct{ Critical int } `json:"bySeverity"`
			}
			a := e.get(e.r, "/api/v1/vulnerabilities/summary"+q("repository", testenv.DefaultProject+"/npm-mirror"), c.token)
			if a.Status != 200 || json.Unmarshal(a.Body, &s) != nil || s.BySeverity.Critical != len(c.sees) {
				t.Errorf("the summary: %d with %d critical findings, want %d", a.Status, s.BySeverity.Critical, len(c.sees))
			}
			for _, n := range []string{claimed, pinned, free} {
				want := 404
				if slices.Contains(c.sees, n) {
					want = 200
				}
				for _, path := range []string{"/api/v1/vulnerabilities/findings/" + ids[n], "/api/v1/packages/" + packageID("npm", n) + "/vulnerabilities"} {
					if a := e.get(e.r, path, c.token); a.Status != want {
						t.Errorf("GET %s (%s): %d, want %d", path, n, a.Status, want)
					}
				}
			}
			resolved := e.list(e.r, c.token, inMirror+"&status=resolved").packages()
			if got := slices.Contains(resolved, gone); got != (c.token == tokLena) {
				t.Errorf("the resolved finding of a removed package is listed: %v", got)
			}
		})
	}
	t.Run("R-VULN-019 the badge of a claimed version is the one of a version that is not there", func(t *testing.T) {
		e := e.at(t)
		badge := func(name string) string {
			a := e.get(e.r, "/api/v1/projects/"+testenv.DefaultProject+"/repositories/npm-mirror/badges/vulnerabilities.json?version=1.0.0&package="+url.QueryEscape(name), "")
			if a.Status != 200 {
				t.Fatalf("the badge of %s: %d %s", name, a.Status, a.Body)
			}
			return fmt.Sprint(a.JSON(t)["message"])
		}
		missing := badge("nowhere")
		if got := badge(claimed); got != missing {
			t.Errorf("the badge of %s reads %q, want %q", claimed, got, missing)
		}
		if got := badge(free); got == missing {
			t.Errorf("the badge of %s reads %q: the picture tells nothing apart", free, got)
		}
	})
}
