//go:build integration

package vulnfindings

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/formats/apk"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/formats/pypi"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
	"github.com/guided-traffic/quader/internal/vuln/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// ownClaim is a claim index in which the one repository claims every name.
type ownClaim struct {
	repo string
	id   int64
}

func (c ownClaim) ClaimsFor(context.Context, string, string) ([]repository.ClaimMatch, error) {
	return []repository.ClaimMatch{{Repository: c.repo, RepoID: c.id, Scope: repository.ScopeMembers}}, nil
}

func (ownClaim) SharesVirtual(context.Context, string, int64, int64) (bool, error) { return false, nil }

// runRescan runs the rescan of a repository by a service of the test's own, traced, and requires that every step beside it ran.
func (e *env) runRescan(repo string, o evaluate.Options, tr pgx.QueryTracer) {
	e.t.Helper()
	svc, _ := e.serviceDB(o, tr)
	args, err := json.Marshal(vuln.RescanArgs{Repository: repo, RepositoryID: e.st.Number(`SELECT id FROM repositories WHERE key = $1`, repo)})
	if err != nil {
		e.t.Fatal(err)
	}
	if err := svc.RunRescan(e.t.Context(), &fakeRun{}, args); err != nil {
		e.t.Fatal(err)
	}
	if at, ok := tr.(*atStatement); ok && at.left() != 0 {
		e.t.Fatalf("%d of the steps beside the job did not run", at.left())
	}
}

// linked is the status of the package's one finding and the version row it points to.
func (e *env) linked(name string) string {
	e.t.Helper()
	return e.st.Text(`SELECT f.status || COALESCE(' ' || f.resolved_reason, '')
		|| CASE WHEN v.id IS NULL THEN ', no row' WHEN v.trashed_at IS NULL THEN ', the stored row' ELSE ', a row in the trash can' END
		FROM vuln_finding f LEFT JOIN package_versions v ON v.id = f.version_id WHERE f.package_name = $1`, name)
}

