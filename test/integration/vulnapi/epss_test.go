//go:build integration

package vulnapi

import (
	"encoding/csv"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// epssItem is a finding of the list with the members of the exploit probability.
type epssItem struct {
	Package        string   `json:"package"`
	EPSS           *float64 `json:"epss"`
	EPSSPercentile *float64 `json:"epssPercentile"`
}

// epssPage is a findings list with the source of the scores.
type epssPage struct {
	Items      []epssItem `json:"items"`
	EPSSSource *struct {
		Name, URL, Attribution, ModelVersion, ScoreDate string
	} `json:"epssSource"`
}

func (e *env) epssList(r *testenv.Replica, query string) epssPage {
	e.t.Helper()
	a := e.get(r, "/api/v1/vulnerabilities/findings"+query, e.tokAlice)
	var p epssPage
	if a.Status != 200 || json.Unmarshal(a.Body, &p) != nil {
		e.t.Fatalf("list %q: %d %s", query, a.Status, a.Body)
	}
	return p
}

// TestR_VULN_030_AFindingCarriesTheExploitProbabilityOfItsCVEs: with the source epss on, a finding carries the highest score among the CVEs
// of its advisory's alias group (the advisory's own identifier included), the list names the source and the model, epssFrom keeps the
// findings at or above a score, sort=-epss puts a malicious finding without a CVE first, then the highest score, and a finding without
// a CVE last, sort=epss the reverse (Q-VULN-375), and the export carries the columns; a replica with the source off shows no score and
// answers 400 to the filter and the sort (Q-VULN-373). The scores are written as the sync stores them (its import is
// test/integration/vulnsync's). Four findings and three scores, about 3 s with the stack. A distribution's advisory, whose CVE stands
// in its upstream CVEs only, carries that CVE's score, is found by the CVE and shows it in its detail (Q-VULN-391): one finding more.
func TestR_VULN_030_AFindingCarriesTheExploitProbabilityOfItsCVEs(t *testing.T) {
	e := newEnv(t, "QUADER_VULNERABILITIES_SOURCES_EPSS_MODE=online")
	off := e.st.Start(t, testenv.ReplicaOptions{Name: "epss-off", Env: []string{"QUADER_API_RATE_LIMITS_ENABLED=false"}})
	e.st.Exec(`INSERT INTO vuln_epss (cve_id, epss, percentile) VALUES ('CVE-2026-0001', 94512, 99987), ('CVE-2026-0002', 43, 12345),
		('CVE-2026-0003', 1180, 78037)`)
	e.st.Exec(`INSERT INTO vuln_epss_file (model_version, score_date) VALUES ('v2025.03.14', '2026-12-14')`)
	e.addAdvisory("npm", "GHSA-epss-0001-0001", "Two CVEs.", "high", "CVE-2026-0002", "CVE-2026-0001")
	e.addFinding(finding{Repo: "npm-local", Package: "two-cves", Advisory: "GHSA-epss-0001-0001"})
	e.addFinding(finding{Repo: "npm-local", Package: "own-cve", Advisory: "CVE-2026-0003", Severity: "critical"})
	e.addFinding(finding{Repo: "npm-local", Package: "no-cve", Advisory: "GHSA-epss-0002-0002"})
	e.addFinding(finding{Repo: "npm-local", Package: "malicious", Advisory: "MAL-2026-0001", Kind: "malicious", Severity: "critical"})

	p := e.epssList(e.r, q("sort", "-epss"))
	got := []string{}
	for _, it := range p.Items {
		got = append(got, it.Package)
	}
	if !slices.Equal(got, []string{"malicious", "two-cves", "own-cve", "no-cve"}) {
		t.Fatalf("sort=-epss: %v", got)
	}
	if s := p.Items[0]; s.EPSS != nil {
		t.Errorf("a malicious finding without a CVE carries a score: %+v", s)
	}
	if s := p.Items[1]; s.EPSS == nil || *s.EPSS != 0.94512 || s.EPSSPercentile == nil || *s.EPSSPercentile != 0.99987 {
		t.Errorf("the alias group's highest score: %+v", s)
	}
	if s := p.Items[3]; s.EPSS != nil || s.EPSSPercentile != nil {
		t.Errorf("a finding without a CVE carries a score: %+v", s)
	}
	if src := p.EPSSSource; src == nil || src.Name != "EPSS by FIRST" || src.URL != "https://www.first.org/epss" ||
		!strings.Contains(src.Attribution, "FIRST") || src.ModelVersion != "v2025.03.14" || src.ScoreDate != "2026-12-14" {
		t.Errorf("epssSource: %+v", p.EPSSSource)
	}
	got = got[:0]
	for _, it := range e.epssList(e.r, q("sort", "epss")).Items {
		got = append(got, it.Package)
	}
	if !slices.Equal(got, []string{"no-cve", "own-cve", "two-cves", "malicious"}) {
		t.Errorf("sort=epss: %v", got)
	}
	if got := e.epssList(e.r, q("epssFrom", "0.01")).Items; len(got) != 2 {
		t.Errorf("epssFrom=0.01: %+v", got)
	}
	if a := e.get(e.r, "/api/v1/vulnerabilities/findings"+q("epssFrom", "1.5"), e.tokAlice); a.Status != 400 {
		t.Errorf("epssFrom=1.5: %d", a.Status)
	}

	a := e.get(e.r, "/api/v1/vulnerabilities/findings/export"+q("epssFrom", "0.5"), e.tokAlice)
	rows, err := csv.NewReader(strings.NewReader(string(a.Body))).ReadAll()
	if a.Status != 200 || err != nil || len(rows) != 2 {
		t.Fatalf("export: %d %v %v", a.Status, err, rows)
	}
	if col := slices.Index(rows[0], "epss"); col < 0 || rows[1][col] != "0.94512" || rows[1][col+1] != "0.99987" {
		t.Errorf("the export's columns: %v %v", rows[0], rows[1])
	}

	// The source off: no score, no source, and the filter and the sort refused.
	p = e.epssList(off, "")
	if len(p.Items) != 4 || p.EPSSSource != nil || slices.ContainsFunc(p.Items, func(it epssItem) bool { return it.EPSS != nil }) {
		t.Errorf("the source off: %+v", p)
	}
	for _, query := range []string{q("epssFrom", "0.1"), q("sort", "-epss")} {
		if a := e.get(off, "/api/v1/vulnerabilities/findings"+query, e.tokAlice); a.Status != 400 || !strings.Contains(string(a.Body), "vulnerabilities.sources.epss.mode") {
			t.Errorf("%s with the source off: %d %s", query, a.Status, a.Body)
		}
	}

	t.Run("an advisory's upstream CVEs", func(t *testing.T) {
		e := e.at(t)
		e.addAdvisory("npm", "RLSA-2026:0001", "Important: a security update", "high")
		e.st.Exec(`UPDATE vuln_advisory SET upstream = ARRAY['CVE-2026-0003'] WHERE ecosystem = 'npm' AND id = 'RLSA-2026:0001'`)
		id := e.addFinding(finding{Repo: "npm-local", Package: "upstream-cve", Advisory: "RLSA-2026:0001"})
		got := map[string]*float64{}
		for _, it := range e.epssList(e.r, q("advisory", "CVE-2026-0003")).Items {
			got[it.Package] = it.EPSS
		}
		if len(got) != 2 || got["own-cve"] == nil || got["upstream-cve"] == nil || *got["upstream-cve"] != 0.0118 {
			t.Errorf("advisory=CVE-2026-0003: the finding of its own record and the one that names it upstream, with its score: %v", got)
		}
		a := e.get(e.r, "/api/v1/vulnerabilities/findings/"+id, e.tokAlice)
		var d struct {
			Advisory struct {
				Aliases  []string `json:"aliases"`
				Upstream []string `json:"upstream"`
			} `json:"advisory"`
		}
		if a.Status != 200 || json.Unmarshal(a.Body, &d) != nil || !slices.Equal(d.Advisory.Upstream, []string{"CVE-2026-0003"}) || len(d.Advisory.Aliases) != 0 {
			t.Errorf("the detail: %d %s", a.Status, a.Body)
		}
	})
}
