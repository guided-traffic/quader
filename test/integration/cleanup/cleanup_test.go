//go:build integration

// Package cleanup tests the cleanup rules (storage.md R-STOR-037 to R-STOR-042) against the integration stack: PostgreSQL, the object
// store and one in-process replica of the role all, with npm publishes as the data (a few hundred bytes each) and the management API as
// the only client. The ages of versions are set in the database; the runs are real jobs of the replica's worker.
package cleanup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1" //nolint:gosec // dist.shasum is a SHA-1
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

// env is one installation with an npm repository, a generic one, a generic one in the Maven 2 layout, an OCI one and two npm remotes, a maintainer
// (manage, delete, deploy, read on both), a reader (read only) and an administrator.
type env struct {
	t                       *testing.T
	st                      *testenv.Stack
	r                       *testenv.Replica
	tokMaint, tokRead, tokA string
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

func newEnv(t *testing.T, extra ...string) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "cleanup"})
	e := &env{t: t, st: st}
	maint, reader, admin := st.User("maint"), st.User("reader"), st.User("root")
	st.Repository("npm-ci", "local", "npm", `{"local":{"packageOwnership":"off"}}`)
	st.Repository("files", "local", "generic", "")
	st.Repository("debs", "local", "deb", "")
	// A generic repository whose paths follow the Maven 2 layout (R-GENERIC-012).
	st.Repository("tree", "local", "generic", `{"generic":{"moduleLayout":"maven"}}`)
	st.Repository("images", "local", "oci", "")
	// Two npm remotes whose upstream is never asked: one removes what no client used for two days (R-REPO-046), one keeps everything.
	st.Repository("npm-up", "remote", "npm", `{"remote":{"url":"https://registry.npmjs.org/","cache":{"unusedRetentionHours":48}}}`)
	st.Repository("npm-keep", "remote", "npm", `{"remote":{"url":"https://registry.npmjs.org/"}}`)
	st.Policy("maintainers", []string{"read", "deploy", "delete", "manage"}, []string{"npm-ci", "files", "debs", "tree", "images"}, maint)
	st.Policy("readers", []string{"read"}, []string{"npm-ci", "files", "tree"}, reader)
	st.Bind("admin", admin)
	e.tokMaint, e.tokRead, e.tokA = st.Token(maint, scope.Default()), st.Token(reader, scope.Default()), st.Token(admin, scope.Scope{Inherit: true, Admin: true})
	// The dispatch runs only when a test asks for it (POST /api/v1/system/tasks/cleanup-dispatch/run), so that no minute of the scheduler
	// moves a run a test is looking at.
	env := append([]string{
		"QUADER_STORAGE_STATS_FLUSH_INTERVAL=1s", "QUADER_JOBS_POLL_INTERVAL=200ms",
		`QUADER_MAINTENANCE_TASKS={"cleanup-dispatch":{"enabled":false,"schedule":"* * * * *"}}`,
	}, extra...)
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", Env: env})
	return e
}

const rules = "/api/v1/projects/it/repositories/npm-ci/cleanup-rules"

func (e *env) do(method, path, token string, body any, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, method, path, token, body, hdr...)
}

func (e *env) must(a testenv.Answer, status int) map[string]any {
	e.t.Helper()
	if a.Status != status {
		e.t.Fatalf("answered %d, want %d: %s", a.Status, status, a.Body)
	}
	if len(a.Body) == 0 {
		return nil
	}
	return a.JSON(e.t)
}

// publish stores one npm version (a tarball of a few hundred bytes) and makes it ageDays old.
func (e *env) publish(name, version string, ageDays int) {
	e.t.Helper()
	a := e.st.Do(e.r, "PUT", "/api/npm/it/npm-ci/"+strings.ReplaceAll(name, "/", "%2f"), e.tokMaint, npmBody(e.t, name, version))
	if a.Status != 201 {
		e.t.Fatalf("publish %s@%s: %d %s", name, version, a.Status, a.Body)
	}
	e.st.Exec(`UPDATE package_versions pv SET created_at = now() - make_interval(days => $3)
		FROM packages p, repositories r WHERE p.id = pv.package_id AND r.id = p.repo_id AND r.key = 'npm-ci' AND p.name = $1 AND pv.version = $2`,
		name, version, ageDays)
}

// versions are the live versions of a package of npm-ci, sorted.
func (e *env) versions(name string) []string {
	e.t.Helper()
	var out []string
	e.st.Query(`SELECT pv.version FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = 'npm-ci' AND p.name = $1 AND pv.trashed_at IS NULL ORDER BY pv.version`, func(rows pgx.Rows) error {
		var v string
		if err := rows.Scan(&v); err != nil {
			return err
		}
		out = append(out, v)
		return nil
	}, name)
	return out
}

