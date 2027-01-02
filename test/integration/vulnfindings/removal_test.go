//go:build integration

package vulnfindings

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
	"github.com/guided-traffic/quader/internal/vuln/store"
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

	e.removal(svc, db, []int64{stored, trashed, deleted, before}, "", `WITH t AS (UPDATE package_versions SET trashed_at = now() WHERE id = $1)
		DELETE FROM package_versions WHERE id = ANY($2)`, trashed, []int64{deleted, before})
	got := e.st.Text(`SELECT string_agg(version || ' ' || status || COALESCE(' ' || resolved_reason, ''), ', ' ORDER BY version) FROM vuln_finding WHERE package_name = $1`, name)
	if want := "1.0.0 needs_triage, 1.1.0 resolved version_removed, 1.2.0 resolved version_removed, 1.3.0 resolved no_longer_affected"; got != want {
		t.Errorf("the findings are\n %s\nwant\n %s", got, want)
	}
}

// TestR_VULN_011_AFindingDetectedAgainWhileItsVersionIsDeletedEndsResolved: a finding the evaluation writes in a transaction that is open
// while its version is removed ends with the removal: one it opens again, and one it inserts, for a version that goes to the trash can and
// for one that is deleted, there through the item store, whose delete waits for the insert at the package's row. Data: three versions, one
// finding each, one wheel of a few hundred bytes; under a second past the stack.
func TestR_VULN_011_AFindingDetectedAgainWhileItsVersionIsDeletedEndsResolved(t *testing.T) {
	e := newEnvSeeded(t, func(st *testenv.Stack) {
		st.Repository("pypi-local", "local", "pypi", `{"local":{"autoClaim":false}}`)
	}, "all")
	svc, db := e.serviceDB(evaluate.Options{}, nil)
	const name, advisory = "quader-test-again", "GHSA-aaaa-aaaa-0542"
	e.addVersion("npm-vendor", name, "1.0.0")
	e.addVersion("npm-vendor", name, "1.1.0")
	version := func(e *env, ecosystem, name, version string) store.NewFinding {
		const of = ` FROM package_versions pv JOIN packages p ON p.id = pv.package_id WHERE p.name = $1 AND pv.version = $2`
		return store.NewFinding{
			ID: store.NewFindingID(), Ecosystem: ecosystem, Name: name, Version: version, AdvisoryID: advisory, Kind: "vulnerability", Severity: "high",
			RepoID: e.st.Number(`SELECT p.repo_id`+of, name, version), PackageID: e.st.Number(`SELECT p.id`+of, name, version), VersionID: e.st.Number(`SELECT pv.id`+of, name, version),
		}
	}
	insert := func(f store.NewFinding) func(context.Context, *store.Eval) error {
		return func(ctx context.Context, ev *store.Eval) error {
			if ok, err := ev.InsertFinding(ctx, f); err != nil || !ok {
				return fmt.Errorf("the finding was inserted: %v, %w", ok, err)
			}
			return nil
		}
	}
	ended := func(e *env, f store.NewFinding) {
		e.t.Helper()
		if got := e.st.Text(`SELECT status || COALESCE(' ' || resolved_reason, '') FROM vuln_finding WHERE id = $1`, f.ID); got != "resolved version_removed" {
			e.t.Errorf("the finding of the removed version is %q, want resolved version_removed", got)
		}
	}

	t.Run("R_VULN_011 opened again beside a delete", func(t *testing.T) {
		e, f := e.at(t), version(e.at(t), "npm", name, "1.0.0")
		if err := db.InTx(t.Context(), func(tx meta.Tx) error {
			ev, err := store.EvalOf(tx)
			if err != nil {
				return err
			}
			return insert(f)(t.Context(), ev)
		}); err != nil {
			t.Fatal(err)
		}
		e.st.Exec(`UPDATE vuln_finding SET status = 'resolved', status_before_resolution = 'needs_triage', resolved_reason = 'no_longer_affected', resolved_at = now() WHERE id = $1`, f.ID)
		e.whileOpen(db, func(ctx context.Context, ev *store.Eval) error {
			was, ok, err := ev.FindingByID(ctx, f.ID)
			if err != nil || !ok {
				return fmt.Errorf("the finding is there: %v, %w", ok, err)
			}
			if ok, err = ev.SetStatus(ctx, f.ID, was.Status, was.Revision, vuln.StatusNeedsTriage); err != nil || !ok {
				return fmt.Errorf("the finding was opened: %v, %w", ok, err)
			}
			return nil
		}, `DELETE FROM package_versions`, func() {
			e.removal(svc, db, []int64{f.VersionID}, lockPackage, `DELETE FROM package_versions WHERE id = $1`, f.VersionID)
		})
		ended(e, f)
	})

	t.Run("R_VULN_011 inserted beside a move to the trash can", func(t *testing.T) {
		e, f := e.at(t), version(e.at(t), "npm", name, "1.1.0")
		e.whileOpen(db, insert(f), `UPDATE package_versions SET trashed_at`, func() {
			// The package's row is the format's hook's to take, after the findings are read.
			e.removal(svc, db, []int64{f.VersionID}, "", `WITH p AS (`+lockPackage+`) UPDATE package_versions SET trashed_at = now() WHERE id = $1 AND package_id IN (SELECT id FROM p)`, f.VersionID)
		})
		ended(e, f)
	})

	t.Run("R_VULN_011 inserted beside a delete of the item store", func(t *testing.T) {
		const name, repo = "acme-purged", "pypi-local"
		e := e.at(t)
		if a := e.st.Do(e.rep, http.MethodPut, "/api/v1/settings/storage", e.adm, map[string]any{
			"capacity": map[string]any{"warnPercent": 80, "limitPercent": 90}, "trash": map[string]any{"enabled": false, "retentionDays": 0},
		}, "If-Match", "*"); a.Status != http.StatusOK {
			t.Fatalf("the trash can is switched off: %d %s", a.Status, a.Body)
		}
		e.uploadWheel(repo, name, "1.0.1", "")
		f := version(e, "PyPI", name, "1.0.1")
		// The request takes the package's row first for the question whose package it is; the item store's own lock of it follows.
		e.whileOpen(db, insert(f), `-- name: LockPackage :`, func() {
			if a := e.st.Do(e.rep, http.MethodDelete, "/files/it/"+repo+"/packages/"+name+"/acme_purged-1.0.1-py3-none-any.whl", e.adm, nil); a.Status != http.StatusNoContent {
				t.Errorf("the deletion of the wheel: %d %s", a.Status, a.Body)
			}
		})
		ended(e, f)
	})
}

