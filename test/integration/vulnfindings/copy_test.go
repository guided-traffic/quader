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
	e.st.Exec(`UPDATE package_versions v SET arrived_by = 'copy', upstream = true, fetched = true FROM packages p WHERE p.id = v.package_id AND p.name = $1`, name)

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
		e.st.Exec(`UPDATE package_versions v SET arrived_by = 'copy', upstream = true, fetched = true FROM packages p JOIN repositories r ON r.id = p.repo_id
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
		if got := e.evaluations("npm", c.name, "npm-local"); got != "1.0.0 evaluated evaluated, 2.0.0 internal internal" {
			t.Errorf("%s: the version reports and the grades say %q", c.name, got)
		}
	}

	// A copy into the claimed name is matched in its own transaction; a version without the mark is internal.
	copied(manual, "1.1.0")
	if got := e.status("npm-local", manual, "1.1.0"); got != "needs_triage" {
		t.Errorf("the finding of a copy that arrives after the claim is %q, want needs_triage", got)
	}
	e.st.Exec(`UPDATE package_versions v SET fetched = false FROM packages p JOIN repositories r ON r.id = p.repo_id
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

// TestR_VULN_010_AFileOfOnesOwnLeavesTheCopiedVersionMatched: a file of the repository's own that joins a version a copy brought out of a
// remote makes the version the repository's own for the name (R-REPO-023) and leaves it matched under a claim: its finding and its block
// stay, for the added file too, also in a further copy of the version, and a copy that joins an own version is matched there. A version of
// one's own is internal, also one published after the copy of its number was deleted. The marked rows are made as in
// TestR_VULN_010_ACopyOfAFetchedVersionKeepsItsPublicFindings; PyPI, whose versions take several files. One replica, twelve wheels of a few
// hundred bytes, about 2 s past the stack.
func TestR_VULN_010_AFileOfOnesOwnLeavesTheCopiedVersionMatched(t *testing.T) {
	e := newEnvSeeded(t, func(st *testenv.Stack) {
		st.Repository("pypi-copies", "local", "pypi", `{"local":{"autoClaim":false}}`)
		st.Repository("pypi-local", "local", "pypi", `{}`)
		st.Repository("pypi-second", "local", "pypi", `{}`)
	}, "all")
	const name, file = "acme-lib", "acme_lib-"
	e.setComplete("PyPI", true)
	e.addAdvisory("PyPI", "GHSA-aaaa-aaaa-0539", "", "vulnerability", "high")
	e.addAffected("PyPI", "GHSA-aaaa-aaaa-0539", 0, name, everyVersionRange, nil, true, nil)
	for _, repo := range []string{"pypi-local", "pypi-second"} {
		if a := e.st.Do(e.rep, http.MethodPut, "/api/v1/projects/it/repositories/"+repo+"/claims", e.adm,
			map[string]any{"claims": []any{map[string]any{"pattern": name}}}, "If-Match", "*"); a.Status != http.StatusOK {
			t.Fatalf("the claim of %s: %d %s", repo, a.Status, a.Body)
		}
	}
	e.evaluateQueued("GHSA-aaaa-aaaa-0539")
	versions := func(repo string) string {
		return "/api/v1/projects/it/repositories/" + repo + "/packages/" + name + "/versions/"
	}
	copyTo := func(from, to, version string) {
		t.Helper()
		if a := e.st.Do(e.rep, http.MethodPost, versions(from)+version+"/copy", e.adm, map[string]any{"target": "it/" + to}); a.Status != http.StatusOK {
			t.Fatalf("the copy of %s from %s: %d %s", version, from, a.Status, a.Body)
		}
	}
	copied := func(version, build string) {
		t.Helper()
		e.uploadWheel("pypi-copies", name, version, build)
		e.st.Exec(`UPDATE package_versions v SET arrived_by = 'copy', upstream = true, fetched = true FROM packages p JOIN repositories r ON r.id = p.repo_id
			WHERE p.id = v.package_id AND r.key = 'pypi-copies'`)
		copyTo("pypi-copies", "pypi-local", version)
	}
	state := func(when, repo, version, want string) {
		t.Helper()
		if got := e.status(repo, name, version); got != want {
			t.Errorf("%s the finding of %s in %s is %q, want %q", when, version, repo, got, want)
		}
	}
	copied("1.0.1", "")
	copied("1.1.1", "")
	e.triage("pypi-local", name, "1.0.1", "confirmed", "blocked")

	e.uploadWheel("pypi-local", name, "1.0.1", "-1")
	e.uploadWheel("pypi-local", name, "1.1.1", "-1")
	e.rescan("pypi-local")
	state("after a file of the repository's own", "pypi-local", "1.0.1", "blocked")
	state("after a file of the repository's own", "pypi-local", "1.1.1", "needs_triage")
	for _, build := range []string{"", "-1"} {
		a := e.st.Do(e.rep, http.MethodGet, "/api/pypi/it/pypi-local/packages/"+name+"/"+file+"1.0.1"+build+"-py3-none-any.whl", e.adm, nil)
		if a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "vulnerability_blocked") {
			t.Errorf("the wheel %q of the blocked version answers %d %.200s, want 403 vulnerability_blocked", build, a.Status, a.Body)
		}
	}
	if got := e.evaluations("pypi", name, "pypi-local"); got != "1.0.1 evaluated evaluated, 1.1.1 evaluated evaluated" {
		t.Errorf("the version reports and the grades say %q, want evaluated for both", got)
	}
	if n := e.st.Number(`SELECT count(*) FROM package_versions v JOIN packages p ON p.id = v.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = 'pypi-local' AND v.upstream`); n != 0 {
		t.Errorf("%d joined versions are still no version of the repository's own for the name, want none", n)
	}

	copyTo("pypi-local", "pypi-second", "1.1.1")
	state("after a copy of the joined version", "pypi-second", "1.1.1", "needs_triage")

	// The way out of who publishes: the copy goes, and the version is published.
	for _, build := range []string{"", "-1"} {
		if a := e.st.Do(e.rep, http.MethodDelete, "/files/it/pypi-local/packages/"+name+"/"+file+"1.1.1"+build+"-py3-none-any.whl", e.adm, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the deletion of the wheel %q of the copy: %d %s", build, a.Status, a.Body)
		}
	}
	e.uploadWheel("pypi-local", name, "1.1.1", "-2")
	e.uploadWheel("pypi-local", name, "2.0.1", "")
	e.uploadWheel("pypi-local", name, "2.1.1", "")
	copied("2.1.1", "")
	e.rescan("pypi-local")
	state("published after the copy was deleted,", "pypi-local", "1.1.1", "resolved")
	state("of one's own", "pypi-local", "2.0.1", "")
	state("after a copy that brought no file,", "pypi-local", "2.1.1", "")

	// The other way round: the upstream's file joins a version of the repository's own.
	copied("2.0.1", "-1")
	state("after an upstream's file joined,", "pypi-local", "2.0.1", "needs_triage")
}

