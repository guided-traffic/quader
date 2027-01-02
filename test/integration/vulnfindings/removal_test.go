//go:build integration

package vulnfindings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/formats/pypi"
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

// TestR_VULN_011_TheLinkOfAFindingMovesOnlyToAStoredVersion: a job whose version goes to the trash can and is published again while it runs
// leaves the finding with the stored version, whose download stays blocked, also once the older row is purged. So does a refresh that waits
// for the transaction that replaces the row or brings an older one back. A publish or a restore that waits for a triage of the finding links
// it to the version it stores; a commit that does not hold the package leaves the link. Data: four wheels and a tarball of a few hundred
// bytes, seven advisory rows, seven version rows.
func TestR_VULN_011_TheLinkOfAFindingMovesOnlyToAStoredVersion(t *testing.T) {
	const repo = "pypi-local"
	e := newEnvSeeded(t, func(st *testenv.Stack) {
		st.Repository(repo, "local", "pypi", `{"local":{"autoClaim":false}}`)
	}, "all")
	e.setComplete("PyPI", true)
	rows := func(e *env, name string) string {
		return e.st.Text(`SELECT f.status || CASE WHEN v.id IS NULL THEN ', no row' WHEN v.trashed_at IS NULL THEN ', the stored row' ELSE ', a row in the trash can' END
			FROM vuln_finding f LEFT JOIN package_versions v ON v.id = f.version_id WHERE f.package_name = $1`, name)
	}

	for _, c := range []struct{ when, name, advisory, trashedAt, publishedAt string }{
		{"the finding read before the publish", "acme-before", "GHSA-aaaa-aaaa-0543", "VulnFindingsOfRepoNames", "VulnAffectedForNames"},
		{"the finding read after the publish", "acme-after", "GHSA-aaaa-aaaa-0544", "VulnFindingsOfRepoNames", "VulnFindingsOfRepoNames"},
	} {
		t.Run("R_VULN_011 a job beside a publish, "+c.when, func(t *testing.T) {
			e := e.at(t)
			e.addAdvisory("PyPI", c.advisory, "", "vulnerability", "high")
			e.addAffected("PyPI", c.advisory, 0, c.name, everyVersionRange, nil, true, nil)
			e.uploadWheel(repo, c.name, "1.0.1", "")
			e.triage(repo, c.name, "1.0.1", "confirmed", "blocked")
			file := "packages/" + c.name + "/" + strings.ReplaceAll(c.name, "-", "_") + "-1.0.1-py3-none-any.whl"
			blocked := func(when string) {
				t.Helper()
				if got := rows(e, c.name); got != "blocked, the stored row" {
					t.Errorf("%s the finding is %q, want blocked, the stored row", when, got)
				}
				a := e.st.Do(e.rep, http.MethodGet, "/api/pypi/it/"+repo+"/"+file, e.adm, nil)
				if a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "vulnerability_blocked") {
					t.Errorf("%s the download answers %d, want 403 vulnerability_blocked", when, a.Status)
				}
			}
			tr := &atStatement{}
			tr.before(c.trashedAt, func() {
				if a := e.st.Do(e.rep, http.MethodDelete, "/files/it/"+repo+"/"+file, e.adm, nil); a.Status != http.StatusNoContent {
					t.Errorf("the deletion of the wheel: %d %s", a.Status, a.Body)
				}
			})
			tr.before(c.publishedAt, func() { e.uploadWheel(repo, c.name, "1.0.1", "") })
			svc, _ := e.serviceDB(evaluate.Options{Ecosystems: []evaluate.Ecosystem{{Name: "PyPI", Formats: []string{"pypi"}, Adapter: pypi.New()}}}, tr)
			args, err := json.Marshal(vuln.RescanArgs{Repository: repo, RepositoryID: e.st.Number(`SELECT id FROM repositories WHERE key = $1`, repo)})
			if err != nil {
				t.Fatal(err)
			}
			if err := svc.RunRescan(t.Context(), &fakeRun{}, args); err != nil {
				t.Fatal(err)
			}
			if left := tr.left(); left != 0 {
				t.Fatalf("%d of the steps beside the job did not run", left)
			}
			blocked("after the job")
			operation := e.st.Text(`SELECT i.trash_operation::text FROM items i JOIN repositories r ON r.id = i.repo_id
				WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NOT NULL`, repo, file)
			if a := e.st.Do(e.rep, http.MethodDelete, "/api/v1/trash-can/items?operationId="+operation, e.adm, nil); a.Status != http.StatusNoContent {
				t.Fatalf("the purge: %d %s", a.Status, a.Body)
			}
			blocked("after the purge of the older row")
		})
	}

	for _, c := range []struct{ by, name, advisory, stored string }{
		{
			"publish", "quader-test-replaced", "GHSA-aaaa-aaaa-0545",
			`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease)
				SELECT package_id, version, display_version, sort_key, prerelease FROM package_versions WHERE id = $1 RETURNING id`,
		},
		{
			"restore of an older row", "quader-test-brought-back", "GHSA-aaaa-aaaa-0547",
			`UPDATE package_versions v SET trashed_at = NULL FROM package_versions x WHERE x.id = $1 AND v.package_id = x.package_id AND v.id <> x.id RETURNING v.id`,
		},
	} {
		t.Run("R_VULN_011 a refresh that waits for a "+c.by, func(t *testing.T) {
			e := e.at(t)
			_, db := e.serviceDB(evaluate.Options{}, nil)
			e.addVersion("npm-vendor", c.name, "1.0.0")
			e.addAdvisory("npm", c.advisory, "", "vulnerability", "high")
			e.addAffected("npm", c.advisory, 0, c.name, everyVersionRange, nil, true, nil)
			if c.by != "publish" {
				e.st.Exec(`UPDATE package_versions v SET trashed_at = now() FROM packages p WHERE p.id = v.package_id AND p.name = $1`, c.name)
				e.addVersion("npm-vendor", c.name, "1.0.0")
			}
			e.rescan("npm-vendor")
			const of = ` FROM vuln_finding WHERE package_name = $1`
			id, linked, pkg := e.st.Text(`SELECT id::text`+of, c.name), e.st.Number(`SELECT version_id`+of, c.name), e.st.Number(`SELECT package_id`+of, c.name)
			read := e.st.Number(`SELECT revision`+of, c.name)
			e.whileOpenTx(db, func(ctx context.Context, tx meta.Tx) error {
				raw, _ := postgres.Unwrap(tx)
				if _, err := raw.Exec(ctx, `UPDATE package_versions SET trashed_at = now() WHERE id = $1`, linked); err != nil {
					return err
				}
				_, err := raw.Exec(ctx, `WITH s AS (`+c.stored+`) UPDATE vuln_finding SET version_id = (SELECT id FROM s), revision = revision + 1
					WHERE id = $2::text::uuid`, linked, id)
				return err
			}, `-- name: VulnRefreshFinding :`, func() {
				if err := db.InTx(context.Background(), func(tx meta.Tx) error {
					ev, err := store.EvalOf(tx)
					if err != nil {
						return err
					}
					return ev.RefreshFinding(context.Background(), id, read, store.NewFinding{Kind: "vulnerability", Severity: "critical", CVSS: store.NoScore, PackageID: pkg, VersionID: linked})
				}); err != nil {
					t.Error(err)
				}
			})
			if got := rows(e, c.name); got != "needs_triage, the stored row" {
				t.Errorf("the finding is %q, want needs_triage, the stored row", got)
			}
			if got := e.st.Text(`SELECT severity`+of, c.name); got != "critical" {
				t.Errorf("the finding's severity is %q, want the refresh's critical", got)
			}
		})
	}

	// An open finding without a link, which a person triages while the version is committed: the commit's refresh waits for the triage.
	const npm, plain = "npm-vendor", "quader-test-link-plain"
	e.addAdvisory("npm", "GHSA-aaaa-aaaa-0549", "", "vulnerability", "high")
	e.addAffected("npm", "GHSA-aaaa-aaaa-0549", 0, plain, everyVersionRange, nil, true, nil)
	wheel := func(name string) string {
		return "packages/" + name + "/" + strings.ReplaceAll(name, "-", "_") + "-1.0.1-py3-none-any.whl"
	}
	for i, c := range []struct {
		by, name, want string
		commit         func(e *env, name string)
	}{
		{"publish", "acme-link-publish", "blocked, the stored row", func(e *env, name string) { e.uploadWheel(repo, name, "1.0.1", "") }},
		{"restore", "acme-link-restore", "blocked, the stored row", func(e *env, name string) {
			operation := e.st.Text(`SELECT trash_operation::text FROM items WHERE path = $1 AND trashed_at IS NOT NULL`, wheel(name))
			if a := e.st.Do(e.rep, http.MethodPost, "/api/v1/trash-can/restorations", e.adm, map[string]any{"operationId": operation}); a.Status != http.StatusOK {
				e.t.Errorf("the restore: %d %s", a.Status, a.Body)
			}
		}},
		{"commit that does not hold the package", plain, "blocked, no row", func(e *env, name string) {
			svc, db := e.serviceDB(evaluate.Options{}, nil)
			e.commit(svc, db, npm, name, "1.0.0")
		}},
	} {
		t.Run("R_VULN_011 a triage beside a "+c.by, func(t *testing.T) {
			e := e.at(t)
			_, db := e.serviceDB(evaluate.Options{}, nil)
			if c.name == plain {
				e.publish(npm, c.name, "1.0.0")
			} else {
				advisory := fmt.Sprintf("GHSA-aaaa-aaaa-155%d", 7+i)
				e.addAdvisory("PyPI", advisory, "", "vulnerability", "high")
				e.addAffected("PyPI", advisory, 0, c.name, everyVersionRange, nil, true, nil)
				e.uploadWheel(repo, c.name, "1.0.1", "")
				if a := e.st.Do(e.rep, http.MethodDelete, "/files/it/"+repo+"/"+wheel(c.name), e.adm, nil); a.Status != http.StatusNoContent {
					t.Fatalf("the deletion of the wheel: %d %s", a.Status, a.Body)
				}
			}
			e.st.Exec(`UPDATE vuln_finding SET status = 'needs_triage', status_before_resolution = NULL, resolved_reason = NULL, resolved_at = NULL,
				version_id = NULL, package_id = NULL WHERE package_name = $1`, c.name)
			e.whileOpenTx(db, func(ctx context.Context, tx meta.Tx) error {
				raw, _ := postgres.Unwrap(tx)
				_, err := raw.Exec(ctx, `UPDATE vuln_finding SET status = 'blocked', revision = revision + 1 WHERE package_name = $1`, c.name)
				return err
			}, `-- name: VulnRefreshFinding :`, func() { c.commit(e, c.name) })
			if got := rows(e, c.name); got != c.want {
				t.Errorf("the finding is %q, want %s", got, c.want)
			}
		})
	}
}