// lockPackage takes the row of a version's package, which a removal holds before it writes the version.
const lockPackage = `SELECT id FROM packages WHERE id = (SELECT package_id FROM package_versions WHERE id = $1) FOR UPDATE`

// whileOpen runs removal beside a transaction in which the evaluation has written and which commits once a statement that holds the text
// waits for it: the removal's, whatever job of the replica waits beside it.
func (e *env) whileOpen(db *postgres.DB, evaluation func(context.Context, *store.Eval) error, statement string, removal func()) {
	e.t.Helper()
	ctx, done := e.t.Context(), make(chan struct{})
	started := false
	if err := db.InTx(ctx, func(tx meta.Tx) error {
		ev, err := store.EvalOf(tx)
		if err != nil {
			return err
		}
		if err := evaluation(ctx, ev); err != nil {
			return err
		}
		raw, _ := postgres.Unwrap(tx)
		var pid int64
		if err := raw.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
			return err
		}
		if started {
			return errors.New("the transaction ran a second time")
		}
		started = true
		go func() { defer close(done); removal() }()
		testenv.WaitFor(e.t, "the removal waits for the evaluation at "+statement, 20*time.Second, func() bool {
			return e.st.Number(`SELECT count(*) FROM pg_stat_activity WHERE $1::bigint = ANY(pg_blocking_pids(pid)) AND strpos(query, $2) > 0`, pid, statement) > 0
		})
		return nil
	}); err != nil {
		e.t.Fatal(err)
	}
	<-done
}

// removal is a removing transaction of the versions in which the format's hook runs the statement. lock, with the first version as its
// parameter, runs before the findings are read, as the item store takes the package's row for a delete; "" for none.
func (e *env) removal(svc *evaluate.Service, db *postgres.DB, versions []int64, lock, statement string, args ...any) {
	e.t.Helper()
	ctx := context.Background()
	if err := db.InTx(ctx, func(tx meta.Tx) error {
		raw, _ := postgres.Unwrap(tx)
		if lock != "" {
			if _, err := raw.Exec(ctx, lock, versions[0]); err != nil {
				return err
			}
		}
		resolve, err := svc.VersionsRemoving(ctx, tx, versions)
		if err != nil {
			return err
		}
		if _, err := raw.Exec(ctx, statement, args...); err != nil || resolve == nil {
			return err
		}
		return resolve(ctx)
	}); err != nil {
		e.t.Error(err)
	}
}
