//go:build integration

package vulnsync

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/osvstub"
)

// eolLines is the number of release lines of the products the source keeps in the stub's data (osvstub.DefaultEOL without go).
const eolLines = 30

// TestR_VULN_056_TheEndOfLifeDataIsImportedAndADayPasses: vuln-sync-eol imports the lines of the products the source keeps and
// leaves the others; the next run asks with If-None-Match and changes nothing; a line whose day has come (the stored date moved to today,
// as the clock would move past it) makes the graded formats' packages due on the next run, a 304 included; a document that lacks a product
// is refused and the stored lines stay; a stored set that lacks a kept product is read again whole (Q-VULN-340); a line the data marks
// ended without a day is stored as ended (Q-VULN-379). The stub's data of 3 KB, about 5 s with the stack.
func TestR_VULN_056_TheEndOfLifeDataIsImportedAndADayPasses(t *testing.T) {
	e := newEnv(t, options{})
	e.st.Repository("npm-local", "local", "npm", "{}")
	e.st.Exec(`INSERT INTO packages (repo_id, name, display_name) SELECT id, 'left-pad', 'left-pad' FROM repositories WHERE key = 'npm-local'`)
	due := func() int64 {
		return e.number(`SELECT count(*) FROM package_grade_due d JOIN repositories r ON r.id = d.repo_id WHERE r.key = 'npm-local' AND d.name = 'left-pad'`)
	}

	j := e.mustSucceed(taskEOL, nil)
	if !strings.Contains(j.Result, `"outcome":"changed"`) || !strings.Contains(j.Result, `"gradesDue":true`) {
		t.Fatalf("the first import: %s", j.Result)
	}
	if got := e.number(`SELECT count(*) FROM runtime_eol_line`); got != eolLines {
		t.Fatalf("%d lines stored, want %d", got, eolLines)
	}
	if got := e.number(`SELECT count(*) FROM runtime_eol_line WHERE product = 'go'`); got != 0 {
		t.Errorf("a product nobody declares was stored")
	}
	if got := e.text(`SELECT eol_from::text || ' ' || latest FROM runtime_eol_line WHERE product = 'nodejs' AND line = '14'`); got != "2023-04-30 14.21.3" {
		t.Errorf("Node.js 14: %q", got)
	}
	if e.stateOf("state", "eol", "") != "complete" || e.stateOf("etag", "eol", "") == "" || e.stateOf("ended_digest", "eol", "") == "" {
		t.Errorf("the state: %s %s", e.stateOf("state", "eol", ""), e.stateOf("etag", "eol", ""))
	}
	if due() == 0 || e.number(`SELECT count(*) FROM job WHERE kind = 'vuln-grade'`) == 0 {
		t.Errorf("the first import made no npm package due for its grade")
	}

	e.st.Exec(`DELETE FROM package_grade_due`)
	e.stub.ResetCounts()
	j = e.mustSucceed(taskEOL, nil)
	if !strings.Contains(j.Result, `"outcome":"unchanged"`) || strings.Contains(j.Result, "gradesDue") || due() != 0 {
		t.Errorf("the same data again: %s, %d due", j.Result, due())
	}
	if c := e.stub.Counts().Path(osvstub.EOLPath); c.Conditional != 1 || c.NotModified != 1 {
		t.Errorf("the second run's request: %+v\n%s", c, e.requestLog())
	}

	// A day passes: Node.js 24, which ends tomorrow, ends today. The document is the same (304), and the run compares the stored days with
	// the clock.
	const ends = `UPDATE runtime_eol_line SET eol_from = (now() AT TIME ZONE 'UTC')::date + $1::int WHERE product = 'nodejs' AND line = '24'`
	e.st.Exec(ends, 1)
	e.mustSucceed(taskEOL, nil)
	e.st.Exec(`DELETE FROM package_grade_due`)
	e.st.Exec(ends, 0)
	j = e.mustSucceed(taskEOL, nil)
	if !strings.Contains(j.Result, `"gradesDue":true`) || due() == 0 {
		t.Errorf("a line that ended today: %s, %d due", j.Result, due())
	}

	// Stored data that lacks a product kept now (one added to the table since the last import) is read again whole, without
	// If-None-Match (Q-VULN-340).
	e.st.Exec(`DELETE FROM runtime_eol_line WHERE product = 'kubernetes'`)
	e.stub.ResetCounts()
	e.mustSucceed(taskEOL, nil)
	if c := e.stub.Counts().Path(osvstub.EOLPath); c.Conditional != 0 || e.number(`SELECT count(*) FROM runtime_eol_line WHERE product = 'kubernetes'`) != 2 {
		t.Errorf("a stored set without kubernetes: %+v\n%s", c, e.requestLog())
	}
	if got := e.text(`SELECT codename FROM runtime_eol_line WHERE product = 'ubuntu' AND line = '24.04'`); got != "Noble Numbat" {
		t.Errorf("the codename of Ubuntu 24.04: %q", got)
	}

	// A line the data marks ended without its day is stored as ended, its day NULL, and the set of ended lines changed (Q-VULN-379).
	withIOJS := osvstub.DefaultEOL()
	withIOJS["nodejs"] = append(withIOJS["nodejs"], osvstub.EOLRelease{Name: "3", ReleaseDate: "2015-08-04", EOLFrom: osvstub.EOLEnded, Latest: "3.3.1"})
	e.stub.SetEOL(withIOJS)
	if j = e.mustSucceed(taskEOL, nil); !strings.Contains(j.Result, `"gradesDue":true`) {
		t.Errorf("a line ended without a day made nothing due: %s", j.Result)
	}
	if got := e.text(`SELECT ended::text || ' ' || COALESCE(eol_from::text, 'null') FROM runtime_eol_line WHERE product = 'nodejs' AND line = '3'`); got != "true null" {
		t.Errorf("Node.js 3: %q", got)
	}
	if got := e.number(`SELECT count(*) FROM runtime_eol_line WHERE ended`); got != 1 {
		t.Errorf("%d lines ended without a day, want 1", got)
	}
	e.stub.SetEOL(nil)
	e.mustSucceed(taskEOL, nil)

	// A document without the other products is refused; the stored lines stay.
	e.stub.SetEOL(map[string][]osvstub.EOLRelease{"nodejs": {{Name: "24", ReleaseDate: "2025-05-06"}}})
	if got := e.mustFail(taskEOL, "eol", "", nil); got != "upstream_error" {
		t.Errorf("code %q", got)
	}
	if got := e.number(`SELECT count(*) FROM runtime_eol_line`); got != eolLines {
		t.Errorf("a refused document changed the stored lines: %d", got)
	}
}