// TestR_VULN_011_AJobLooksOnceMoreAtTheFindingsItWrote: a finding a job opens again or inserts while its version goes to the trash can ends
// resolved with the version, by a look after the job's commit that waits at the package's row. A restore or a publish of the version that is
// open meanwhile keeps the finding open, linked to the stored row. A job that wrote no such finding looks at nothing. Data: five version
// rows, one advisory with an entry each.
func TestR_VULN_011_AJobLooksOnceMoreAtTheFindingsItWrote(t *testing.T) {
	e := newEnvRole(t, "web")
	const advisory, repo = "GHSA-aaaa-aaaa-0546", "npm-vendor"
	e.addAdvisory("npm", advisory, "", "vulnerability", "high")
	removing, db := e.serviceDB(evaluate.Options{}, nil)
	version := func(e *env, name string) int64 {
		e.addAffected("npm", advisory, int(e.st.Number(`SELECT count(*) FROM vuln_affected`)), name, everyVersionRange, nil, true, nil)
		e.addVersion(repo, name, "1.0.0")
		return e.st.Number(`SELECT v.id FROM package_versions v JOIN packages p ON p.id = v.package_id WHERE p.name = $1`, name)
	}
	rescan := func(e *env, tr pgx.QueryTracer) {
		e.t.Helper()
		svc, _ := e.serviceDB(evaluate.Options{}, tr)
		args, err := json.Marshal(vuln.RescanArgs{Repository: repo, RepositoryID: e.st.Number(`SELECT id FROM repositories WHERE key = $1`, repo)})
		if err != nil {
			e.t.Error(err)
			return
		}
		if err := svc.RunRescan(context.Background(), &fakeRun{}, args); err != nil {
			e.t.Error(err)
		}
	}
	is := func(e *env, name, want, history string) {
		e.t.Helper()
		if got := e.st.Text(`SELECT f.status || COALESCE(' ' || f.resolved_reason, '') || CASE WHEN v.trashed_at IS NULL THEN ', the stored row' ELSE ', a row in the trash can' END
			FROM vuln_finding f JOIN package_versions v ON v.id = f.version_id WHERE f.package_name = $1`, name); got != want {
			e.t.Errorf("the finding is %q, want %q", got, want)
		}
		if got := e.history(repo, name, "1.0.0"); got != history {
			e.t.Errorf("the history is %q, want %q", got, history)
		}
	}
	// resolvedFinding is a finding of the version whose advisory stopped naming it, which the next job opens again.
	resolvedFinding := func(e *env, name string) int64 {
		id := version(e, name)
		rescan(e, nil)
		e.st.Exec(`UPDATE vuln_finding SET status = 'resolved', status_before_resolution = 'needs_triage', resolved_reason = 'no_longer_affected', resolved_at = now() WHERE version_id = $1`, id)
		return id
	}
	trash := func(e *env, id int64) {
		e.removal(removing, db, []int64{id}, lockPackage, `UPDATE package_versions SET trashed_at = now() WHERE id = $1`, id)
	}

	t.Run("R_VULN_011 opened again beside a move to the trash can", func(t *testing.T) {
		e := e.at(t)
		const name = "quader-test-look-open"
		id := resolvedFinding(e, name)
		tr := &atStatement{}
		tr.before("VulnRefreshFinding", func() { trash(e, id) })
		rescan(e, tr)
		is(e, name, "resolved version_removed, a row in the trash can", "detected,redetected,resolved")
	})

	t.Run("R_VULN_011 inserted while a move to the trash can holds the package", func(t *testing.T) {
		e := e.at(t)
		const name = "quader-test-look-insert"
		id := version(e, name)
		e.whileOpenTx(db, func(ctx context.Context, tx meta.Tx) error {
			raw, _ := postgres.Unwrap(tx)
			if _, err := raw.Exec(ctx, lockPackage, id); err != nil {
				return err
			}
			_, err := raw.Exec(ctx, `UPDATE package_versions SET trashed_at = now() WHERE id = $1`, id)
			return err
		}, `-- name: VulnInsertFinding :`, func() { rescan(e, nil) })
		is(e, name, "resolved version_removed, a row in the trash can", "detected,resolved")
	})

	for _, c := range []struct{ by, name, row, link string }{
		{"a restore", "quader-test-look-restore", `UPDATE package_versions SET trashed_at = NULL WHERE id = $1`, `SELECT 1 WHERE $1::bigint > 0`},
		{
			"a publish", "quader-test-look-publish",
			`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease)
				SELECT package_id, version, display_version, sort_key, prerelease FROM package_versions WHERE id = $1`,
			`UPDATE vuln_finding SET version_id = (SELECT max(n.id) FROM package_versions n JOIN package_versions v ON v.package_id = n.package_id WHERE v.id = $1)
				WHERE version_id = $1`,
		},
	} {
		t.Run("R_VULN_011 opened again beside "+c.by+" after the move", func(t *testing.T) {
			e := e.at(t)
			id := resolvedFinding(e, c.name)
			looks, held, ended := make(chan struct{}), make(chan struct{}), make(chan struct{})
			tr := &atStatement{}
			tr.before("VulnRefreshFinding", func() { trash(e, id) })
			tr.before("LockPackagesOfNames", func() {
				close(looks)
				select {
				case <-held:
				case <-t.Context().Done():
				}
			})
			go func() { defer close(ended); rescan(e, tr) }()
			select {
			case <-looks:
			case <-ended:
				t.Fatal("the job ended and looked at nothing again")
			}
			if err := db.InTx(t.Context(), func(tx meta.Tx) error {
				raw, _ := postgres.Unwrap(tx)
				var pid int64
				if err := raw.QueryRow(t.Context(), `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
					return err
				}
				if _, err := raw.Exec(t.Context(), lockPackage, id); err != nil {
					return err
				}
				if _, err := raw.Exec(t.Context(), c.row, id); err != nil {
					return err
				}
				if _, err := raw.Exec(t.Context(), c.link, id); err != nil {
					return err
				}
				close(held)
				e.waitsFor(pid, `-- name: LockPackagesOfNames :`)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			<-ended
			is(e, c.name, "needs_triage, the stored row", "detected,redetected")
		})
	}

	t.Run("R_VULN_011 a job that opens and inserts nothing", func(t *testing.T) {
		e, tr := e.at(t), &stmtCounter{}
		rescan(e, tr)
		if n := len(slices.DeleteFunc(tr.statements(), func(sql string) bool { return !strings.Contains(sql, "-- name: LockPackagesOfNames :") })); n != 0 {
			t.Errorf("the job looked %d times, want none", n)
		}
	})
}

// atStatement is a tracer that runs steps before the traced pool sends a statement for the first time.
type atStatement struct {
	steps []struct {
		statement string
		step      func()
	}
}

// before adds a step to run before the named statement, after the steps added for it earlier.
func (a *atStatement) before(statement string, step func()) {
	a.steps = append(a.steps, struct {
		statement string
		step      func()
	}{"-- name: " + statement + " :", step})
}

// left is the number of steps that have not run.
func (a *atStatement) left() int { return len(a.steps) }

func (a *atStatement) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	for len(a.steps) > 0 && strings.Contains(d.SQL, a.steps[0].statement) {
		step := a.steps[0].step
		a.steps = a.steps[1:]
		step()
	}
	return ctx
}

func (*atStatement) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// lockPackage takes the row of a version's package, which a removal holds before it writes the version.
const lockPackage = `SELECT id FROM packages WHERE id = (SELECT package_id FROM package_versions WHERE id = $1) FOR UPDATE`

// whileOpen runs removal beside a transaction in which the evaluation has written and which commits once a statement that holds the text
// waits for it: the removal's, whatever job of the replica waits beside it.
func (e *env) whileOpen(db *postgres.DB, evaluation func(context.Context, *store.Eval) error, statement string, removal func()) {
	e.t.Helper()
	e.whileOpenTx(db, func(ctx context.Context, tx meta.Tx) error {
		ev, err := store.EvalOf(tx)
		if err != nil {
			return err
		}
		return evaluation(ctx, ev)
	}, statement, removal)
}

// whileOpenTx is whileOpen for a transaction that writes other rows than findings: beside runs beside it, and waits at the statement.
func (e *env) whileOpenTx(db *postgres.DB, write func(context.Context, meta.Tx) error, statement string, beside func()) {
	e.t.Helper()
	ctx, done := e.t.Context(), make(chan struct{})
	started := false
	if err := db.InTx(ctx, func(tx meta.Tx) error {
		if err := write(ctx, tx); err != nil {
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
		go func() { defer close(done); beside() }()
		e.waitsFor(pid, statement)
		return nil
	}); err != nil {
		e.t.Fatal(err)
	}
	<-done
}

// waitsFor returns once a statement that holds the text waits for the connection of the pid.
func (e *env) waitsFor(pid int64, statement string) {
	e.t.Helper()
	testenv.WaitFor(e.t, "the other transaction waits at "+statement, 20*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM pg_stat_activity WHERE $1::bigint = ANY(pg_blocking_pids(pid)) AND strpos(query, $2) > 0`, pid, statement) > 0
	})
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