// TestR_VULN_011_AJobResolvesOnlyWhatItJudged: a job resolves a finding as it read it, and of the version it evaluated. A version that is
// stored again while the job runs, published, restored or with files of another origin, keeps its finding and its block. An advisory that
// is withdrawn resolves its findings, also where a person changed one meanwhile and where one points to a row in the trash can. A version of
// one's own that a copied file of a remote joins keeps its finding too, whenever the job read it. Data: five apk packages of about 575 bytes,
// six wheels and one npm tarball of a few hundred, about twenty version rows, eleven advisory rows.
func TestR_VULN_011_AJobResolvesOnlyWhatItJudged(t *testing.T) {
	const apkRepo = "apk-local"
	e := newEnvSeeded(t, func(st *testenv.Stack) {
		st.Repository(apkRepo, "local", "apk", `{"vulnerabilities":{"matchPublicAdvisories":"always"}}`)
		st.Repository("pypi-local", "local", "pypi", `{"local":{"autoClaim":false}}`)
		st.Repository("pypi-copies", "local", "pypi", `{"local":{"autoClaim":false}}`)
	}, "web")
	e.setComplete("Alpine", true)
	e.setComplete("PyPI", true)
	e.setComplete("npm", true)
	alpine := evaluate.Options{Ecosystems: []evaluate.Ecosystem{{Name: "Alpine", Formats: []string{"apk"}, Adapter: apk.New(), Keys: evaluate.AlpineKeys}}}

	for i, c := range []struct{ why, removedAt, storedAt, by string }{
		{"published again after the findings were read", "VulnApkVersionFacts", "VulnResolveFindings", "a publish"},
		{"restored after the findings were read", "VulnApkVersionFacts", "VulnResolveFindings", "a restore"},
		{"published again before the findings were read", "VulnFindingsOfRepoNames", "VulnFindingsOfRepoNames", "a publish"},
	} {
		t.Run("R_VULN_011 a version "+c.why, func(t *testing.T) {
			e := e.at(t)
			name, advisory := fmt.Sprintf("qtaresolve%d", i), fmt.Sprintf("ALPINE-CVE-2026-155%d", i)
			e.addAdvisory("Alpine", advisory, "", "vulnerability", "high")
			e.addAffected("Alpine", advisory, 0, "v3.25/"+name, everyVersionRange, nil, true, nil)
			path := "v3.25/main/x86_64/" + name + "-1.0-r0.apk"
			put := func() {
				if a := e.st.Do(e.rep, http.MethodPut, "/api/apk/it/"+apkRepo+"/"+path, e.adm,
					apktest.Build(apktest.Spec{Name: name, Version: "1.0-r0", Arch: "x86_64", Origin: name})); a.Status != http.StatusCreated {
					t.Errorf("the upload: %d %s", a.Status, a.Body)
				}
			}
			put()
			e.triage(apkRepo, name, "1.0-r0", "confirmed", "blocked")
			operation := func() string {
				return e.st.Text(`SELECT trash_operation::text FROM items WHERE path = $1 AND trashed_at IS NOT NULL`, path)
			}
			tr := &atStatement{}
			tr.before(c.removedAt, func() {
				if a := e.st.Do(e.rep, http.MethodDelete, "/files/it/"+apkRepo+"/"+path, e.adm, nil); a.Status != http.StatusNoContent {
					t.Errorf("the deletion: %d %s", a.Status, a.Body)
				}
				if c.by == "a publish" { // a name in the trash can is not published again (formats/alpine.md)
					if a := e.st.Do(e.rep, http.MethodDelete, "/api/v1/trash-can/items?operationId="+operation(), e.adm, nil); a.Status != http.StatusNoContent {
						t.Errorf("the deletion for good: %d %s", a.Status, a.Body)
					}
				}
			})
			tr.before(c.storedAt, func() {
				if c.by == "a publish" {
					put()
					return
				}
				if a := e.st.Do(e.rep, http.MethodPost, "/api/v1/trash-can/restorations", e.adm, map[string]any{"operationId": operation()}); a.Status != http.StatusOK {
					t.Errorf("the restore: %d %s", a.Status, a.Body)
				}
			})
			e.runRescan(apkRepo, alpine, tr)
			if got := e.linked(name); got != "blocked, the stored row" {
				t.Errorf("after the job the finding is %q, want blocked, the stored row", got)
			}
			if a := e.st.Do(e.rep, http.MethodGet, "/api/apk/it/"+apkRepo+"/"+path, e.adm, nil); a.Status != http.StatusForbidden ||
				!strings.Contains(string(a.Body), "vulnerability_blocked") {
				t.Errorf("after the job the download answers %d, want 403 vulnerability_blocked", a.Status)
			}
		})
	}

	// seeded is an npm version of a name of its own with one finding, whose advisory is withdrawn afterwards where the case says so.
	seeded := func(e *env, repo, name, advisory string) (version int64) {
		e.addAdvisory("npm", advisory, "", "vulnerability", "high")
		e.addAffected("npm", advisory, 0, name, everyVersionRange, nil, true, nil)
		e.addVersion(repo, name, "1.0.0")
		e.runRescan(repo, evaluate.Options{}, nil)
		return e.st.Number(`SELECT version_id FROM vuln_finding WHERE package_name = $1`, name)
	}
	withdraw := func(e *env, advisory string) {
		e.st.Exec(`UPDATE vuln_advisory SET withdrawn = now(), modified = now() + interval '1 hour' WHERE id = $1`, advisory)
	}
	// republished replaces the version's row by a new one, marked fetched or not, and links the finding to it, as a commit hook does.
	republished := func(e *env, version int64, fetched bool) {
		e.st.Exec(`UPDATE package_versions SET trashed_at = now() WHERE id = $1`, version)
		e.st.Exec(`WITH v AS (INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease, upstream, fetched)
			SELECT package_id, version, display_version, sort_key, prerelease, $2, $2 FROM package_versions WHERE id = $1 RETURNING id)
			UPDATE vuln_finding SET version_id = (SELECT id FROM v), revision = revision + 1 WHERE version_id = $1`, version, fetched)
	}

	t.Run("R_VULN_011 a version whose row now holds fetched files", func(t *testing.T) {
		e := e.at(t)
		const name, repo = "quader-test-resolve-scope", "npm-local"
		version := seeded(e, repo, name, "GHSA-aaaa-aaaa-1550")
		e.st.Exec(`UPDATE vuln_finding SET status = 'blocked' WHERE package_name = $1`, name)
		tr := &atStatement{}
		tr.before("VulnFindingsOfRepoNames", func() { republished(e, version, true) })
		e.runRescan(repo, evaluate.Options{Claims: ownClaim{"it/" + repo, e.st.Number(`SELECT id FROM repositories WHERE key = $1`, repo)}}, tr)
		if got := e.linked(name); got != "blocked, the stored row" {
			t.Errorf("after the job the finding is %q, want blocked, the stored row", got)
		}
	})

	// joined is an own wheel under a blocked finding and a fetched wheel of its version in another repository; the returned function copies it.
	const own = "pypi-local"
	joined := func(e *env, name, advisory string) (copied func()) {
		e.addAdvisory("PyPI", advisory, "", "vulnerability", "high")
		e.addAffected("PyPI", advisory, 0, name, everyVersionRange, nil, true, nil)
		e.uploadWheel(own, name, "1.0.1", "")
		e.triage(own, name, "1.0.1", "confirmed", "blocked")
		e.uploadWheel("pypi-copies", name, "1.0.1", "-1")
		e.st.Exec(`UPDATE package_versions v SET arrived_by = 'copy', upstream = true, fetched = true FROM packages p JOIN repositories r ON r.id = p.repo_id
			WHERE p.id = v.package_id AND r.key = 'pypi-copies' AND p.name = $1`, name)
		return func() {
			if a := e.st.Do(e.rep, http.MethodPost, "/api/v1/projects/it/repositories/pypi-copies/packages/"+name+"/versions/1.0.1/copy", e.adm,
				map[string]any{"target": "it/" + own}); a.Status != http.StatusOK {
				e.t.Errorf("the copy: %d %s", a.Status, a.Body)
			}
		}
	}
	blockedJoined := func(e *env, name string) {
		e.t.Helper()
		if got := e.st.Text(`SELECT f.status || COALESCE(' ' || f.resolved_reason, '') || CASE WHEN v.fetched THEN ', fetched files' ELSE '' END FROM vuln_finding f
			JOIN repositories r ON r.id = f.repo_id JOIN package_versions v ON v.id = f.version_id WHERE r.key = $1 AND f.package_name = $2`, own, name); got != "blocked, fetched files" {
			e.t.Errorf("the finding is %q, want blocked, of a version with fetched files", got)
		}
		file := strings.ReplaceAll(name, "-", "_") + "-1.0.1-1-py3-none-any.whl"
		if a := e.st.Do(e.rep, http.MethodGet, "/api/pypi/it/"+own+"/packages/"+name+"/"+file, e.adm, nil); a.Status != http.StatusForbidden ||
			!strings.Contains(string(a.Body), "vulnerability_blocked") {
			e.t.Errorf("the download of the copied wheel answers %d, want 403 vulnerability_blocked", a.Status)
		}
	}
	for _, c := range []struct{ when, name, advisory, at string }{
		{"before the findings were read", "acme-joined-before", "GHSA-aaaa-aaaa-1561", "VulnFindingsOfRepoNames"},
		{"after the findings were read", "acme-joined-after", "GHSA-aaaa-aaaa-1562", "VulnResolveFindings"},
	} {
		t.Run("R_VULN_011 a version a copied file joins "+c.when, func(t *testing.T) {
			e := e.at(t)
			tr := &atStatement{}
			tr.before(c.at, joined(e, c.name, c.advisory))
			e.runRescan(own, evaluate.Options{
				Ecosystems: []evaluate.Ecosystem{{Name: "PyPI", Formats: []string{"pypi"}, Adapter: pypi.New()}},
				Claims:     ownClaim{"it/" + own, e.st.Number(`SELECT id FROM repositories WHERE key = $1`, own)},
			}, tr)
			blockedJoined(e, c.name)
		})
	}

	t.Run("R_VULN_011 a version a copied file joins while the finding is resolved", func(t *testing.T) {
		e := e.at(t)
		const name = "acme-joined-wait"
		copied := joined(e, name, "GHSA-aaaa-aaaa-1563")
		_, db := e.serviceDB(evaluate.Options{}, nil)
		of := ` FROM vuln_finding f JOIN repositories r ON r.id = f.repo_id WHERE r.key = $1 AND f.package_name = $2`
		read := store.ReadFinding{ID: e.st.Text(`SELECT f.id::text`+of, own, name), Revision: e.st.Number(`SELECT f.revision`+of, own, name)}
		v := store.StoredVersion{VersionID: e.st.Number(`SELECT f.version_id`+of, own, name)}
		e.whileOpen(db, func(ctx context.Context, ev *store.Eval) error {
			done, err := ev.Resolve(ctx, []store.ReadFinding{read}, v, vuln.ResolvedNoLongerAffected)
			if err == nil && len(done) != 1 {
				err = fmt.Errorf("%d findings resolved, want 1", len(done))
			}
			return err
		}, `-- name: VulnRaiseOpenFindings :`, copied)
		blockedJoined(e, name)
	})

	t.Run("R_VULN_011 a withdrawn advisory, nothing beside the job", func(t *testing.T) {
		e := e.at(t)
		const name, repo = "quader-test-resolve-plain", "npm-vendor"
		seeded(e, repo, name, "GHSA-aaaa-aaaa-1551")
		withdraw(e, "GHSA-aaaa-aaaa-1551")
		tr := &stmtCounter{}
		e.runRescan(repo, evaluate.Options{}, tr)
		if got := e.linked(name); got != "resolved advisory_withdrawn, the stored row" {
			t.Errorf("after the job the finding is %q, want resolved", got)
		}
		count := map[string]int{}
		for _, sql := range tr.statements() {
			for _, s := range []string{"VulnStoredVersions", "VulnFindingsOfRepoNames", "VulnFindingByID", "VulnResolveFindings"} {
				if strings.Contains(sql, "-- name: "+s+" :") {
					count[s]++
				}
			}
		}
		if count["VulnStoredVersions"] != 1 || count["VulnFindingsOfRepoNames"] != 1 || count["VulnFindingByID"] != 0 || count["VulnResolveFindings"] != 1 {
			t.Errorf("the job ran %v, want each read and the resolve once, of %d statements", count, len(tr.statements()))
		}
		t.Logf("%d statements", len(tr.statements()))
	})

	t.Run("R_VULN_011 a withdrawn advisory beside a triage", func(t *testing.T) {
		e := e.at(t)
		const name, repo = "quader-test-resolve-triage", "npm-vendor"
		seeded(e, repo, name, "GHSA-aaaa-aaaa-1552")
		withdraw(e, "GHSA-aaaa-aaaa-1552")
		tr := &atStatement{}
		tr.before("VulnResolveFindings", func() { e.triage(repo, name, "1.0.0", "confirmed") })
		e.runRescan(repo, evaluate.Options{}, tr)
		if got, h := e.linked(name), e.history(repo, name, "1.0.0"); got != "resolved advisory_withdrawn, the stored row" || h != "detected,status_changed,resolved" {
			t.Errorf("after the job the finding is %q with the history %q, want resolved after the triage", got, h)
		}
	})

	t.Run("R_VULN_011 a withdrawn advisory, the finding with a row in the trash can", func(t *testing.T) {
		e := e.at(t)
		const name, repo = "quader-test-resolve-trash", "npm-vendor"
		version := seeded(e, repo, name, "GHSA-aaaa-aaaa-1553")
		withdraw(e, "GHSA-aaaa-aaaa-1553")
		republished(e, version, false)
		e.st.Exec(`UPDATE vuln_finding SET version_id = $2 WHERE package_name = $1`, name, version)
		e.runRescan(repo, evaluate.Options{}, nil)
		if got := e.linked(name); got != "resolved advisory_withdrawn, a row in the trash can" {
			t.Errorf("after the job the finding is %q, want resolved", got)
		}
	})

	t.Run("R_VULN_011 a commit whose advisory is withdrawn beside a triage", func(t *testing.T) {
		e := e.at(t)
		const name, repo, advisory = "quader-test-resolve-commit", "npm-vendor", "GHSA-aaaa-aaaa-1554"
		e.addAdvisory("npm", advisory, "", "vulnerability", "high")
		e.addAffected("npm", advisory, 0, name, everyVersionRange, nil, true, nil)
		e.publish(repo, name, "1.0.0")
		withdraw(e, advisory)
		tr := &atStatement{}
		tr.before("VulnResolveFindings", func() { e.triage(repo, name, "1.0.0", "confirmed") })
		svc, db := e.serviceDB(evaluate.Options{}, tr)
		e.commit(svc, db, repo, name, "1.0.0")
		if got, h := e.linked(name), e.history(repo, name, "1.0.0"); got != "resolved advisory_withdrawn, the stored row" || h != "detected,status_changed,resolved" {
			t.Errorf("after the commit the finding is %q with the history %q, want resolved after the triage", got, h)
		}
	})
}