// TestR_VULN_056_TheEndOfLifeDataIsReadFromTheMirrorRepository: in mode repository the run reads eol/products-full.json of the mirror
// repository, makes no request, records the import, and reads the same bytes once (R-VULN-005). About 3 s with the stack, 3 KB.
func TestR_VULN_056_TheEndOfLifeDataIsReadFromTheMirrorRepository(t *testing.T) {
	e := newEnv(t, options{Env: []string{
		"QUADER_VULNERABILITIES_SOURCES_EOL_MODE=repository", "QUADER_VULNERABILITIES_SOURCES_EOL_REPOSITORY=" + mirrorName,
	}})
	j := e.mustSucceed(taskEOL, nil)
	if !strings.Contains(j.Result, "is not in the mirror repository") || e.number(`SELECT count(*) FROM runtime_eol_line`) != 0 {
		t.Errorf("a run without the file: %s", j.Result)
	}
	body := e.stub.EOLBody()
	e.stub.ResetCounts()
	e.put("eol/products-full.json", body)
	j = e.mustSucceed(taskEOL, nil)
	if got := e.number(`SELECT count(*) FROM runtime_eol_line`); got != eolLines || !strings.Contains(j.Result, `"outcome":"changed"`) {
		t.Fatalf("%d lines: %s", got, j.Result)
	}
	if got := e.text("SELECT encode(archive_sha256, 'hex') FROM vuln_source_state WHERE source = 'eol'"); got != sha(body) {
		t.Errorf("archive_sha256 %q", got)
	}
	if e.stub.Counts().Total != 0 {
		t.Errorf("the sync of mode repository made requests\n%s", e.requestLog())
	}
	if got := e.number(`SELECT count(*) FROM audit_event WHERE action = 'vulnerability.source.imported' AND details->>'source' = 'eol'`); got != 1 {
		t.Errorf("%d import events, want 1", got)
	}
	if j := e.mustSucceed(taskEOL, nil); !strings.Contains(j.Result, `"outcome":"unchanged"`) {
		t.Errorf("the same file again: %s", j.Result)
	}
}
