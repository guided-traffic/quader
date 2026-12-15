//go:build integration

package vulnsync

import (
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/osvstub"
)

// epssOnline switches the exploit-probability source on (R-VULN-030); the URL is the stub's (newEnv).
var epssOnline = []string{"QUADER_VULNERABILITIES_SOURCES_EPSS_MODE=online"}

// epssScores is the number of stored scores.
func (e *env) epssScores() int64 { e.t.Helper(); return e.number(`SELECT count(*) FROM vuln_epss`) }

// TestR_VULN_030_TheEPSSFileIsImportedAndAFailedRunKeepsIt: with the source on, vuln-sync-epss imports the stub's file (the scores, the
// model and the day); the next run asks with If-None-Match and changes nothing; a file with a score out of range is refused as an
// upstream error, recorded where every source's failure is, and the stored scores stay. The stub's file of a few hundred bytes, about
// 4 s with the stack.
func TestR_VULN_030_TheEPSSFileIsImportedAndAFailedRunKeepsIt(t *testing.T) {
	e := newEnv(t, options{Env: epssOnline})
	j := e.mustSucceed(taskEPSS, nil)
	if !strings.Contains(j.Result, `"outcome":"changed"`) || !strings.Contains(j.Result, `"modelVersion":"v2025.03.14"`) {
		t.Fatalf("the first import: %s", j.Result)
	}
	if got := e.epssScores(); got != int64(len(osvstub.DefaultEPSS())) {
		t.Fatalf("%d scores stored", got)
	}
	if got := e.text(`SELECT epss || ' ' || percentile FROM vuln_epss WHERE cve_id = $1`, osvstub.IDAliasCVE); got != "94512 99987" {
		t.Errorf("the score of %s: %q", osvstub.IDAliasCVE, got)
	}
	if got := e.text(`SELECT model_version || ' ' || score_date::text FROM vuln_epss_file`); got != "v2025.03.14 2026-11-01" {
		t.Errorf("the file: %q", got)
	}
	if e.stateOf("state", "epss", "") != "complete" || e.stateOf("etag", "epss", "") == "" || e.stateOf("records", "epss", "") != "3" {
		t.Errorf("the state: %s %s", e.stateOf("state", "epss", ""), e.stateOf("records", "epss", ""))
	}

	e.stub.ResetCounts()
	if j := e.mustSucceed(taskEPSS, nil); !strings.Contains(j.Result, `"outcome":"unchanged"`) {
		t.Errorf("the same file again: %s", j.Result)
	}
	if c := e.stub.Counts().Path(osvstub.EPSSPath); c.Conditional != 1 || c.NotModified != 1 {
		t.Errorf("the second run's request: %+v\n%s", c, e.requestLog())
	}

	e.stub.SetEPSS([]osvstub.EPSSScore{{CVE: osvstub.IDAliasCVE, Score: "1.5", Percentile: "0.9"}})
	if got := e.mustFail(taskEPSS, "epss", "", nil); got != "upstream_error" {
		t.Errorf("code %q", got)
	}
	if got := e.epssScores(); got != 3 {
		t.Errorf("a refused file changed the stored scores: %d", got)
	}
	within(t, "the audit event of the failure", 20*time.Second, func() bool {
		return e.number(`SELECT count(*) FROM audit_event WHERE action = 'vulnerability.source.failed' AND details->>'source' = 'epss'
			AND details->>'code' = 'upstream_error'`) == 1
	})
}

// TestR_VULN_030_TheSourceOffAsksNothingAndRemovesTheScores: in the default configuration the source is off: the run makes no request
// and removes scores an earlier configuration stored, so that nothing shows them (Q-VULN-372). Three rows, about 3 s with the stack.
func TestR_VULN_030_TheSourceOffAsksNothingAndRemovesTheScores(t *testing.T) {
	e := newEnv(t, options{})
	e.st.Exec(`INSERT INTO vuln_epss (cve_id, epss, percentile) VALUES ('CVE-2026-0001', 94512, 99987), ('CVE-2026-0002', 43, 12345)`)
	e.st.Exec(`INSERT INTO vuln_epss_file (model_version, score_date) VALUES ('v2025.03.14', '2026-01-01')`)
	j := e.mustSucceed(taskEPSS, nil)
	if !strings.Contains(j.Result, "the source is off") || !strings.Contains(j.Result, `"removed":true`) {
		t.Errorf("the run: %s", j.Result)
	}
	if e.epssScores() != 0 || e.number(`SELECT count(*) FROM vuln_epss_file`) != 0 {
		t.Errorf("the scores stayed")
	}
	if c := e.stub.Counts().Path(osvstub.EPSSPath); c.Requests != 0 {
		t.Errorf("the source off made %d requests", c.Requests)
	}
}

// TestR_VULN_030_TheEPSSFileIsReadFromTheMirrorRepository: in mode repository the run reads epss/epss_scores-current.csv.gz of the mirror
// repository, makes no request, records the import, and reads the same bytes once (R-VULN-005). About 3 s with the stack, a few hundred bytes.
func TestR_VULN_030_TheEPSSFileIsReadFromTheMirrorRepository(t *testing.T) {
	e := newEnv(t, options{Env: []string{
		"QUADER_VULNERABILITIES_SOURCES_EPSS_MODE=repository", "QUADER_VULNERABILITIES_SOURCES_EPSS_REPOSITORY=" + mirrorName,
	}})
	if j := e.mustSucceed(taskEPSS, nil); !strings.Contains(j.Result, "is not in the mirror repository") || e.epssScores() != 0 {
		t.Errorf("a run without the file: %s", j.Result)
	}
	body := e.stub.EPSSBody()
	e.stub.ResetCounts()
	e.put("epss/epss_scores-current.csv.gz", body)
	if j := e.mustSucceed(taskEPSS, nil); e.epssScores() != 3 || !strings.Contains(j.Result, `"outcome":"changed"`) {
		t.Fatalf("%d scores: %s", e.epssScores(), j.Result)
	}
	if got := e.text("SELECT encode(archive_sha256, 'hex') FROM vuln_source_state WHERE source = 'epss'"); got != sha(body) {
		t.Errorf("archive_sha256 %q", got)
	}
	if e.stub.Counts().Total != 0 {
		t.Errorf("the sync of mode repository made requests\n%s", e.requestLog())
	}
	if got := e.number(`SELECT count(*) FROM audit_event WHERE action = 'vulnerability.source.imported' AND details->>'source' = 'epss'`); got != 1 {
		t.Errorf("%d import events, want 1", got)
	}
	if j := e.mustSucceed(taskEPSS, nil); !strings.Contains(j.Result, `"outcome":"unchanged"`) {
		t.Errorf("the same file again: %s", j.Result)
	}
}