// TestR_VULN_012_AMergeTakesTheStatusTheFindingHas: two findings whose advisories joined one group merge by the status each has when they
// do, also where a person set one while the job ran. Data: one version row, two advisory rows.
func TestR_VULN_012_AMergeTakesTheStatusTheFindingHas(t *testing.T) {
	const name, repo = "quader-test-merge-beside", "npm-vendor"
	e := newEnvRole(t, "web")
	e.setComplete("npm", true)
	for _, id := range []string{"GHSA-aaaa-aaaa-1555", "GHSA-aaaa-aaaa-1556"} {
		e.addAdvisory("npm", id, "", "vulnerability", "high")
		e.addAffected("npm", id, 0, name, everyVersionRange, nil, true, nil)
	}
	e.addVersion(repo, name, "1.0.0")
	e.runRescan(repo, evaluate.Options{}, nil)
	e.st.Exec(`UPDATE vuln_advisory SET canonical_id = 'GHSA-aaaa-aaaa-1555', aliases = ARRAY['GHSA-aaaa-aaaa-1555'], modified = now() + interval '1 hour'
		WHERE id = 'GHSA-aaaa-aaaa-1556'`)
	tr := &atStatement{}
	tr.before("VulnMoveFindingEvents", func() {
		id := e.st.Text(`SELECT id::text FROM vuln_finding WHERE advisory_id = 'GHSA-aaaa-aaaa-1556'`)
		for _, s := range []string{"confirmed", "blocked"} {
			if a := e.st.Do(e.rep, http.MethodPatch, "/api/v1/vulnerabilities/findings/"+id, e.adm, []byte(`{"status":"`+s+`"}`),
				"If-Match", "*", "Content-Type", "application/merge-patch+json"); a.Status != http.StatusOK {
				t.Errorf("the finding set to %s: %d %s", s, a.Status, a.Body)
			}
		}
	})
	e.runRescan(repo, evaluate.Options{}, tr)
	if got := e.st.Text(`SELECT string_agg(advisory_id || ' ' || status, ', ' ORDER BY advisory_id) FROM vuln_finding WHERE package_name = $1`, name); got != "GHSA-aaaa-aaaa-1555 blocked" {
		t.Errorf("after the job the findings are %q, want GHSA-aaaa-aaaa-1555 blocked alone", got)
	}
	if h := e.history(repo, name, "1.0.0"); strings.Count(h, "status_changed") != 3 {
		t.Errorf("the history is %q, want both of the person's changes and the merge's", h)
	}
}
