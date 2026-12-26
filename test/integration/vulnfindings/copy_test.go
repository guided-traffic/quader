//go:build integration

package vulnfindings

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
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

// TestR_VULN_010_ACopyOfAFetchedVersionKeepsItsPublicFindings: npm-local claims names by itself, and a version a remote fetched that is
// copied into it claims none, so the version is matched against the public advisories there as it is in the remote (R-REPO-023). The
// source is npm-noclaim with a published version whose rows are set to what a copy out of a remote leaves, since no upstream runs here;
// the area npm copies out of a remote. One replica, one tarball of a few hundred bytes, about 1 s past the stack.
func TestR_VULN_010_ACopyOfAFetchedVersionKeepsItsPublicFindings(t *testing.T) {
	e := newEnv(t)
	const name = "quader-test-fetched"
	e.setComplete("npm", true)
	e.addAdvisory("npm", "GHSA-aaaa-aaaa-5092", "", "vulnerability", "high")
	e.addAffected("npm", "GHSA-aaaa-aaaa-5092", 0, name, everyVersionRange, nil, true, nil)
	e.publish("npm-noclaim", name, "1.0.0")
	e.st.Exec(`UPDATE package_versions v SET arrived_by = 'copy', upstream = true FROM packages p WHERE p.id = v.package_id AND p.name = $1`, name)

	a := e.st.Do(e.rep, http.MethodPost, "/api/v1/projects/it/repositories/npm-noclaim/packages/"+name+"/versions/1.0.0/copy", e.adm,
		map[string]any{"target": "it/npm-local"})
	if a.Status != http.StatusOK {
		t.Fatalf("the copy: %d %s", a.Status, a.Body)
	}
	if n := e.findings("npm-local", name, "1.0.0", "GHSA-aaaa-aaaa-5092"); n != 1 {
		t.Errorf("%d findings of the public advisory in the target after the copy, want 1", n)
	}
}

