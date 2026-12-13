//go:build integration

package vulnfindings

import (
	"net/http"
	"testing"
)

// TestR_VULN_011_ACopyIsJudgedByTheTargetsPolicy: a version published into npm-local, whose own name is internal there and so matched by no
// public advisory, is copied into npm-vendor, which matches public advisories always; the copy is evaluated in the target as a publish
// there is (R-STOR-119), so the malicious advisory's finding stands in npm-vendor and its download is refused, while the source still
// serves it. One replica, one tarball of a few hundred bytes, about 1 s past the stack.
func TestR_VULN_011_ACopyIsJudgedByTheTargetsPolicy(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	e.addAdvisory("npm", "MAL-2026-0369", "", "malicious", "critical")
	e.addAffected("npm", "MAL-2026-0369", 0, "quader-test-copied", everyVersionRange, nil, true, nil)
	e.publish("npm-local", "quader-test-copied", "1.0.0")
	if n := e.findings("npm-local", "quader-test-copied", "1.0.0", ""); n != 0 {
		t.Fatalf("%d findings in the source, whose name is internal there", n)
	}

	a := e.st.Do(e.rep, http.MethodPost, "/api/v1/projects/it/repositories/npm-local/packages/quader-test-copied/versions/1.0.0/copy", e.adm,
		map[string]any{"target": "it/npm-vendor"})
	if a.Status != http.StatusOK {
		t.Fatalf("the copy: %d %s", a.Status, a.Body)
	}
	if n := e.findings("npm-vendor", "quader-test-copied", "1.0.0", "MAL-2026-0369"); n != 1 {
		t.Fatalf("%d findings of the malicious advisory in the target after the copy, want 1", n)
	}
	download := func(repo string) int {
		return e.st.Do(e.rep, http.MethodGet, "/api/npm/it/"+repo+"/quader-test-copied/-/quader-test-copied-1.0.0.tgz", e.adm, nil).Status
	}
	if got := download("npm-vendor"); got != http.StatusForbidden {
		t.Errorf("the target's download answers %d, want 403", got)
	}
	if got := download("npm-local"); got != http.StatusOK {
		t.Errorf("the source's download answers %d, want 200", got)
	}
}
