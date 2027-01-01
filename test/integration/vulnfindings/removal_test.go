//go:build integration

package vulnfindings

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_VULN_011_ARemovedFileLeavesTheFindingOfAStoredVersion: the findings and the block of a version stay for as long as the version is
// stored, whichever of its files is removed. Its last file takes the version and its findings along, and each file that is restored brings
// them back. Data: two wheels of a few hundred bytes.
func TestR_VULN_011_ARemovedFileLeavesTheFindingOfAStoredVersion(t *testing.T) {
	e := newEnvSeeded(t, func(st *testenv.Stack) {
		st.Repository("pypi-local", "local", "pypi", `{"local":{"autoClaim":false}}`)
	}, "all")
	const name, repo = "acme-lib", "pypi-local"
	e.setComplete("PyPI", true)
	e.addAdvisory("PyPI", "GHSA-aaaa-aaaa-0540", "", "vulnerability", "high")
	e.addAffected("PyPI", "GHSA-aaaa-aaaa-0540", 0, name, everyVersionRange, nil, true, nil)
	e.uploadWheel(repo, name, "1.0.1", "")
	e.uploadWheel(repo, name, "1.0.1", "-1")
	e.triage(repo, name, "1.0.1", "confirmed", "blocked")
	wheel := func(build string) string { return "packages/" + name + "/acme_lib-1.0.1" + build + "-py3-none-any.whl" }
	remove := func(build string) {
		t.Helper()
		if a := e.st.Do(e.rep, http.MethodDelete, "/files/it/"+repo+"/"+wheel(build), e.adm, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the deletion of the wheel %q: %d %s", build, a.Status, a.Body)
		}
	}
	blocked := func(when string) {
		t.Helper()
		if got := e.status(repo, name, "1.0.1"); got != "blocked" {
			t.Errorf("%s the finding is %q, want blocked", when, got)
		}
		a := e.st.Do(e.rep, http.MethodGet, "/api/pypi/it/"+repo+"/"+wheel("-1"), e.adm, nil)
		if a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "vulnerability_blocked") {
			t.Errorf("%s the stored wheel answers %d, want 403 vulnerability_blocked", when, a.Status)
		}
	}
	remove("")
	blocked("beside a removed file")
	if got, want := e.history(repo, name, "1.0.1"), "detected,status_changed,status_changed"; got != want {
		t.Errorf("the history is %q, want %q", got, want)
	}

	remove("-1")
	if got := e.st.Text(`SELECT status || ' ' || resolved_reason FROM vuln_finding WHERE package_name = $1`, name); got != "resolved version_removed" {
		t.Errorf("the finding of the removed version is %q, want resolved version_removed", got)
	}
	operation := e.st.Text(`SELECT i.trash_operation::text FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`, repo, wheel("-1"))
	if a := e.st.Do(e.rep, http.MethodPost, "/api/v1/trash-can/restorations", e.adm, map[string]any{"operationId": operation}); a.Status != http.StatusOK {
		t.Fatalf("the restore: %d %s", a.Status, a.Body)
	}
	blocked("restored")
}

// TestR_VULN_011_AFindingEndsWithItsVersionsRow: after a removal the findings of the versions whose row is in the trash can or deleted are
// resolved; those of a stored version and one resolved before keep what they say. Data: four versions, one advisory row.
func TestR_VULN_011_AFindingEndsWithItsVersionsRow(t *testing.T) {
	e := newEnv(t)
	svc, db := e.serviceDB(evaluate.Options{}, nil)
	const name = "quader-test-row"
	e.setComplete("npm", true)
	e.addAdvisory("npm", "GHSA-aaaa-aaaa-0541", "", "vulnerability", "high")
	e.addAffected("npm", "GHSA-aaaa-aaaa-0541", 0, name, everyVersionRange, nil, true, nil)
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0", "1.3.0"} {
		e.addVersion("npm-vendor", name, v)
	}
	e.rescan("npm-vendor")
	id := func(version string) int64 {
		return e.st.Number(`SELECT pv.id FROM package_versions pv JOIN packages p ON p.id = pv.package_id WHERE p.name = $1 AND pv.version = $2`, name, version)
	}
	stored, trashed, deleted, before := id("1.0.0"), id("1.1.0"), id("1.2.0"), id("1.3.0")
	e.st.Exec(`UPDATE vuln_finding SET status = 'resolved', status_before_resolution = 'needs_triage', resolved_reason = 'no_longer_affected', resolved_at = now()
		WHERE version_id = $1`, before)

	e.removal(svc, db, []int64{stored, trashed, deleted, before}, `WITH t AS (UPDATE package_versions SET trashed_at = now() WHERE id = $1)
		DELETE FROM package_versions WHERE id = ANY($2)`, trashed, []int64{deleted, before})
	got := e.st.Text(`SELECT string_agg(version || ' ' || status || COALESCE(' ' || resolved_reason, ''), ', ' ORDER BY version) FROM vuln_finding WHERE package_name = $1`, name)
	if want := "1.0.0 needs_triage, 1.1.0 resolved version_removed, 1.2.0 resolved version_removed, 1.3.0 resolved no_longer_affected"; got != want {
		t.Errorf("the findings are\n %s\nwant\n %s", got, want)
	}
}

// removal is a removing transaction of the versions in which the format's hook runs the statement.
func (e *env) removal(svc *evaluate.Service, db *postgres.DB, versions []int64, statement string, args ...any) {
	e.t.Helper()
	ctx := context.Background()
	if err := db.InTx(ctx, func(tx meta.Tx) error {
		resolve, err := svc.VersionsRemoving(ctx, tx, versions)
		if err != nil {
			return err
		}
		if resolve == nil {
			return errors.New("the versions have no open finding")
		}
		raw, _ := postgres.Unwrap(tx)
		if _, err := raw.Exec(ctx, statement, args...); err != nil {
			return err
		}
		return resolve(ctx)
	}); err != nil {
		e.t.Fatal(err)
	}
}
