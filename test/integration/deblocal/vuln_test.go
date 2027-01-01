//go:build integration

package deblocal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/test/debstub/debgen"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The source package the advisories of these tests name, in Debian 12 (bookworm), and two binary packages built from it.
const (
	vulnSource = "quader-test-src"
	vulnLib    = "libqts1"
	vulnTools  = "qts-tools"
)

// addDebianAdvisory stores one advisory of Debian's with one entry: the key of the source package in bookworm (the OSV import's form,
// formats/debian.md Q-DEB-149), affected before fixed.
func (e *env) addDebianAdvisory(id, fixed string) {
	e.t.Helper()
	e.st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, kind, aliases, summary, severity, severity_source, record_sha256)
		VALUES ('Debian', $1, $1, now(), 'vulnerability', '{}', 'a test advisory', 'high', 'cvss', '\x00')`, id)
	e.st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version, fixed)
		VALUES ('Debian', $1, 0, $2, $3::text::jsonb, '{}', false, $4)`, id, "bookworm/"+vulnSource,
		fmt.Sprintf(`[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":%q}]}]`, fixed), []string{fixed})
}

// debFindings lists the advisories of the findings of a package version in the repository, in order.
func (e *env) debFindings(name, version string) string {
	e.t.Helper()
	return e.st.Text(`SELECT COALESCE(string_agg(f.advisory_id, ',' ORDER BY f.advisory_id), '') FROM vuln_finding f
		JOIN repositories r ON r.id = f.repo_id WHERE r.key = $1 AND f.ecosystem = 'Debian' AND f.package_name = $2 AND f.version = $3`,
		repo, name, version)
}

// versionReport is the part of a version's report these tests read.
type versionReport struct {
	Repositories []struct {
		Evaluation string `json:"evaluation"`
		Blocked    bool   `json:"blocked"`
		Grade      struct {
			Grade string `json:"grade"`
			State string `json:"state"`
		} `json:"grade"`
	} `json:"repositories"`
}

func (e *env) versionReport(name, version string) versionReport {
	e.t.Helper()
	a := e.st.Do(e.r, "GET", "/api/v1/packages/"+view.ID("deb", name)+"/versions/"+version+"/vulnerabilities", e.tokAdmin, nil)
	var r versionReport
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &r) != nil || len(r.Repositories) != 1 {
		e.t.Fatalf("the version report of %s %s: %d %s", name, version, a.Status, a.Body)
	}
	return r
}