// triage sets the one finding of a repository, package and version to each of the statuses in turn.
func (e *env) triage(repo, name, version string, statuses ...string) {
	e.t.Helper()
	id := e.st.Text(`SELECT f.id::text FROM vuln_finding f JOIN repositories r ON r.id = f.repo_id
		WHERE r.key = $1 AND f.package_name = $2 AND f.version = $3`, repo, name, version)
	for _, s := range statuses {
		if a := e.st.Do(e.rep, http.MethodPatch, "/api/v1/vulnerabilities/findings/"+id, e.adm, []byte(`{"status":"`+s+`"}`),
			"If-Match", "*", "Content-Type", "application/merge-patch+json"); a.Status != http.StatusOK {
			e.t.Fatalf("the finding of %s set to %s: %d %s", version, s, a.Status, a.Body)
		}
	}
}

// evaluations are the evaluation states of the package's versions in the repository: of each version its report's, then its grade's.
func (e *env) evaluations(format, name, repo string) string {
	e.t.Helper()
	path := "/api/v1/packages/" + view.ID(format, name)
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
	read(path+"/vulnerabilities?repository=it/"+repo, &pkg)
	var out []string
	for _, v := range pkg.Versions {
		var report struct {
			Repositories []struct{ Repository, Evaluation string }
		}
		read(path+"/versions/"+v.Version+"/vulnerabilities", &report)
		for _, r := range report.Repositories {
			if r.Repository == "it/"+repo {
				out = append(out, v.Version+" "+r.Evaluation+" "+v.Grade.Evaluation)
			}
		}
	}
	return strings.Join(out, ", ")
}
