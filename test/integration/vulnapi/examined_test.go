//go:build integration

package vulnapi

import (
	"encoding/csv"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_VULN_019_TheFindingsOfAnExaminationAreTheDecidersAlone: in npm-asked, a remote of mode onlyAllowed, open requests withhold the
// package asked-whole (its stored version is not delivered) and the version 2.0.0 of asked-part, whose 1.0.0 a rule allows
// (remote-curation.md R-CUR-015, Q-CUR-283). alice reads npm-asked and decides nothing: her findings list, a finding's detail, the
// summary, the export and the package views leave out the findings of what is withheld; lena, who may manage npm-asked, and rita, an
// administrator, read all three. Three findings and three version rows inserted by SQL; a few hundred milliseconds beside the stack.
func TestR_VULN_019_TheFindingsOfAnExaminationAreTheDecidersAlone(t *testing.T) {
	var lena testenv.Person
	e := newEnvWith(t, func(st *testenv.Stack) {
		st.Repository("npm-asked", "remote", "npm", `{"remote":{"url":"https://npm-asked.corp.example/","delivery":{"mode":"onlyAllowed"}}}`)
		st.DeliveryRule("npm-asked", testenv.VersionRule("asked-part", "1.0.0", "allow"))
		lena = st.User("lena")
		st.Policy("asked-managers", []string{"read", "manage"}, []string{"npm-asked"}, lena)
		alice := testenv.Person{ID: st.Text(`SELECT id::text FROM principal WHERE kind = 'user' AND name = 'alice'`), Name: "alice", Kind: "user"}
		st.Policy("asked-readers", []string{"read"}, []string{"npm-asked"}, alice)
		for _, r := range []struct{ name, version string }{{"asked-whole", ""}, {"asked-part", "2.0.0"}} {
			id := st.Text(`INSERT INTO remote_delivery_requests (id, repo_id, name, version, state, askers)
				SELECT gen_random_uuid(), id, $2, NULLIF($3, ''), 'open', 1 FROM repositories WHERE key = $1 RETURNING id::text`, "npm-asked", r.name, r.version)
			st.Exec(`INSERT INTO remote_delivery_request_askers (request_id, principal) SELECT $1::uuid, id FROM principal WHERE name = 'alice'`, id)
		}
	})
	tokLena := e.st.Token(lena, scope.Default())
	e.addVersion("npm-asked", "asked-whole", "1.0.0")
	e.addVersion("npm-asked", "asked-part", "1.0.0")
	e.addVersion("npm-asked", "asked-part", "2.0.0")
	whole := e.addFinding(finding{Repo: "npm-asked", Package: "asked-whole", Version: "1.0.0", Severity: "critical"})
	shown := e.addFinding(finding{Repo: "npm-asked", Package: "asked-part", Version: "1.0.0", Severity: "high"})
	part := e.addFinding(finding{Repo: "npm-asked", Package: "asked-part", Version: "2.0.0", Severity: "critical"})
	inAsked := q("repository", testenv.DefaultProject+"/npm-asked")

	t.Run("R-VULN-019 alice's list holds only the finding of the delivered version; lena's and rita's hold all three", func(t *testing.T) {
		e := e.at(t)
		if got := e.list(e.r, e.tokAlice, inAsked).Items; len(got) != 1 || got[0].ID != shown {
			t.Errorf("alice's list of npm-asked: %+v, want only %s", got, shown)
		}
		for who, tok := range map[string]string{"lena": tokLena, "rita": e.tokRita} {
			if n := len(e.list(e.r, tok, inAsked).Items); n != 3 {
				t.Errorf("%s's list of npm-asked holds %d findings, want 3", who, n)
			}
		}
	})
	t.Run("R-VULN-019 alice reads no detail of a withheld finding", func(t *testing.T) {
		e := e.at(t)
		for _, id := range []string{whole, part} {
			if a := e.get(e.r, "/api/v1/vulnerabilities/findings/"+id, e.tokAlice); a.Status != 404 {
				t.Errorf("alice's GET of %s: %d %.200s, want 404", id, a.Status, a.Body)
			}
			if a := e.get(e.r, "/api/v1/vulnerabilities/findings/"+id, tokLena); a.Status != 200 {
				t.Errorf("lena's GET of %s: %d %.200s", id, a.Status, a.Body)
			}
		}
	})
	t.Run("R-VULN-019 alice's summary and export count the shown finding only", func(t *testing.T) {
		e := e.at(t)
		var s struct {
			BySeverity struct{ Critical, High int64 } `json:"bySeverity"`
		}
		a := e.get(e.r, "/api/v1/vulnerabilities/summary"+inAsked, e.tokAlice)
		if a.Status != 200 || json.Unmarshal(a.Body, &s) != nil || s.BySeverity.Critical != 0 || s.BySeverity.High != 1 {
			t.Errorf("alice's summary of npm-asked: %d %s", a.Status, a.Body)
		}
		a = e.get(e.r, "/api/v1/vulnerabilities/summary"+inAsked, tokLena)
		if a.Status != 200 || json.Unmarshal(a.Body, &s) != nil || s.BySeverity.Critical != 2 || s.BySeverity.High != 1 {
			t.Errorf("lena's summary of npm-asked: %d %s", a.Status, a.Body)
		}
		a = e.get(e.r, "/api/v1/vulnerabilities/findings/export"+inAsked, e.tokAlice)
		rows, err := csv.NewReader(strings.NewReader(string(a.Body))).ReadAll()
		if a.Status != 200 || err != nil || len(rows) != 2 || !slices.Contains(rows[1], shown) {
			t.Errorf("alice's export of npm-asked: %d %s", a.Status, a.Body)
		}
	})
	t.Run("R-VULN-019 alice's package views: the package withheld whole is not found, the withheld version is not listed", func(t *testing.T) {
		e := e.at(t)
		if a := e.get(e.r, "/api/v1/packages/"+packageID("npm", "asked-whole")+"/vulnerabilities", e.tokAlice); a.Status != 404 {
			t.Errorf("alice's report of asked-whole: %d %.200s, want 404", a.Status, a.Body)
		}
		part := "/api/v1/packages/" + packageID("npm", "asked-part")
		if a := e.get(e.r, part+"/versions/2.0.0/vulnerabilities", e.tokAlice); a.Status != 404 {
			t.Errorf("alice's report of asked-part 2.0.0: %d %.200s, want 404", a.Status, a.Body)
		}
		versions := func(tok string) []string {
			var r struct {
				Versions []struct{ Version string } `json:"versions"`
			}
			a := e.get(e.r, part+"/vulnerabilities", tok)
			if a.Status != 200 || json.Unmarshal(a.Body, &r) != nil {
				t.Fatalf("the report of asked-part: %d %s", a.Status, a.Body)
			}
			var out []string
			for _, v := range r.Versions {
				out = append(out, v.Version)
			}
			slices.Sort(out)
			return out
		}
		if got := versions(e.tokAlice); !slices.Equal(got, []string{"1.0.0"}) {
			t.Errorf("alice's versions of asked-part: %v, want 1.0.0", got)
		}
		if got := versions(tokLena); !slices.Equal(got, []string{"1.0.0", "2.0.0"}) {
			t.Errorf("lena's versions of asked-part: %v", got)
		}
	})
}
