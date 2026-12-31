//go:build integration

package vulnfindings

import (
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

const everyVersionRange = `[{"type":"SEMVER","events":[{"introduced":"0"}]}]`

// R-VULN-010: a name an auto claim covers is internal in a local repository: no finding, the evaluation state is internal, the
// match is recorded and the security event is written once per advisory and name, however often the evaluation runs again. A
// local repository without a claim that covers the name is matched, and a malicious record makes a malicious finding.
func TestR_VULN_010_AClaimedNameIsInternalAndAnUnclaimedOneIsMatched(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	e.publish("npm-local", "@acme/ui", "1.0.0")
	e.publish("npm-noclaim", "left-pad", "1.0.0")
	e.addAdvisory("npm", "MAL-2026-1235", "", "malicious", "critical")
	e.addAffected("npm", "MAL-2026-1235", 0, "@acme/ui", everyVersionRange, nil, true, nil)
	e.addAdvisory("npm", "MAL-2026-1236", "", "malicious", "critical")
	e.addAffected("npm", "MAL-2026-1236", 0, "left-pad", everyVersionRange, nil, true, nil)
	e.queue("npm", "MAL-2026-1235", "MAL-2026-1236")
	e.evaluate()

	if got := e.findings("npm-local", "@acme/ui", "", ""); got != 0 {
		t.Errorf("the claimed name has %d findings in npm-local", got)
	}
	if got := e.st.Number(`SELECT count(*) FROM vuln_claimed_match WHERE ecosystem = 'npm' AND advisory_id = 'MAL-2026-1235' AND name = '@acme/ui' AND kind = 'malicious'`); got != 1 {
		t.Errorf("%d claimed-name matches, want 1", got)
	}
	testenv.WaitFor(t, "the security event", 10*time.Second, func() bool { return e.events("vulnerability.claimed_name_match") == 1 })
	if got := e.status("npm-noclaim", "left-pad", "1.0.0"); got != "needs_triage" {
		t.Errorf("the unclaimed name's finding is %q, want needs_triage", got)
	}
	if got := e.st.Text(`SELECT kind FROM vuln_finding WHERE package_name = 'left-pad'`); got != "malicious" {
		t.Errorf("kind %q", got)
	}
	if got := e.st.Number(`SELECT count(*) FROM vuln_claimed_match WHERE name = 'left-pad'`); got != 0 {
		t.Errorf("an unclaimed name has %d claimed-name matches", got)
	}

	e.queue("npm", "MAL-2026-1235")
	e.evaluate()
	time.Sleep(500 * time.Millisecond) // the event is written after the commit, asynchronously
	if got := e.events("vulnerability.claimed_name_match"); got != 1 {
		t.Errorf("the event was written %d times, want once per advisory and name", got)
	}
	if got := e.st.Text(`SELECT details->>'claimRepository' FROM audit_event WHERE action = 'vulnerability.claimed_name_match'`); got != "it/npm-local" {
		t.Errorf("claimRepository %q", got)
	}
}

// R-VULN-010, R-VULN-011: a claim change re-evaluates the names it covers without waiting for an advisory to change. A wildcard
// claim added on a local repository resolves the public finding of a name it covers and records the claimed-name match; the claim
// removed, the finding is detected again and the match is pruned. Data: one advisory row, one version row; about 12 s, two runs of
// the evaluation each 5 s after the claim's commit.
func TestR_VULN_010_AClaimChangeReevaluatesTheNamesItCovers(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	e.addVersion("npm-noclaim", "@corp/ui", "1.0.0")
	e.addAdvisory("npm", "MAL-2026-1240", "", "malicious", "critical")
	e.addAffected("npm", "MAL-2026-1240", 0, "@corp/ui", everyVersionRange, nil, true, nil)
	e.queue("npm", "MAL-2026-1240")
	e.evaluate()
	if got := e.status("npm-noclaim", "@corp/ui", "1.0.0"); got != "needs_triage" {
		t.Fatalf("before the claim the finding is %q, want needs_triage", got)
	}
	claims := func(patterns ...string) {
		t.Helper()
		path := "/api/v1/projects/it/repositories/npm-noclaim/claims"
		list := []any{}
		for _, p := range patterns {
			list = append(list, map[string]any{"pattern": p})
		}
		if a := e.st.Do(e.rep, "PUT", path, e.adm, map[string]any{"claims": list}, "If-Match", "*"); a.Status != 200 {
			t.Fatalf("put claims %v: %d %s", patterns, a.Status, a.Body)
		}
		if got := e.st.Number(`SELECT count(*) FROM vuln_pending_evaluation WHERE ecosystem = 'npm' AND advisory_id = 'MAL-2026-1240'`); got != 1 {
			t.Fatalf("the claim change queued %d advisories, want the one that names @corp/ui", got)
		}
	}
	matches := func() int64 {
		return e.st.Number(`SELECT count(*) FROM vuln_claimed_match WHERE ecosystem = 'npm' AND advisory_id = 'MAL-2026-1240' AND name = '@corp/ui'`)
	}

	claims("@corp/*")
	testenv.WaitFor(t, "the claim to resolve the finding", 30*time.Second, func() bool {
		return e.status("npm-noclaim", "@corp/ui", "1.0.0") == "resolved" && matches() == 1
	})

	claims()
	testenv.WaitFor(t, "the removed claim to detect the finding again", 30*time.Second, func() bool {
		return e.status("npm-noclaim", "@corp/ui", "1.0.0") != "resolved" && matches() == 0
	})
}

// R-VULN-010, R-REPO-023: the claim of a local repository that shares no virtual repository with this one says nothing about the
// versions stored here: the first publish of the name into it, whose auto claim is written, leaves this repository's malicious
// finding open, in the evaluation a job runs and in the one of a commit here. The advisory is recorded as a claimed-name match all the
// same: that is a warning and hides nothing. Data: one advisory row, three versions of bytes; about 2 s.
func TestR_VULN_010_AClaimElsewhereLeavesTheFinding(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	e.addVersion("npm-noclaim", "left-pad", "1.0.0")
	e.addAdvisory("npm", "MAL-2026-1250", "", "malicious", "critical")
	e.addAffected("npm", "MAL-2026-1250", 0, "left-pad", everyVersionRange, nil, true, nil)
	e.publish("npm-local", "left-pad", "9.0.0")
	if got := e.st.Text(`SELECT r.key || ' ' || c.scope FROM namespace_claims c JOIN repositories r ON r.id = c.repo_id WHERE c.pattern = 'left-pad'`); got != "npm-local members" {
		t.Fatalf("the claim of the name is %q, want npm-local's auto claim", got)
	}
	e.queue("npm", "MAL-2026-1250")
	e.evaluate()
	if got := e.status("npm-noclaim", "left-pad", "1.0.0"); got != "needs_triage" {
		t.Errorf("the finding of a repository that shares nothing with the claiming one is %q, want needs_triage", got)
	}
	e.publish("npm-noclaim", "left-pad", "1.1.0")
	if got := e.status("npm-noclaim", "left-pad", "1.1.0"); got != "needs_triage" {
		t.Errorf("the finding of a version committed there is %q, want needs_triage", got)
	}
	if got := e.findings("npm-local", "left-pad", "", ""); got != 0 {
		t.Errorf("the claiming repository has %d findings of its own name", got)
	}
	if got := e.st.Number(`SELECT count(*) FROM vuln_claimed_match WHERE advisory_id = 'MAL-2026-1250' AND name = 'left-pad'`); got != 1 {
		t.Errorf("%d claimed-name matches, want 1", got)
	}
}

// R-VULN-010, R-VULN-011, R-REPO-018: a claim is in effect in every local repository that shares a virtual repository with the
// claiming one, a nested one included, and a change of the members evaluates the claimed names again without waiting for an advisory.
// The repository that claims nothing joins and its finding resolves, in the evaluation of a commit as well; it leaves and the finding
// is detected again; the virtual repository between the two is deleted with the same effect. Data: one advisory row, three versions
// of bytes; about 4 s, one evaluation per change.
func TestR_VULN_010_AClaimInASharedVirtualRepositoryHidesTheFindingUntilItIsLeft(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	e.addVersion("npm-noclaim", "@corp/ui", "1.0.0")
	e.addAdvisory("npm", "MAL-2026-1251", "", "malicious", "critical")
	e.addAffected("npm", "MAL-2026-1251", 0, "@corp/ui", everyVersionRange, nil, true, nil)
	e.publish("npm-local", "@corp/ui", "9.0.0")
	e.queue("npm", "MAL-2026-1251")
	e.evaluate()
	status := func(when, version, want string) {
		t.Helper()
		if got := e.status("npm-noclaim", "@corp/ui", version); got != want {
			t.Errorf("%s the finding of %s is %q, want %q", when, version, got, want)
		}
	}
	status("before the virtual repository", "1.0.0", "needs_triage")

	const repos = "/api/v1/projects/it/repositories"
	virtual := func(key string, members ...string) {
		t.Helper()
		if a := e.st.Do(e.rep, "POST", repos, e.adm, map[string]any{"key": key, "class": "virtual", "format": "npm", "virtual": map[string]any{"members": members}}); a.Status != 201 {
			t.Fatalf("create %s: %d %s", key, a.Status, a.Body)
		}
	}
	// npm-all reaches npm-noclaim through npm-inner only.
	virtual("npm-inner", "npm-noclaim")
	if got := e.pending("MAL-2026-1251"); got != 0 {
		t.Errorf("a virtual repository with one local member queued %d advisories, want none", got)
	}
	virtual("npm-all", "npm-local", "npm-inner")
	e.evaluateQueued("MAL-2026-1251")
	status("once both share npm-all", "1.0.0", "resolved")
	e.publish("npm-noclaim", "@corp/ui", "1.1.0")
	status("in a commit while both share npm-all", "1.1.0", "")

	if a := e.patch("npm-inner", `{"virtual":{"members":[]}}`); a.Status != 200 {
		t.Fatalf("empty npm-inner: %d %s", a.Status, a.Body)
	}
	e.evaluateQueued("MAL-2026-1251")
	status("once the nested member left", "1.0.0", "needs_triage")
	status("once the nested member left", "1.1.0", "needs_triage")

	virtual("npm-pair", "npm-noclaim", "npm-local")
	e.evaluateQueued("MAL-2026-1251")
	status("once both share npm-pair", "1.0.0", "resolved")
	if a := e.st.Do(e.rep, "DELETE", repos+"/npm-pair", e.adm, nil); a.Status != 204 {
		t.Fatalf("delete npm-pair: %d %s", a.Status, a.Body)
	}
	e.evaluateQueued("MAL-2026-1251")
	status("once npm-pair is deleted", "1.0.0", "needs_triage")
}

// R-VULN-010, R-REPO-023: the claim that a first publish sets evaluates its name again in the local repositories it now covers, as a claim
// set by hand does: the finding of the repository that shares a virtual repository with the claiming one resolves, that of a repository
// that shares none stays. Data: one advisory row, two version rows and one publish of bytes; about 1 s, two evaluations.
func TestR_VULN_010_AFirstPublishsClaimEvaluatesTheNameInTheOtherMembers(t *testing.T) {
	e := newEnvSeeded(t, func(st *testenv.Stack) {
		st.Repository("npm-alone", "local", "npm", `{"local":{"autoClaim":false}}`)
	}, "all")
	e.setComplete("npm", true)
	e.addVersion("npm-noclaim", "acme-lib", "1.0.0")
	e.addVersion("npm-alone", "acme-lib", "1.0.0")
	e.addAdvisory("npm", "MAL-2026-1253", "", "malicious", "critical")
	e.addAffected("npm", "MAL-2026-1253", 0, "acme-lib", everyVersionRange, nil, true, nil)
	virtual := map[string]any{"key": "npm-all", "class": "virtual", "format": "npm", "virtual": map[string]any{"members": []string{"npm-local", "npm-noclaim"}}}
	if a := e.st.Do(e.rep, "POST", "/api/v1/projects/it/repositories", e.adm, virtual); a.Status != 201 {
		t.Fatalf("create npm-all: %d %s", a.Status, a.Body)
	}
	e.queue("npm", "MAL-2026-1253")
	e.evaluate()
	for _, repo := range []string{"npm-noclaim", "npm-alone"} {
		if got := e.status(repo, "acme-lib", "1.0.0"); got != "needs_triage" {
			t.Fatalf("before the first publish the finding in %s is %q, want needs_triage", repo, got)
		}
	}

	e.publish("npm-local", "acme-lib", "2.0.0")
	testenv.WaitFor(t, "the first publish's claim to queue the advisory of its name", 10*time.Second, func() bool {
		return e.pending("MAL-2026-1253") == 1
	})
	e.evaluateQueued("MAL-2026-1253")
	for repo, want := range map[string]string{"npm-noclaim": "resolved", "npm-alone": "needs_triage"} {
		if got := e.status(repo, "acme-lib", "1.0.0"); got != want {
			t.Errorf("after the first publish the finding in %s is %q, want %q", repo, got, want)
		}
	}
	if got := e.st.Text(`SELECT f.resolved_reason FROM vuln_finding f JOIN repositories r ON r.id = f.repo_id WHERE r.key = 'npm-noclaim'`); got != "no_longer_affected" {
		t.Errorf("the finding resolved as %q, want no_longer_affected", got)
	}
}

// R-VULN-010, R-REPO-023: what else ends or begins the reach of a claim evaluates its names again: its scope, from members to global,
// which is in effect in every local repository of the format; the holder's matchPublicAdvisories, whose claims make no name internal
// with always; and the deletion of the holder. Data: one advisory row, one version row; about 4 s, one evaluation per change.
func TestR_VULN_010_AGlobalClaimHidesTheFindingUntilItsHolderIsGone(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	e.addVersion("npm-noclaim", "@corp/ui", "1.0.0")
	e.addAdvisory("npm", "MAL-2026-1252", "", "malicious", "critical")
	e.addAffected("npm", "MAL-2026-1252", 0, "@corp/ui", everyVersionRange, nil, true, nil)
	const repo = "/api/v1/projects/it/repositories/npm-local"
	claim := func(scope string) {
		t.Helper()
		body := map[string]any{"claims": []any{map[string]any{"pattern": "@corp/*", "scope": scope}}}
		if a := e.st.Do(e.rep, "PUT", repo+"/claims", e.adm, body, "If-Match", "*"); a.Status != 200 {
			t.Fatalf("put the claim of scope %s: %d %s", scope, a.Status, a.Body)
		}
	}
	status := func(when, want string) {
		t.Helper()
		e.evaluateQueued("MAL-2026-1252")
		if got := e.status("npm-noclaim", "@corp/ui", "1.0.0"); got != want {
			t.Errorf("%s the finding is %q, want %q", when, got, want)
		}
	}
	claim("members")
	status("with a claim of scope members elsewhere", "needs_triage")
	claim("global")
	status("once the claim is global", "resolved")
	for _, c := range []struct{ match, want string }{{"always", "needs_triage"}, {"auto", "resolved"}} {
		if a := e.patch("npm-local", `{"vulnerabilities":{"matchPublicAdvisories":"`+c.match+`"}}`); a.Status != 200 {
			t.Fatalf("set %s: %d %s", c.match, a.Status, a.Body)
		}
		status("once the holder is set to "+c.match, c.want)
	}
	if a := e.st.Do(e.rep, "DELETE", repo, e.adm, nil); a.Status != 202 {
		t.Fatalf("delete npm-local: %d %s", a.Status, a.Body)
	}
	testenv.WaitFor(t, "the deletion job to remove npm-local", 30*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM repositories WHERE key = 'npm-local'`) == 0
	})
	status("once the holder is deleted", "needs_triage")
}

// R-VULN-010: a repository with matchPublicAdvisories always declares that it holds public packages: its claims serve routing
// only, so the name is matched in it, and the claim of such a repository does not make the name internal elsewhere.
func TestR_VULN_010_AlwaysMatchesAndItsClaimsDoNotWithholdTheNameElsewhere(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	e.addAdvisory("npm", "GHSA-aaaa-aaaa-0001", "", "vulnerability", "high")
	e.addAffected("npm", "GHSA-aaaa-aaaa-0001", 0, "quader-test-vuln", everyVersionRange, nil, true, nil)
	e.publish("npm-vendor", "quader-test-vuln", "1.0.0") // an auto claim of a repository with always
	e.addVersion("npm-remote", "quader-test-vuln", "1.0.0")
	e.rescan("npm-remote")
	if got := e.findings("npm-vendor", "quader-test-vuln", "1.0.0", ""); got != 1 {
		t.Errorf("npm-vendor: %d findings", got)
	}
	if got := e.findings("npm-remote", "quader-test-vuln", "1.0.0", ""); got != 1 {
		t.Errorf("npm-remote: %d findings", got)
	}
	if got := e.st.Number(`SELECT count(*) FROM vuln_claimed_match`); got != 0 {
		t.Errorf("the claim of a repository with always made the name internal: %d matches", got)
	}
}

// R-VULN-010: a remote whose upstream is an internal mirror shows not_covered until it sets always; never covers nothing.
func TestR_VULN_010_ARemoteWithAnUnrecognisedUpstreamIsNotCoveredUntilItSetsAlways(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	e.addAdvisory("npm", "MAL-2026-1236", "", "malicious", "critical")
	e.addAffected("npm", "MAL-2026-1236", 0, "left-pad", everyVersionRange, nil, true, nil)
	e.addVersion("npm-mirror", "left-pad", "1.0.0")
	e.addVersion("npm-remote", "left-pad", "1.0.0")
	e.rescan("npm-mirror")
	e.rescan("npm-remote")
	if got := e.findings("npm-mirror", "", "", ""); got != 0 {
		t.Errorf("the mirror has %d findings before it sets always", got)
	}
	if got := e.findings("npm-remote", "left-pad", "1.0.0", ""); got != 1 {
		t.Errorf("the public registry has %d findings, want 1", got)
	}

	// The setting change enqueues the rescan in its own transaction (R-VULN-002): the finding appears without a manual rescan.
	// Each step waits for the rescan its patch left (patchRescanned), then the state must hold at once: a change the rescans
	// lost (Q-VULN-18) fails here, not after a timeout.
	e.patchRescanned("npm-mirror", `{"vulnerabilities":{"matchPublicAdvisories":"always"}}`)
	if got := e.findings("npm-mirror", "left-pad", "1.0.0", ""); got != 1 {
		t.Fatalf("the mirror has %d findings after its rescan with always, want 1", got)
	}

	// never resolves it again: the repository is then not covered.
	e.patchRescanned("npm-mirror", `{"vulnerabilities":{"matchPublicAdvisories":"never"}}`)
	if got := e.status("npm-mirror", "left-pad", "1.0.0"); got != "resolved" {
		t.Fatalf("the finding is %q after the rescan with never, want resolved", got)
	}
	if got := e.st.Text(`SELECT resolved_reason FROM vuln_finding f JOIN repositories r ON r.id = f.repo_id WHERE r.key = 'npm-mirror'`); got != "no_longer_affected" {
		t.Errorf("resolved_reason %q", got)
	}
}

// R-VULN-009: a range with the event fixed "not-a-version" produces no finding and raises the unevaluable counter; the record's
// versions[] still match.
func TestR_VULN_009_AnUnevaluableRangeMatchesNothingAndVersionsStillDo(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	e.addAdvisory("npm", "GHSA-aaaa-aaaa-0007", "", "vulnerability", "medium")
	e.addAffected("npm", "GHSA-aaaa-aaaa-0007", 0, "quader-test-badfix", fixedRange("SEMVER", "not-a-version"), []string{"1.0.0"}, false, nil)
	e.publish("npm-vendor", "quader-test-badfix", "1.0.0")
	e.publish("npm-vendor", "quader-test-badfix", "1.0.2")
	if got := e.findings("npm-vendor", "quader-test-badfix", "1.0.0", ""); got != 1 {
		t.Errorf("versions[] gave %d findings, want 1", got)
	}
	if got := e.findings("npm-vendor", "quader-test-badfix", "1.0.2", ""); got != 0 {
		t.Errorf("the unevaluable range matched: %d findings", got)
	}
	m := e.rep.Metrics(t)
	if v := testenv.MetricValue(m, `quader_vuln_unevaluable_ranges_total{ecosystem="npm"}`); v < 2 {
		t.Errorf("quader_vuln_unevaluable_ranges_total = %v, want at least 2\n%s", v, grepLines(m, "quader_vuln_"))
	}
	if v := testenv.MetricValue(m, `quader_vuln_evaluations_total{trigger="publish"}`); v < 2 {
		t.Errorf("quader_vuln_evaluations_total{publish} = %v, want at least 2", v)
	}
}

// R-VULN-009: the canonical identifier and the alias group. A record and its alias, both of the ecosystem, are one
// vulnerability: one finding per affected version, with the canonical identifier.
func TestR_VULN_006_AnAliasGroupIsOneFindingWithTheCanonicalIdentifier(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	e.addAdvisory("npm", "GHSA-aaaa-bbbb-cccc", "", "vulnerability", "high")
	e.st.Exec(`UPDATE vuln_advisory SET aliases = ARRAY['CVE-2026-0001'] WHERE id = 'GHSA-aaaa-bbbb-cccc'`)
	e.addAdvisory("npm", "CVE-2026-0001", "GHSA-aaaa-bbbb-cccc", "vulnerability", "high")
	e.st.Exec(`UPDATE vuln_advisory SET modified = '2026-01-01T00:00:00Z'`) // one modification time for the group
	for i, id := range []string{"GHSA-aaaa-bbbb-cccc", "CVE-2026-0001"} {
		e.addAffected("npm", id, i, "quader-test-alias", fixedRange("SEMVER", "2.1.0"), nil, false, []string{"2.1.0"})
	}
	e.publish("npm-vendor", "quader-test-alias", "2.0.0")
	if got := e.findings("npm-vendor", "quader-test-alias", "2.0.0", ""); got != 1 {
		t.Fatalf("%d findings, want one for the group", got)
	}
	if got := e.findings("npm-vendor", "quader-test-alias", "2.0.0", "GHSA-aaaa-bbbb-cccc"); got != 1 {
		t.Errorf("the finding does not carry the canonical identifier")
	}

	// The canonical identifier of the group changes (R-VULN-006): the evaluation re-keys the finding, which keeps its id,
	// its status and its history.
	id := e.st.Text(`SELECT id::text FROM vuln_finding`)
	e.st.Exec(`UPDATE vuln_finding SET status = 'confirmed' WHERE id = $1::uuid`, id)
	e.st.Exec(`UPDATE vuln_advisory SET canonical_id = 'CVE-2026-0001'`)
	e.queue("npm", "GHSA-aaaa-bbbb-cccc", "CVE-2026-0001")
	e.evaluate()
	if got := e.st.Text(`SELECT advisory_id || ' ' || status FROM vuln_finding WHERE id = $1::uuid`, id); got != "CVE-2026-0001 confirmed" {
		t.Errorf("after the re-key: %q", got)
	}
	if got := e.st.Number(`SELECT count(*) FROM vuln_finding`); got != 1 {
		t.Errorf("%d findings after the re-key", got)
	}
	if got := e.history("npm-vendor", "quader-test-alias", "2.0.0"); got != "detected,advisory_changed" {
		t.Errorf("history %q", got)
	}
}

func grepLines(text, prefix string) string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, prefix) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}