// waitRun waits for a run to end and returns it.
func (e *env) waitRun(id string) map[string]any {
	e.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		run := e.must(e.do("GET", "/api/v1/cleanup-runs/"+id, e.tokMaint, nil), 200)
		switch run["status"] {
		case "queued", "running", "stopping":
		default:
			return run
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("the run %s did not end: %v", id, run)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func num(v any) int64 {
	f, _ := v.(float64)
	return int64(f)
}

// TestR_STOR_041_PreviewMarkKeepExecute: one rule of a repository through its whole life. A preview selects and changes nothing, and
// names the latest it matched but kept with both reasons, stored as the run's kept items and the report's cell (R-STOR-042, Q-STOR-790);
// a run marks; a version's reads carry the mark, and so do the read and the folder of its tarball (Q-STOR-803); Keep removes it and the next run does not mark it again but names it kept for its
// exception; a version downloaded after its mark is no longer selected and loses its mark at the execution, which deletes only what is
// still marked and selected, through npm's own removal (the package document no longer lists it); the latest version is never touched.
// Integration, about 4 s, 5 npm versions of a few hundred bytes.
func TestR_STOR_041_PreviewMarkKeepExecute(t *testing.T) {
	e := newEnv(t)
	for i, v := range []string{"1.0.0", "1.1.0", "1.2.0", "1.3.0", "2.0.0"} {
		e.publish("@acme/w", v, 200-i*10)
	}

	rule := e.must(e.do("POST", rules, e.tokMaint, map[string]any{
		"key": "old-ones", "lifetime": "once", "runAt": time.Now().Add(24 * time.Hour).Format(time.RFC3339),
		"spec": map[string]any{"conditions": map[string]any{"notDownloadedForDays": 30}},
	}), 201)
	if rule["action"] != "schedule" || rule["execute"].(map[string]any)["mode"] != "button" || rule["enabled"] != true || len(rule["warnings"].([]any)) != 0 {
		t.Fatalf("the defaults of the plain path: %v", rule)
	}
	t.Run("a reader may not see or write the rules", func(t *testing.T) {
		e := e.at(t)
		if a := e.do("GET", rules, e.tokRead, nil); a.Status != 403 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})

	t.Run("a preview selects every version but the latest, names why it kept the latest, and changes nothing", func(t *testing.T) {
		e := e.at(t)
		run := e.must(e.do("POST", rules+"/old-ones/runs", e.tokMaint, map[string]any{"dryRun": true}), 202)
		run = e.waitRun(run["id"].(string))
		if run["status"] != "completed" || num(run["selected"]) != 4 || num(run["bytes"]) <= 0 || num(run["marked"]) != 0 || num(run["kept"]) != 1 {
			t.Fatalf("%v", run)
		}
		if got := e.versions("@acme/w"); len(got) != 5 {
			t.Fatalf("a preview removed %v", got)
		}
		kept := e.must(e.do("GET", "/api/v1/cleanup-runs/"+run["id"].(string)+"/items?status=kept", e.tokMaint, nil), 200)["items"].([]any)
		if len(kept) != 1 || kept[0].(map[string]any)["version"] != "2.0.0" ||
			fmt.Sprint(kept[0].(map[string]any)["reasons"]) != "[map[detail: kind:latest] map[detail:latest kind:dist-tag]]" {
			t.Fatalf("the kept items: %v", kept)
		}
		report := e.do("GET", "/api/v1/cleanup-runs/"+run["id"].(string)+"/report", e.tokMaint, nil)
		if report.Status != 200 || strings.Count(string(report.Body), "\r\n") != 6 || !strings.Contains(string(report.Body), "it/npm-ci,'@acme/w,1.0.0") ||
			!strings.Contains(string(report.Body), ",kept,") || !strings.Contains(string(report.Body), ",latest; dist-tag latest,\r\n") {
			t.Fatalf("report %d:\n%s", report.Status, report.Body)
		}
	})

	t.Run("an unsaved rule's preview answers what the stored rule's preview selects and stores nothing", func(t *testing.T) {
		e := e.at(t)
		before := e.st.Number(`SELECT (SELECT count(*) FROM cleanup_rules) + (SELECT count(*) FROM cleanup_runs) + (SELECT count(*) FROM cleanup_run_items) + (SELECT count(*) FROM audit_event WHERE action LIKE 'cleanup.%')`)
		body := map[string]any{"key": "not-stored", "lifetime": "once", "spec": map[string]any{"conditions": map[string]any{"notDownloadedForDays": 30}}}
		if a := e.do("POST", rules+"/preview", e.tokRead, body); a.Status != 403 {
			t.Fatalf("a reader previewed a rule: %d %s", a.Status, a.Body)
		}
		p := e.must(e.do("POST", rules+"/preview", e.tokMaint, body), 200)
		items, _ := p["items"].([]any)
		if p["status"] != "completed" || num(p["selected"]) != 4 || num(p["bytes"]) <= 0 || len(items) != 4 || p["more"] != false || p["error"] != nil ||
			num(p["kept"]) != 1 || len(p["keptItems"].([]any)) != 1 {
			t.Fatalf("%v", p)
		}
		var got []string
		for _, it := range items {
			if m := it.(map[string]any); m["status"] == "selected" {
				got = append(got, m["version"].(string))
			}
		}
		if slices.Sort(got); !slices.Equal(got, []string{"1.0.0", "1.1.0", "1.2.0", "1.3.0"}) {
			t.Fatalf("the items: %v", items)
		}
		if after := e.st.Number(`SELECT (SELECT count(*) FROM cleanup_rules) + (SELECT count(*) FROM cleanup_runs) + (SELECT count(*) FROM cleanup_run_items) + (SELECT count(*) FROM audit_event WHERE action LIKE 'cleanup.%')`); after != before {
			t.Fatalf("the preview wrote %d rows or events", after-before)
		}
		if a := e.do("POST", rules, e.tokMaint, map[string]any{"key": "preview", "lifetime": "once", "spec": body["spec"]}); a.Status != 422 || !strings.Contains(string(a.Body), "reserved_name") {
			t.Fatalf("the key preview was stored: %d %s", a.Status, a.Body)
		}
	})

	var marks []any
	t.Run("a run marks, the version's read carries the mark, Keep removes it for good", func(t *testing.T) {
		e := e.at(t)
		run := e.must(e.do("POST", rules+"/old-ones/runs", e.tokMaint, nil), 202)
		if run = e.waitRun(run["id"].(string)); run["status"] != "completed" || num(run["marked"]) != 4 {
			t.Fatalf("%v", run)
		}
		marks = e.must(e.do("GET", rules+"/old-ones/marks", e.tokMaint, nil), 200)["items"].([]any)
		if len(marks) != 4 {
			t.Fatalf("%v", marks)
		}
		v := e.must(e.do("GET", "/api/v1/packages/"+view.ID("npm", "@acme/w")+"/versions/1.0.0", e.tokRead, nil), 200)
		if c, _ := v["cleanup"].(map[string]any); c == nil || c["rule"] != "old-ones" || c["scheduled"] != true || c["repository"] != "it/npm-ci" {
			t.Fatalf("the version's read: %v", v["cleanup"])
		}
		// A file of a marked version carries its version's mark with the version, in its read and in its folder, whose page asks once
		// (storage.md Q-STOR-803).
		tgz := e.must(e.do("GET", "/api/v1/projects/it/repositories/npm-ci/items?path=@acme/w/-/w-1.0.0.tgz", e.tokRead, nil), 200)
		if c, _ := tgz["cleanup"].(map[string]any); c == nil || c["rule"] != "old-ones" || c["repository"] != "it/npm-ci" ||
			fmt.Sprint(c["version"]) != "map[format:npm key:@acme/w name:@acme/w version:1.0.0]" {
			t.Fatalf("the tarball's read: %v", tgz["cleanup"])
		}
		marked := []string{}
		for _, row := range e.must(e.do("GET", "/api/v1/projects/it/repositories/npm-ci/children?path=@acme/w/-", e.tokRead, nil), 200)["items"].([]any) {
			if c, _ := row.(map[string]any)["cleanup"].(map[string]any); c != nil {
				marked = append(marked, row.(map[string]any)["path"].(string)+" "+c["version"].(map[string]any)["version"].(string))
			}
		}
		if !slices.Equal(marked, []string{"w-1.0.0.tgz 1.0.0", "w-1.1.0.tgz 1.1.0", "w-1.2.0.tgz 1.2.0", "w-1.3.0.tgz 1.3.0"}) {
			t.Fatalf("the folder's marked rows: %v", marked)
		}
		var keep string
		for _, m := range marks {
			if m.(map[string]any)["version"] == "1.0.0" {
				keep = m.(map[string]any)["id"].(string)
			}
		}
		if a := e.do("POST", "/api/v1/cleanup-marks/"+keep+"/keep", e.tokRead, nil); a.Status != 403 {
			t.Fatalf("a reader kept a version: %d %s", a.Status, a.Body)
		}
		e.must(e.do("POST", "/api/v1/cleanup-marks/"+keep+"/keep", e.tokMaint, nil), 200)
		run = e.must(e.do("POST", rules+"/old-ones/runs", e.tokMaint, nil), 202)
		if run = e.waitRun(run["id"].(string)); num(run["marked"]) != 0 || num(run["selected"]) != 3 || num(run["kept"]) != 2 {
			t.Fatalf("the kept version was selected again: %v", run)
		}
		kept := e.must(e.do("GET", "/api/v1/cleanup-runs/"+run["id"].(string)+"/items?status=kept", e.tokMaint, nil), 200)["items"].([]any)
		if why := fmt.Sprint(kept); !strings.Contains(why, "version:1.0.0") || !strings.Contains(why, "kind:exception") {
			t.Fatalf("the exception is not named: %v", kept)
		}
		ex := e.must(e.do("GET", rules+"/old-ones/exceptions", e.tokMaint, nil), 200)["items"].([]any)
		if len(ex) != 1 || ex[0].(map[string]any)["version"] != "1.0.0" {
			t.Fatalf("%v", ex)
		}
	})

	t.Run("the execution deletes what is still marked and selected; a version downloaded since stays", func(t *testing.T) {
		e := e.at(t)
		a := e.st.Do(e.r, "GET", "/api/npm/it/npm-ci/@acme%2fw/-/w-1.1.0.tgz", e.tokRead, nil)
		if a.Status != 200 {
			t.Fatalf("download %d", a.Status)
		}
		deadline := time.Now().Add(10 * time.Second)
		for e.st.Number(`SELECT count(*) FROM item_download_stats s JOIN items i ON i.id = s.item_id WHERE i.path LIKE '%w-1.1.0.tgz'`) == 0 {
			if time.Now().After(deadline) {
				t.Fatal("the download statistics were not flushed")
			}
			time.Sleep(200 * time.Millisecond)
		}
		run := e.must(e.do("POST", rules+"/old-ones/execute", e.tokMaint, nil), 202)
		if run["kind"] != "execute" {
			t.Fatalf("%v", run)
		}
		run = e.waitRun(run["id"].(string))
		if run["status"] != "completed" || num(run["removed"]) != 2 || num(run["unmatched"]) != 1 {
			t.Fatalf("%v", run)
		}
		if got := e.versions("@acme/w"); !slices.Equal(got, []string{"1.0.0", "1.1.0", "2.0.0"}) {
			t.Fatalf("left %v", got)
		}
		doc := e.must(e.st.Do(e.r, "GET", "/api/npm/it/npm-ci/@acme%2fw", e.tokRead, nil), 200)
		vs := doc["versions"].(map[string]any)
		if _, gone := vs["1.2.0"]; gone || len(vs) != 3 {
			t.Fatalf("the npm document lists %v", vs)
		}
		if n := e.st.Number(`SELECT count(*) FROM cleanup_marks`); n != 0 {
			t.Fatalf("%d marks left", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'cleanup.marks.executed'`); n != 1 {
			t.Fatalf("%d events cleanup.marks.executed", n)
		}
	})
}

// TestR_STOR_040_DeleteRulesTimesAndTheGate: a deleting rule removes in its run and keeps the newest N; a mark whose time came is
// executed by the dispatch; a rule with an open run answers 409; with cleanup.max_concurrent_runs 1 a second rule's run waits queued
// until the first ended; a generic repository's rule selects files, and a version condition there is refused; disable-all stops a
// queued and a running run (R-API-043); a generic repository's marked file carries its mark in its read and its folder (Q-STOR-798); a
// generic repository in the Maven 2 layout has modules (R-GENERIC-012, mavenTree). Integration, about 7 s, 6 npm versions and 11 generic
// files of a few bytes.
func TestR_STOR_040_DeleteRulesTimesAndTheGate(t *testing.T) {
	e := newEnv(t, "QUADER_CLEANUP_MAX_CONCURRENT_RUNS=1")
	for i, v := range []string{"1.0.0", "1.1.0", "1.2.0", "1.3.0"} {
		e.publish("left", v, 100-i)
	}
	e.publish("right", "1.0.0", 100)
	e.publish("right", "1.1.0", 1)

	t.Run("a deleting rule keeps the newest two", func(t *testing.T) {
		e := e.at(t)
		e.must(e.do("POST", rules, e.tokMaint, map[string]any{
			"key": "keep-two", "lifetime": "once", "action": "delete", "enabled": true, "runAt": time.Now().Add(time.Hour).Format(time.RFC3339),
			"spec": map[string]any{"conditions": map[string]any{"keepNewest": 2}, "packages": map[string]any{"include": []string{"left"}}},
		}), 201)
		run := e.waitRun(e.must(e.do("POST", rules+"/keep-two/runs", e.tokMaint, map[string]any{"dryRun": false}), 202)["id"].(string))
		if run["status"] != "completed" || num(run["removed"]) != 2 {
			t.Fatalf("%v", run)
		}
		if got := e.versions("left"); !slices.Equal(got, []string{"1.2.0", "1.3.0"}) {
			t.Fatalf("left %v", got)
		}
		if got := e.versions("right"); len(got) != 2 {
			t.Fatalf("right %v", got)
		}
		// R-STOR-022: the rule's removal went to the trash can, one operation per version (Q-STOR-745).
		if n := e.st.Number(`SELECT count(*) FROM trash_operations WHERE cause = 'cleanup' AND package = 'left' AND version IN ('1.0.0', '1.1.0') AND items > 0`); n != 2 {
			t.Errorf("%d trash operations of the rule, want one per removed version", n)
		}
	})

	t.Run("the dispatch executes a mark whose time came, past a due rule that cannot be read", func(t *testing.T) {
		e := e.at(t)
		e.must(e.do("POST", rules, e.tokMaint, map[string]any{
			"key": "old-right", "lifetime": "permanent", "schedule": "0 3 * * *", "execute": map[string]any{"mode": "afterDays", "afterDays": 7},
			"spec": map[string]any{"conditions": map[string]any{"olderThanDays": 30}, "packages": map[string]any{"include": []string{"right"}}},
		}), 201)
		run := e.waitRun(e.must(e.do("POST", rules+"/old-right/runs", e.tokMaint, nil), 202)["id"].(string))
		if num(run["marked"]) != 1 {
			t.Fatalf("%v", run)
		}
		m := e.must(e.do("GET", rules+"/old-right/marks", e.tokMaint, nil), 200)["items"].([]any)[0].(map[string]any)
		at, _ := time.Parse(time.RFC3339Nano, m["executeAt"].(string))
		if d := time.Until(at); d < 6*24*time.Hour || d > 8*24*time.Hour {
			t.Fatalf("executeAt %v", m["executeAt"])
		}
		e.st.Exec(`UPDATE cleanup_marks SET execute_at = now() - interval '1 minute'`)
		e.st.Exec(`UPDATE cleanup_rules SET enabled = true, next_run_at = now(), spec = jsonb_build_object('conditions', 7, 'was', spec) WHERE key = 'keep-two'`)
		defer e.st.Exec(`UPDATE cleanup_rules SET enabled = false, next_run_at = NULL, spec = spec -> 'was' WHERE key = 'keep-two'`)
		e.must(e.do("POST", "/api/v1/system/tasks/cleanup-dispatch/run", e.tokA, nil), 202)
		deadline := time.Now().Add(30 * time.Second)
		for len(e.versions("right")) != 1 {
			if time.Now().After(deadline) {
				t.Fatalf("the dispatch executed nothing: %v", e.versions("right"))
			}
			time.Sleep(200 * time.Millisecond)
		}
		if got := e.versions("right"); got[0] != "1.1.0" {
			t.Fatalf("right %v", got)
		}
	})

	t.Run("one run at a time across the gate; an open run of the rule answers 409", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`INSERT INTO cleanup_runs (id, rule_id, scope, repo_id, rule_key, rule_snapshot, kind, trigger, status, started_at)
			SELECT gen_random_uuid(), id, 'repository', repo_id, key, '{}', 'preview', 'person', 'running', now() FROM cleanup_rules WHERE key = 'keep-two'`)
		a := e.do("POST", rules+"/keep-two/runs", e.tokMaint, map[string]any{"dryRun": true})
		if a.Status != 409 || a.Code(t) != "cleanup_run_active" {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		waiting := e.must(e.do("POST", rules+"/old-right/runs", e.tokMaint, map[string]any{"dryRun": true}), 202)
		if waiting["status"] != "queued" {
			t.Fatalf("a second run started beside a running one: %v", waiting)
		}
		e.st.Exec(`UPDATE cleanup_runs SET status = 'completed', finished_at = now() WHERE rule_snapshot = '{}'`)
		e.must(e.do("POST", "/api/v1/system/tasks/cleanup-dispatch/run", e.tokA, nil), 202)
		if run := e.waitRun(waiting["id"].(string)); run["status"] != "completed" {
			t.Fatalf("%v", run)
		}
	})

	t.Run("release lines: npm's selects the lower major, Debian refuses the condition with the contract's sentence", func(t *testing.T) {
		e := e.at(t)
		for _, v := range []string{"1.0.0", "1.0.1", "2.0.0"} {
			e.publish("lines", v, 10)
		}
		e.must(e.do("POST", rules, e.tokMaint, map[string]any{
			"key": "old-major", "lifetime": "once", "runAt": time.Now().Add(time.Hour).Format(time.RFC3339),
			"spec": map[string]any{"conditions": map[string]any{"notInCurrentMajor": true}, "packages": map[string]any{"include": []string{"lines"}}},
		}), 201)
		run := e.waitRun(e.must(e.do("POST", rules+"/old-major/runs", e.tokMaint, map[string]any{"dryRun": true}), 202)["id"].(string))
		items := e.must(e.do("GET", "/api/v1/cleanup-runs/"+run["id"].(string)+"/items", e.tokMaint, nil), 200)["items"].([]any)
		var got []string
		for _, it := range items {
			got = append(got, it.(map[string]any)["version"].(string))
		}
		slices.Sort(got)
		if !slices.Equal(got, []string{"1.0.0", "1.0.1"}) {
			t.Fatalf("selected %v", got)
		}
		a := e.do("POST", "/api/v1/projects/it/repositories/debs/cleanup-rules", e.tokMaint, map[string]any{
			"key": "old-major", "lifetime": "once", "spec": map[string]any{"conditions": map[string]any{"notInCurrentMajor": true}},
		})
		if a.Status != 422 || !strings.Contains(string(a.Body), "no reliable major and minor order") {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})

	t.Run("a generic repository's rule takes files; a condition of versions is refused", func(t *testing.T) {
		e := e.at(t)
		for _, p := range []string{"builds/1/app.txt", "releases/1/app.txt"} {
			if a := e.st.Do(e.r, "PUT", "/files/it/files/"+p, e.tokMaint, []byte("x")); a.Status != 201 {
				t.Fatalf("upload %s: %d %s", p, a.Status, a.Body)
			}
		}
		e.st.Exec(`UPDATE items SET created_at = now() - interval '40 days' WHERE path LIKE '%/app.txt'`)
		const files = "/api/v1/projects/it/repositories/files/cleanup-rules"
		a := e.do("POST", files, e.tokMaint, map[string]any{"key": "bad", "lifetime": "once", "spec": map[string]any{"conditions": map[string]any{"keepNewest": 1}}})
		if a.Status != 422 || !strings.Contains(string(a.Body), "keepNewest") {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		e.must(e.do("POST", files, e.tokMaint, map[string]any{
			"key": "old-builds", "lifetime": "once", "action": "delete",
			"spec": map[string]any{"conditions": map[string]any{"olderThanDays": 30}, "paths": map[string]any{"include": []string{"builds/**"}}},
		}), 201)
		deadline := time.Now().Add(30 * time.Second)
		for e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'files' AND i.kind = 'file' AND i.trashed_at IS NULL`) != 1 {
			if time.Now().After(deadline) {
				t.Fatal("the one-time rule did not run at its creation")
			}
			time.Sleep(200 * time.Millisecond)
		}
		if p := e.st.Text(`SELECT i.path FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'files' AND i.kind = 'file' AND i.trashed_at IS NULL`); p != "releases/1/app.txt" {
			t.Fatalf("left %s", p)
		}
		if n := e.st.Number(`SELECT count(*) FROM items i JOIN trash_operations o ON o.id = i.trash_operation WHERE i.path = 'builds/1/app.txt' AND o.cause = 'cleanup'`); n != 1 {
			t.Errorf("the removed file is not in the trash can (R-STOR-022): %d", n)
		}
		// A rule that schedules marks the file: its read and its folder's row carry the mark, as a version's reads do (Q-STOR-798).
		e.must(e.do("POST", files, e.tokMaint, map[string]any{
			"key": "old-releases", "lifetime": "once", "action": "schedule",
			"execute": map[string]any{"mode": "at", "at": time.Now().Add(14 * 24 * time.Hour).UTC().Format(time.RFC3339)},
			"spec":    map[string]any{"conditions": map[string]any{"olderThanDays": 30}, "paths": map[string]any{"include": []string{"releases/**"}}},
		}), 201)
		for e.st.Number(`SELECT count(*) FROM cleanup_marks WHERE item_id IS NOT NULL`) != 1 {
			if time.Now().After(deadline.Add(30 * time.Second)) {
				t.Fatal("the one-time rule did not mark the file")
			}
			time.Sleep(200 * time.Millisecond)
		}
		item := e.must(e.do("GET", "/api/v1/projects/it/repositories/files/items?path=releases/1/app.txt", e.tokRead, nil), 200)
		if c, _ := item["cleanup"].(map[string]any); c == nil || c["rule"] != "old-releases" || c["executeAt"] == nil {
			t.Fatalf("the file's read: %v", item["cleanup"])
		}
		rows := e.must(e.do("GET", "/api/v1/projects/it/repositories/files/children?path=releases/1", e.tokRead, nil), 200)["items"].([]any)
		if c, _ := rows[0].(map[string]any)["cleanup"].(map[string]any); len(rows) != 1 || c == nil || c["rule"] != "old-releases" {
			t.Fatalf("the folder's rows: %v", rows)
		}
		if folder := e.must(e.do("GET", "/api/v1/projects/it/repositories/files/children?path=releases", e.tokRead, nil), 200); folder["items"].([]any)[0].(map[string]any)["cleanup"] != nil {
			t.Fatalf("a folder carries a mark: %v", folder)
		}
	})

	t.Run("R-GENERIC-012 a generic repository in the Maven 2 layout has the versions of its modules", e.mavenTree)

	t.Run("an instance-wide rule is the administrator's; disable-all is reserved and disables every rule", func(t *testing.T) {
		e := e.at(t)
		body := map[string]any{
			"key": "everywhere", "lifetime": "permanent", "schedule": "30 2 * * *",
			"spec": map[string]any{
				"conditions": map[string]any{"olderThanDays": 3650}, "formats": []string{"npm", "generic"},
				"repositories": map[string]any{"include": []string{"it/npm-*", "it/files"}},
			},
		}
		if a := e.do("POST", "/api/v1/cleanup-rules", e.tokMaint, body); a.Status != 403 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		e.must(e.do("POST", "/api/v1/cleanup-rules", e.tokA, body), 201)
		// The rule marks one version here and one file in another repository. The list of this one says what the rule does to it, to the
		// administrator as to its manager: one mark, and neither the other repository nor the run (R-STOR-037).
		e.publish("@acme/wide", "1.0.0", 4000)
		e.publish("@acme/wide", "1.1.0", 1)
		if a := e.st.Do(e.r, "PUT", "/files/it/files/ancient/app.txt", e.tokMaint, []byte("x")); a.Status != 201 {
			t.Fatalf("upload: %d %s", a.Status, a.Body)
		}
		e.st.Exec(`UPDATE items SET created_at = now() - interval '4000 days' WHERE path = 'ancient/app.txt'`)
		run := e.must(e.do("POST", "/api/v1/cleanup-rules/everywhere/runs", e.tokA, map[string]any{}), 202)["id"].(string)
		var state string
		testenv.WaitFor(t, "the instance-wide run", 30*time.Second, func() bool {
			state, _ = e.must(e.do("GET", "/api/v1/cleanup-runs/"+run, e.tokA, nil), 200)["status"].(string)
			return state != "queued" && state != "running"
		})
		if whole := e.must(e.do("GET", "/api/v1/cleanup-rules/everywhere", e.tokA, nil), 200); state != "completed" || num(whole["marks"]) != 2 || whole["lastRun"] == nil {
			t.Fatalf("the run ended %s, the rule is %v", state, whole)
		}
		for name, tok := range map[string]string{"the repository's manager": e.tokMaint, "an administrator": e.tokA} {
			list := e.must(e.do("GET", rules, tok, nil), 200)["items"].([]any)
			last := list[len(list)-1].(map[string]any)
			spec, _ := last["spec"].(map[string]any)
			if last["key"] != "everywhere" || last["readOnly"] != true || num(last["marks"]) != 1 || last["lastRun"] != nil || last["createdBy"] != nil ||
				spec["repositories"] != nil || strings.Contains(fmt.Sprint(last), "it/files") {
				t.Fatalf("%s reads in the repository's list: %v", name, last)
			}
		}
		body["key"] = "disable-all"
		if a := e.do("POST", "/api/v1/cleanup-rules", e.tokA, body); a.Status != 422 || a.Code(t) != "reserved_name" {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		body["key"], body["schedule"] = "too-often", "0 * * * *"
		if a := e.do("POST", "/api/v1/cleanup-rules", e.tokA, body); a.Status != 422 || !strings.Contains(string(a.Body), `"reason":"too_frequent"`) {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		d := e.must(e.do("POST", "/api/v1/cleanup-rules/disable-all", e.tokA, nil), 200)
		if num(d["disabled"]) < 3 || e.st.Number(`SELECT count(*) FROM cleanup_rules WHERE enabled`) != 0 {
			t.Fatalf("%v", d)
		}
	})

	// R-API-043 (the owner, 2026-12-07: option a): disable-all also stops every open run, as …/stop stops one. The running run is a row
	// with a real job whose start lies an hour ahead, so it is still running when disable-all answers; its job is then let go and the
	// worker ends it stopped before its first batch.
	t.Run("disable-all stops every open run: a queued one at once, a running one before its next batch", func(t *testing.T) {
		e := e.at(t)
		running, job := uuid.NewString(), uuid.NewString()
		e.st.Exec(`WITH j AS (
				INSERT INTO job (id, kind, args, run_at, dedup_key, dedup_mode, target_kind, target_key)
				VALUES ($2::uuid, 'cleanup-run', jsonb_build_object('run', $1::text), now() + interval '1 hour', 'cleanup-run:' || $1::text,
				        'exclusive', 'cleanup-run', $1::text)
				RETURNING id)
			INSERT INTO cleanup_runs (id, rule_id, scope, repo_id, rule_key, rule_snapshot, kind, trigger, status, started_at, job_id)
			SELECT $1::uuid, r.id, 'repository', r.repo_id, r.key,
			       (SELECT rule_snapshot FROM cleanup_runs WHERE rule_key = 'keep-two' AND rule_snapshot <> '{}' LIMIT 1),
			       'preview', 'person', 'running', now(), j.id
			  FROM cleanup_rules r, j WHERE r.key = 'keep-two'`, running, job)
		queued := e.must(e.do("POST", rules+"/old-right/runs", e.tokMaint, map[string]any{"dryRun": true}), 202)
		if queued["status"] != "queued" {
			t.Fatalf("the preview started beside a running run: %v", queued)
		}
		d := e.must(e.do("POST", "/api/v1/cleanup-rules/disable-all", e.tokA, nil), 200)
		if num(d["stopped"]) != 2 {
			t.Fatalf("%v", d)
		}
		if run := e.must(e.do("GET", "/api/v1/cleanup-runs/"+queued["id"].(string), e.tokA, nil), 200); run["status"] != "stopped" {
			t.Fatalf("the queued run: %v", run)
		}
		if run := e.must(e.do("GET", "/api/v1/cleanup-runs/"+running, e.tokA, nil), 200); run["status"] != "stopping" {
			t.Fatalf("the running run: %v", run)
		}
		e.st.Exec(`UPDATE job SET run_at = now() WHERE id = $1::uuid`, job)
		if run := e.waitRun(running); run["status"] != "stopped" {
			t.Fatalf("the running run ended %v", run)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'cleanup.run.stopped' AND details->>'run' IN ($1, $2)`,
			running, queued["id"].(string)); n != 2 {
			t.Fatalf("%d events cleanup.run.stopped", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'cleanup.rules.disabled' AND (details->>'stopped')::int = 2`); n != 1 {
			t.Fatalf("%d events cleanup.rules.disabled with two stopped runs", n)
		}
	})

	t.Run("each project has its turn", e.projectTurns)
}

// npmBody is the publish document of one npm version with its tarball.
func npmBody(t testing.TB, name, version string) []byte {
	t.Helper()
	members := map[string]any{"name": name, "version": version}
	raw, _ := json.Marshal(members)
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	if err := tw.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0o644, Size: int64(len(raw)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write(raw)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	tgz := buf.Bytes()
	s512 := sha512.Sum512(tgz)
	s1 := sha1.Sum(tgz) //nolint:gosec // see the import
	base := name[strings.LastIndex(name, "/")+1:]
	file := fmt.Sprintf("%s-%s.tgz", base, version)
	m := map[string]any{
		"name": name, "version": version, "_id": name + "@" + version,
		"dist": map[string]any{
			"integrity": "sha512-" + base64.StdEncoding.EncodeToString(s512[:]), "shasum": hex.EncodeToString(s1[:]),
			"tarball": "http://x/" + name + "/-/" + file,
		},
	}
	doc := map[string]any{
		"_id": name, "name": name, "dist-tags": map[string]string{"latest": version}, "versions": map[string]any{version: m}, "access": nil,
		"_attachments": map[string]any{file: map[string]any{"content_type": "application/octet-stream", "data": base64.StdEncoding.EncodeToString(tgz), "length": len(tgz)}},
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
