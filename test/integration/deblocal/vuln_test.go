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
}