// TestR_VULN_009_ADebianPackageIsMatchedByItsSourcePackageInTheReleaseOfItsSuite: a binary package is matched against Debian's
// advisories by its source package and source version in the release its suite names (formats/debian.md Q-DEB-26, Q-DEB-149): the
// commit of a file evaluates it, a changed advisory reaches it through its source package's name, a file published only in a suite that
// names no release is not matched and says so, and a finding blocks the download as every format's does (R-VULN-015).
//
// Integration, in process against the stack; three package files of about 1 KiB, two advisory rows written in SQL.
func TestR_VULN_009_ADebianPackageIsMatchedByItsSourcePackageInTheReleaseOfItsSuite(t *testing.T) {
	// The repository holds Debian's own packages, so it declares that public advisories apply to every name it holds: with auto, the
	// claim its first upload takes makes a name internal (R-VULN-010).
	e := newEnvOpts(t, envOpts{cfg: `{"vulnerabilities":{"matchPublicAdvisories":"always"}}`, seed: func(e *env) {
		e.addDebianAdvisory("DSA-9001-1", "1.0-2")
		e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, synced_at) VALUES ('osv', 'Debian', 'complete', now())`)
	}})
	withSource := func(s *debgen.Spec) { s.Source = vulnSource + " (1.0-1)" }

	// The commit evaluates the file: libqts1 1.0-1+b1, built from quader-test-src 1.0-1, in bookworm-security is affected by
	// DSA-9001-1 under bookworm/quader-test-src, compared by the source version.
	lib := e.mustUpload(e.tokA, vulnLib+"_1.0-1+b1_amd64.deb", build(t, vulnLib, "1.0-1+b1", withSource), 201, []string{"bookworm-security"})
	if got := e.debFindings(vulnLib, "1.0-1+b1"); got != "DSA-9001-1" {
		t.Fatalf("the findings of %s after its upload: %q, want DSA-9001-1", vulnLib, got)
	}
	if r := e.versionReport(vulnLib, "1.0-1+b1").Repositories[0]; r.Evaluation != "evaluated" || r.Grade.State != "checked" {
		t.Errorf("the report of %s: %+v", vulnLib, r)
	}

	// A file of the same source published only in "stable", an alias that names no release, is not matched and says why.
	e.mustUpload(e.tokA, vulnTools+"_1.0-1_amd64.deb", build(t, vulnTools, "1.0-1", withSource), 201, []string{"stable"})
	if got := e.debFindings(vulnTools, "1.0-1"); got != "" {
		t.Errorf("a file in no release's suite has the findings %q", got)
	}
	if r := e.versionReport(vulnTools, "1.0-1").Repositories[0]; r.Evaluation != "not_covered" || r.Grade.State != string(vuln.CheckNoRelease) {
		t.Errorf("the report of a file in no release's suite: %+v, want not_covered and %s", r, vuln.CheckNoRelease)
	}

	// A new advisory of the source package reaches the binary through the evaluation of changed advisories, which names the stored
	// packages of the source.
	e.addDebianAdvisory("DSA-9002-1", "1.0-3")
	e.st.Exec(`INSERT INTO vuln_pending_evaluation (ecosystem, advisory_id) VALUES ('Debian', 'DSA-9002-1')`)
	res, err := e.r.App.Queue().EnqueueNow(context.Background(), jobs.EnqueueSpec{Kind: vuln.KindEvaluate, DedupKey: vuln.DedupEvaluate})
	if err != nil {
		t.Fatal(err)
	}
	testenv.WaitFor(t, "the evaluation of the changed advisory", 60*time.Second, func() bool {
		j, ok, err := e.r.App.Queue().Get(context.Background(), res.Job.ID)
		return err == nil && ok && j.State == "succeeded"
	})
	if got := e.debFindings(vulnLib, "1.0-1+b1"); got != "DSA-9001-1,DSA-9002-1" {
		t.Errorf("the findings of %s after DSA-9002-1: %q", vulnLib, got)
	}
	if got := e.debFindings(vulnTools, "1.0-1"); got != "" {
		t.Errorf("the evaluation of DSA-9002-1 matched a file in no release's suite: %q", got)
	}

	// A finding a triager blocked blocks the download (R-VULN-015).
	e.st.Exec(`UPDATE vuln_finding SET status = 'blocked', revision = revision + 1 WHERE package_name = $1 AND advisory_id = 'DSA-9001-1'`, vulnLib)
	path, _ := lib["path"].(string)
	testenv.WaitFor(t, "the block of the download", 30*time.Second, func() bool {
		return e.st.Do(e.r, "GET", "/api/deb/"+project+"/"+repo+"/"+path, e.tokC, nil).Status == http.StatusForbidden
	})
	if r := e.versionReport(vulnLib, "1.0-1+b1").Repositories[0]; !r.Blocked {
		t.Errorf("the report of the blocked version: %+v", r)
	}
	// Who reads the version reads what its file holds, whether its download is served or not (formats/debian.md R-DEB-039, R-DEB-3980).
	page := "/api/v1/packages/" + view.ID("deb", vulnLib) + "/versions/1.0-1+b1"
	testenv.WaitFor(t, "the file list of the blocked version", 30*time.Second, func() bool {
		c := e.st.Do(e.r, "GET", page+"/contents", e.tokC, nil)
		return c.Status == http.StatusOK && c.JSON(t)["state"] == "available" && c.JSON(t)["files"] != nil
	})
	if s := e.st.Do(e.r, "GET", page+"/scripts", e.tokC, nil); s.Status != http.StatusOK || s.JSON(t)["state"] != "read" {
		t.Errorf("the scripts of the blocked version: %d %s", s.Status, s.Body)
	}
}

// TestR_VULN_010_AClaimChangeEvaluatesADebianPackageAgain: a claim names the binary package, Debian's advisories name its source package
// in a release, and a change of the claim evaluates the package again all the same (Q-VULN-401, Q-VULN-32400): the claim resolves the
// finding, and its removal detects it again, without waiting for an advisory to change. An advisory of the source in a release the
// package is not published in is not queued.
//
// Integration, in process against the stack; one package file of about 1 KiB, two advisory rows written in SQL.
func TestR_VULN_010_AClaimChangeEvaluatesADebianPackageAgain(t *testing.T) {
	e := newEnvOpts(t, envOpts{cfg: `{"local":{"autoClaim":false}}`, seed: func(e *env) {
		e.addDebianAdvisory("DSA-9001-1", "1.0-2")
		e.addDebianAdvisory("DSA-9003-1", "1.0-2")
		e.st.Exec(`UPDATE vuln_affected SET name = 'trixie/' || $1::text WHERE advisory_id = 'DSA-9003-1'`, vulnSource)
		e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, synced_at) VALUES ('osv', 'Debian', 'complete', now())`)
	}})
	e.mustUpload(e.tokA, vulnLib+"_1.0-1+b1_amd64.deb", build(t, vulnLib, "1.0-1+b1", func(s *debgen.Spec) { s.Source = vulnSource + " (1.0-1)" }),
		201, []string{"bookworm-security"})
	status := func(when, want string) {
		t.Helper()
		if got := e.st.Text(`SELECT COALESCE(string_agg(advisory_id || ' ' || status, ','), '') FROM vuln_finding WHERE package_name = $1`, vulnLib); got != "DSA-9001-1 "+want {
			t.Errorf("%s the findings of %s are %q, want DSA-9001-1 %s", when, vulnLib, got, want)
		}
	}
	status("before a claim", "needs_triage")
	claims := func(list ...any) {
		t.Helper()
		if a := e.st.Do(e.r, "PUT", "/api/v1/projects/"+project+"/repositories/"+repo+"/claims", e.tokAdmin,
			map[string]any{"claims": append([]any{}, list...)}, "If-Match", "*"); a.Status != http.StatusOK {
			t.Fatalf("put the claims %v: %d %s", list, a.Status, a.Body)
		}
		if got := e.st.Number(`SELECT count(*) FROM vuln_pending_evaluation WHERE advisory_id = 'DSA-9003-1'`); got != 0 {
			t.Errorf("the claims %v queued the advisory of a release the package is not in", list)
		}
		e.st.EvaluateQueued(t, e.r, "DSA-9001-1")
	}
	claims(map[string]any{"pattern": vulnLib})
	status("with the claim", "resolved")
	claims()
	status("without the claim", "needs_triage")
}

