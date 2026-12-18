//go:build integration

package apklocal

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The source package the advisory of this test names, in Alpine's branch v3.25.
const vulnOrigin = "quader-test-apk"

// apkFindings lists the advisories of the findings of a package version in the repository, in order.
func (e *env) apkFindings(name, version string) string {
	e.t.Helper()
	return e.st.Text(`SELECT COALESCE(string_agg(f.advisory_id, ',' ORDER BY f.advisory_id), '') FROM vuln_finding f
		JOIN repositories r ON r.id = f.repo_id WHERE r.key = $1 AND f.ecosystem = 'Alpine' AND f.package_name = $2 AND f.version = $3`,
		repo, name, version)
}

// versionCheck is the evaluation and the state of the check of a version's one repository, as its report answers them.
func (e *env) versionCheck(name, version string) (evaluation, state string) {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("apk", name)+"/versions/"+version+"/vulnerabilities", e.admin, nil)
	var r struct {
		Repositories []struct {
			Evaluation string `json:"evaluation"`
			Grade      struct {
				State string `json:"state"`
			} `json:"grade"`
		} `json:"repositories"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &r) != nil || len(r.Repositories) != 1 {
		e.t.Fatalf("the version report of %s %s: %d %s", name, version, a.Status, a.Body)
	}
	return r.Repositories[0].Evaluation, r.Repositories[0].Grade.State
}

// TestR_APK_023_APackageIsMatchedByItsOriginInTheBranchOfItsPath is R-APK-023's integration criterion: a package published to
// v3.25/main/x86_64/ is evaluated at its commit against a seeded advisory of Alpine's v3.25 under "v3.25/<origin>", the fixed version is
// not, a changed advisory reaches a subpackage through its origin, and a package of the same origin in edge/main/x86_64/ is not matched
// and says why (no_release, H-4021).
//
// Integration, in process against the stack; three packages of about 575 bytes, two advisories written in SQL.
func TestR_APK_023_APackageIsMatchedByItsOriginInTheBranchOfItsPath(t *testing.T) {
	// The repository holds Alpine's own packages, so public advisories apply to every name it holds: with auto, the claim its first
	// upload takes makes a name internal (R-VULN-010).
	e := newEnvCfg(t, `{"vulnerabilities":{"matchPublicAdvisories":"always"}}`, func(st *testenv.Stack) {
		st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, kind, aliases, summary, severity, severity_source, record_sha256)
			VALUES ('Alpine', 'ALPINE-CVE-2026-9001', 'ALPINE-CVE-2026-9001', now(), 'vulnerability', '{}', 'a test advisory', 'high', 'cvss', '\x00')`)
		st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version, fixed)
			VALUES ('Alpine', 'ALPINE-CVE-2026-9001', 0, 'v3.25/` + vulnOrigin + `',
			'[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"1.0-r1"}]}]'::jsonb, '{}', false, '{1.0-r1}')`)
		st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, synced_at) VALUES ('osv', 'Alpine', 'complete', now())`)
	})
	pkg := func(name, version string) []byte {
		return apktest.Build(apktest.Spec{Name: name, Version: version, Arch: "x86_64", Origin: vulnOrigin})
	}

	// A subpackage of the origin below its fixed version, in the branch's directory.
	status(t, e.put(e.tokA, "v3.25/main/x86_64/libqta-1.0-r0.apk", pkg("libqta", "1.0-r0")), http.StatusCreated, "")
	if got := e.apkFindings("libqta", "1.0-r0"); got != "ALPINE-CVE-2026-9001" {
		t.Fatalf("the findings of libqta 1.0-r0 after its upload: %q, want ALPINE-CVE-2026-9001", got)
	}
	if ev, state := e.versionCheck("libqta", "1.0-r0"); ev != "evaluated" || state != "checked" {
		t.Errorf("the report of libqta 1.0-r0: %s %s", ev, state)
	}

	// The fixed version.
	status(t, e.put(e.tokA, "v3.25/main/x86_64/libqta-1.0-r1.apk", pkg("libqta", "1.0-r1")), http.StatusCreated, "")
	if got := e.apkFindings("libqta", "1.0-r1"); got != "" {
		t.Errorf("the fixed version has the findings %q", got)
	}

	// A new advisory of the origin reaches its subpackage through the evaluation of changed advisories, which names the stored packages
	// built from the origin.
	e.st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, kind, aliases, summary, severity, severity_source, record_sha256)
		VALUES ('Alpine', 'ALPINE-CVE-2026-9002', 'ALPINE-CVE-2026-9002', now(), 'vulnerability', '{}', 'a test advisory', 'high', 'cvss', '\x00')`)
	e.st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version, fixed)
		VALUES ('Alpine', 'ALPINE-CVE-2026-9002', 0, 'v3.25/` + vulnOrigin + `',
		'[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"1.0-r2"}]}]'::jsonb, '{}', false, '{1.0-r2}')`)
	e.st.Exec(`INSERT INTO vuln_pending_evaluation (ecosystem, advisory_id) VALUES ('Alpine', 'ALPINE-CVE-2026-9002')`)
	res, err := e.r.App.Queue().EnqueueNow(context.Background(), jobs.EnqueueSpec{Kind: vuln.KindEvaluate, DedupKey: vuln.DedupEvaluate})
	if err != nil {
		t.Fatal(err)
	}
	testenv.WaitFor(t, "the evaluation of the changed advisory", 60*time.Second, func() bool {
		j, ok, err := e.r.App.Queue().Get(context.Background(), res.Job.ID)
		return err == nil && ok && j.State == "succeeded"
	})
	if got := e.apkFindings("libqta", "1.0-r1"); got != "ALPINE-CVE-2026-9002" {
		t.Errorf("the findings of libqta 1.0-r1 after ALPINE-CVE-2026-9002: %q", got)
	}

	// The same origin in edge, which names no branch: not matched, and the report says why.
	status(t, e.put(e.tokA, "edge/main/x86_64/qta-tools-1.0-r0.apk", pkg("qta-tools", "1.0-r0")), http.StatusCreated, "")
	if got := e.apkFindings("qta-tools", "1.0-r0"); got != "" {
		t.Errorf("a package in edge has the findings %q", got)
	}
	if ev, state := e.versionCheck("qta-tools", "1.0-r0"); ev != "not_covered" || state != string(vuln.CheckNoRelease) {
		t.Errorf("the report of a package in edge: %s %s, want not_covered and %s", ev, state, vuln.CheckNoRelease)
	}
}
