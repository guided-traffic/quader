//go:build integration

package vulnapi

import (
	"encoding/json"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// gradePage is one page of the packages list sorted by grade.
type gradePage struct {
	Items []struct {
		Name               string `json:"name"`
		VulnerabilityGrade *grade `json:"vulnerabilityGrade"`
	} `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

// gradeSorted reads every page of npm-local's packages in the sort asked, as token reads them, and returns the names in order.
func (e *env) gradeSorted(t *testing.T, token, sort string) []string {
	t.Helper()
	var names []string
	cursor := ""
	for range 10 {
		a := e.get(e.r, "/api/v1/packages?repository=it/npm-local&format=npm&include=vulnerabilities&limit=500&sort="+sort+cursor, token)
		var p gradePage
		if err := json.Unmarshal(a.Body, &p); err != nil || a.Status != 200 {
			t.Fatalf("sort=%s: %d %s", sort, a.Status, a.Body)
		}
		for _, it := range p.Items {
			names = append(names, it.Name)
		}
		if p.NextCursor == nil {
			return names
		}
		cursor = "&cursor=" + url.QueryEscape(*p.NextCursor)
	}
	t.Fatalf("sort=%s: more than ten pages", sort)
	return nil
}

// criticals gives a version of a package n open critical findings, as the evaluation writes them.
func (e *env) criticals(pkg string, n int) {
	e.t.Helper()
	for i := range n {
		e.addFinding(finding{Repo: "npm-local", Package: pkg, Severity: "critical", Advisory: fmt.Sprintf("GHSA-crit-%s-%04d", pkg, i)})
	}
}

// waitGraded waits until a run of vuln-grade has emptied package_grade_due.
func (e *env) waitGraded(t *testing.T, what string) {
	t.Helper()
	testenv.WaitFor(t, what, 60*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM package_grade_due`) == 0 &&
			e.st.Number(`SELECT count(*) FROM job WHERE kind = 'vuln-grade' AND state IN ('queued', 'running')`) == 0
	})
	if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'vuln-grade' AND state = 'failed'`); n != 0 {
		t.Fatalf("vuln-grade failed: %s", e.st.Text(`SELECT COALESCE(string_agg(error::text, '; '), '') FROM job WHERE kind = 'vuln-grade'`))
	}
}

// TestR_UI_094_SortingByGradeCoversTheWholeList: the list sorts by the stored grade on the server over the whole list (Q-UI-373, H-980
// closed): 1,004 packages, whose worst sits past the first 1,000 by name, come back worst first across pages; a reader narrowed to
// @team-a/* is never shown another package, though the worst of the repository is one; a package not graded yet comes last in both
// directions; and a finding the evaluation of an import writes moves its package once the import's evaluation ran, with no other wake-up.
func TestR_UI_094_SortingByGradeCoversTheWholeList(t *testing.T) {
	e := newEnv(t)
	e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, synced_at) VALUES ('osv', 'npm', 'complete', now())`)
	// 1,002 packages pkg-0000 … pkg-1001 of one version each, and two scoped ones; by name the scoped ones come first, pkg-1001 1,004th.
	e.st.Exec(`INSERT INTO packages (repo_id, name, display_name)
		SELECT r.id, n, n FROM repositories r,
		       (SELECT 'pkg-' || lpad(i::text, 4, '0') AS n FROM generate_series(0, 1001) AS i
		         UNION ALL SELECT '@team-a/app' UNION ALL SELECT '@team-b/secret') s
		 WHERE r.key = 'npm-local'`)
	// The folds the search compares a text with (Q-HA-511), as every writer of a package stores them; the names are ASCII.
	e.st.Exec(`UPDATE packages SET name_fold = lower(name), display_fold = lower(display_name) WHERE name_fold IS NULL`)
	key, _ := testenv.VersionKey(t, "npm", "1.0.0")
	e.st.Exec(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease)
		SELECT p.id, '1.0.0', '1.0.0', $1, false FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = 'npm-local'`, key)
	e.criticals("pkg-1001", 6)       // E · 6 Critical: the worst alice reads, past the first 1,000 by name
	e.criticals("@team-b/secret", 2) // D · 2 Critical: carol may not read it
	e.addFinding(finding{Repo: "npm-local", Package: "pkg-0500", Severity: "critical", Advisory: "GHSA-crit-0500"})
	e.addFinding(finding{Repo: "npm-local", Package: "@team-a/app", Severity: "high"}) // C · 1 High
	e.st.Start(t, testenv.ReplicaOptions{
		Name: "worker", Role: "worker",
		Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off"},
	})
	// The triggers appended every package; a write through the server would wake the job, the rows inserted here do not.
	e.st.Exec(`INSERT INTO job (id, kind, queue, args, dedup_key, dedup_mode, max_attempts)
		VALUES (gen_random_uuid(), 'vuln-grade', 'default', '{}', 'vuln-grade', 'coalesce', 3)`)
	e.waitGraded(t, "the first grading")
	// A package whose grade is not stored yet: its pair waits for a run nobody started.
	e.st.Exec(`INSERT INTO packages (repo_id, name, display_name) SELECT id, 'aaa-new', 'aaa-new' FROM repositories WHERE key = 'npm-local'`)
	e.st.Exec(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease)
		SELECT p.id, '1.0.0', '1.0.0', $1, false FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = 'npm-local' AND p.name = 'aaa-new'`, key)

	worst := e.gradeSorted(t, e.tokAlice, "-grade")
	if len(worst) != 1005 || worst[0] != "pkg-1001" || worst[1] != "@team-b/secret" || worst[2] != "pkg-0500" || worst[3] != "@team-a/app" {
		t.Fatalf("-grade: %d packages, first %v; want pkg-1001, @team-b/secret, pkg-0500, @team-a/app", len(worst), worst[:min(4, len(worst))])
	}
	if worst[len(worst)-1] != "aaa-new" {
		t.Errorf("-grade: the package without a stored grade is %q from the end, want last", worst[len(worst)-1])
	}
	best := e.gradeSorted(t, e.tokAlice, "grade")
	if len(best) != 1005 || best[len(best)-1] != "aaa-new" || best[len(best)-2] != "pkg-1001" {
		t.Errorf("grade: %d packages, last %v; want …, pkg-1001, aaa-new", len(best), best[max(0, len(best)-3):])
	}

	carol := e.gradeSorted(t, e.tokCarol, "-grade")
	if len(carol) != 1 || carol[0] != "@team-a/app" {
		t.Errorf("carol, who reads @team-a/* of npm-local, sorted by grade: %v", carol)
	}

	// The evaluation of an import finds 8 critical findings in pkg-0001: once the import's evaluation ran, the package leads the list.
	e.st.Exec(`DELETE FROM package_grade_due`)
	e.criticals("pkg-0001", 8)
	e.st.Exec(`INSERT INTO job (id, kind, queue, args, dedup_key, dedup_mode, max_attempts)
		VALUES (gen_random_uuid(), 'vuln-evaluate', 'default', '{}', 'vuln-evaluate', 'coalesce', 3)`)
	testenv.WaitFor(t, "the evaluation to end", 60*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'vuln-evaluate' AND state IN ('succeeded', 'failed')`) == 1
	})
	testenv.WaitFor(t, "the evaluation to wake vuln-grade", 30*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'vuln-grade'`) >= 2
	})
	e.waitGraded(t, "the grading after the import")
	if worst = e.gradeSorted(t, e.tokAlice, "-grade"); worst[0] != "pkg-0001" || worst[1] != "pkg-1001" {
		t.Errorf("after the import: first %v; want pkg-0001, pkg-1001", worst[:min(3, len(worst))])
	}
	// The project's list and the search's packages ask the same sort (Q-UI-373): one page each.
	for _, c := range []struct{ query, want string }{
		{"project=it", "pkg-0001"},
		{"q=pkg-1", "pkg-1001"},
	} {
		a := e.get(e.r, "/api/v1/packages?"+c.query+"&include=vulnerabilities&limit=1&sort=-grade", e.tokAlice)
		var p gradePage
		if err := json.Unmarshal(a.Body, &p); err != nil || a.Status != 200 || len(p.Items) == 0 || p.Items[0].Name != c.want || p.NextCursor == nil {
			t.Errorf("%s sorted by -grade: %d %s; want %s first", c.query, a.Status, a.Body, c.want)
		}
	}
}