// coverage is the summary's coverage of the repository: how many are counted checked, and the reasons of those not covered with the
// names each lists.
func (e *env) coverage() (evaluated int, reasons map[string][]string) {
	e.t.Helper()
	a := e.st.Do(e.r, "GET", "/api/v1/vulnerabilities/summary?repository="+project+"/"+repo, e.tokAdmin, nil)
	var s struct {
		Coverage struct {
			Evaluated         int
			NotCoveredReasons []struct {
				State        string
				Repositories []string
			}
		}
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &s) != nil {
		e.t.Fatalf("the summary: %d %s", a.Status, a.Body)
	}
	reasons = map[string][]string{}
	for _, r := range s.Coverage.NotCoveredReasons {
		reasons[r.State] = r.Repositories
	}
	return s.Coverage.Evaluated, reasons
}

// TestR_VULN_021_ADebianRepositoryWhoseSuitesNameNoReleaseIsNotCovered: the summary counts a Debian repository whose files are listed
// only in suites that name no release of Debian (stable, an own name) as not covered by no_release and names it, as each of its versions
// says; a file published into a release's suite beside them makes it checked (R-VULN-021, Q-VULN-346, formats/debian.md Q-DEB-149).
//
// Integration, in process against the stack; two package files of about 1 KiB.
func TestR_VULN_021_ADebianRepositoryWhoseSuitesNameNoReleaseIsNotCovered(t *testing.T) {
	e := newEnvOpts(t, envOpts{cfg: `{"vulnerabilities":{"matchPublicAdvisories":"always"}}`, seed: func(e *env) {
		e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, synced_at) VALUES ('osv', 'Debian', 'complete', now())`)
	}})
	if evaluated, reasons := e.coverage(); evaluated != 1 || len(reasons) != 0 {
		t.Fatalf("the empty repository: evaluated %d, reasons %v, want it counted checked", evaluated, reasons)
	}
	e.mustUpload(e.tokA, vulnTools+"_1.0-1_amd64.deb", build(t, vulnTools, "1.0-1", nil), 201, []string{"stable", "acme-prod"})
	if evaluated, reasons := e.coverage(); evaluated != 0 || len(reasons["no_release"]) != 1 || reasons["no_release"][0] != project+"/"+repo {
		t.Fatalf("own suites only: evaluated %d, reasons %v, want no_release naming %s/%s", evaluated, reasons, project, repo)
	}
	e.mustUpload(e.tokA, vulnLib+"_1.0-1_amd64.deb", build(t, vulnLib, "1.0-1", nil), 201, []string{"bookworm"})
	if evaluated, reasons := e.coverage(); evaluated != 1 || len(reasons) != 0 {
		t.Fatalf("with a release's suite beside them: evaluated %d, reasons %v, want it checked", evaluated, reasons)
	}
}