// TestR_VULN_010_AClaimLeavesTheCopiesOfFetchedVersionsMatched: a version that a copy brought out of a remote stays the public package of
// its name when npm-local claims the name, by its first own version or by a manual claim: the finding and the refusal of the download
// stay, the version's report and the package's grades say evaluated, and missing data hold it. The repository's own version of the name is
// internal in each of them. The marked rows are made as in TestR_VULN_010_ACopyOfAFetchedVersionKeepsItsPublicFindings. One replica, five
// tarballs of a few hundred bytes, about 3 s past the stack.
func TestR_VULN_010_AClaimLeavesTheCopiesOfFetchedVersionsMatched(t *testing.T) {
	e := newEnv(t)
	const auto, manual = "quader-test-own-version", "quader-test-named-claim"
	e.setComplete("npm", true)
	copied := func(name, version string) {
		t.Helper()
		e.publish("npm-noclaim", name, version)
		e.st.Exec(`UPDATE package_versions v SET arrived_by = 'copy', upstream = true FROM packages p JOIN repositories r ON r.id = p.repo_id
			WHERE p.id = v.package_id AND r.key = 'npm-noclaim' AND p.name = $1`, name)
		if a := e.st.Do(e.rep, http.MethodPost, "/api/v1/projects/it/repositories/npm-noclaim/packages/"+name+"/versions/"+version+"/copy", e.adm,
			map[string]any{"target": "it/npm-local"}); a.Status != http.StatusOK {
			t.Fatalf("the copy of %s@%s: %d %s", name, version, a.Status, a.Body)
		}
	}
	copied(auto, "1.0.0")
	copied(manual, "1.0.0")
	e.addAdvisory("npm", "MAL-2026-0394", "", "malicious", "critical")
	e.addAffected("npm", "MAL-2026-0394", 0, auto, everyVersionRange, nil, true, nil)
	e.addAdvisory("npm", "GHSA-aaaa-aaaa-0394", "", "vulnerability", "critical")
	e.addAffected("npm", "GHSA-aaaa-aaaa-0394", 0, manual, everyVersionRange, nil, true, nil)
	e.queue("npm", "MAL-2026-0394", "GHSA-aaaa-aaaa-0394")
	e.evaluate()
	download := func(name, version string) testenv.Answer {
		return e.st.Do(e.rep, http.MethodGet, "/api/npm/it/npm-local/"+name+"/-/"+name+"-"+version+".tgz", e.adm, nil)
	}

	// The first own version claims its name, and a change of the advisory evaluates every version of it.
	e.publish("npm-local", auto, "2.0.0")
	e.queue("npm", "MAL-2026-0394")
	e.evaluate()
	// A manual claim evaluates the name by itself.
	if a := e.st.Do(e.rep, http.MethodPut, "/api/v1/projects/it/repositories/npm-local/claims", e.adm,
		map[string]any{"claims": []any{map[string]any{"pattern": manual}}}, "If-Match", "*"); a.Status != http.StatusOK {
		t.Fatalf("the claim: %d %s", a.Status, a.Body)
	}
	e.evaluateQueued("GHSA-aaaa-aaaa-0394")
	e.publish("npm-local", manual, "2.0.0")

	for _, c := range []struct {
		name string
		code int // the status of the copy's download
	}{{auto, http.StatusForbidden}, {manual, http.StatusOK}} {
		if got := e.st.Number(`SELECT count(*) FROM namespace_claims WHERE pattern = $1`, c.name); got != 1 {
			t.Fatalf("%d claims of %s, want 1", got, c.name)
		}
		if got, own := e.status("npm-local", c.name, "1.0.0"), e.findings("npm-local", c.name, "2.0.0", ""); got != "needs_triage" || own != 0 {
			t.Errorf("%s: the copy's finding is %q and the own version has %d; want needs_triage and none", c.name, got, own)
		}
		if got, own := download(c.name, "1.0.0").Status, download(c.name, "2.0.0").Status; got != c.code || own != http.StatusOK {
			t.Errorf("%s: the copy's download answers %d and the own version's %d; want %d and 200", c.name, got, own, c.code)
		}
		if got := e.evaluations(c.name); got != "1.0.0 evaluated evaluated, 2.0.0 internal internal" {
			t.Errorf("%s: the version reports and the grades say %q", c.name, got)
		}
	}

	// A copy into the claimed name is matched in its own transaction; a version that is no upstream's any more is internal.
	copied(manual, "1.1.0")
	if got := e.status("npm-local", manual, "1.1.0"); got != "needs_triage" {
		t.Errorf("the finding of a copy that arrives after the claim is %q, want needs_triage", got)
	}
	e.st.Exec(`UPDATE package_versions v SET upstream = false FROM packages p JOIN repositories r ON r.id = p.repo_id
		WHERE p.id = v.package_id AND r.key = 'npm-local' AND p.name = $1 AND v.version = '1.1.0'`, manual)
	e.rescan("npm-local")
	if got, kept := e.status("npm-local", manual, "1.1.0"), e.status("npm-local", manual, "1.0.0"); got != "resolved" || kept != "needs_triage" {
		t.Errorf("after a rescan the finding of a version that lost its mark is %q and the copy's %q; want resolved and needs_triage", got, kept)
	}

	if a := e.patch("npm-local", `{"vulnerabilities":{"onMissingData":"block"}}`); a.Status != http.StatusOK {
		t.Fatalf("patch: %d %s", a.Status, a.Body)
	}
	e.setComplete("npm", false)
	testenv.WaitFor(t, "the refusal of the copy for missing data", 30*time.Second, func() bool {
		a := download(manual, "1.0.0")
		return a.Status == http.StatusForbidden && strings.Contains(string(a.Body), "vulnerability_data_missing")
	})
	if a := download(manual, "2.0.0"); a.Status != http.StatusOK {
		t.Errorf("the own version while the data are missing: %d %s", a.Status, a.Body)
	}
}

// evaluations are the evaluation states of the package's versions in npm-local: of each version its report's, then its grade's.
func (e *env) evaluations(name string) string {
	e.t.Helper()
	path := "/api/v1/packages/" + view.ID("npm", name)
	var pkg struct {
		Versions []struct {
			Version string
			Grade   struct{ Evaluation string }
		}
	}
	read := func(path string, into any) {
		a := e.st.Do(e.rep, http.MethodGet, path, e.adm, nil)
		if err := json.Unmarshal(a.Body, into); err != nil || a.Status != http.StatusOK {
			e.t.Fatalf("%s: %d %s", path, a.Status, a.Body)
		}
	}
	read(path+"/vulnerabilities?repository=it/npm-local", &pkg)
	var out []string
	for _, v := range pkg.Versions {
		var report struct {
			Repositories []struct{ Repository, Evaluation string }
		}
		read(path+"/versions/"+v.Version+"/vulnerabilities", &report)
		for _, r := range report.Repositories {
			if r.Repository == "it/npm-local" {
				out = append(out, v.Version+" "+r.Evaluation+" "+v.Grade.Evaluation)
			}
		}
	}
	return strings.Join(out, ", ")
}
