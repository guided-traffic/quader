//go:build integration

// Package quota tests the storage quotas of repositories and projects (storage.md R-STOR-029) against the integration stack:
// PostgreSQL, the object store and one in-process replica of the role all. Uploads are a few bytes; what a quota is filled with is a
// row of storage_usage_deltas, the unfolded delta an upload's trigger writes, so no test moves more than a kilobyte and every test also
// shows that an admission reads the deltas the fold has not taken yet.
package quota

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
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const mib = 1 << 20

type env struct {
	t                 *testing.T
	st                *testenv.Stack
	r                 *testenv.Replica
	tokDeploy, tokAdm string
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

// newEnv is one installation with two generic repositories (raw-a with a quota of 1 MiB, raw-b without) and an npm one in the project
// it, a deployer and an administrator; the task quota-watch runs only when a test asks for it.
func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "quota"})
	e := &env{t: t, st: st}
	dep, admin := st.User("dep"), st.User("root")
	st.Repository("raw-a", "local", "generic", `{"storage":{"quota":1048576}}`)
	st.Repository("raw-b", "local", "generic", "")
	st.Repository("npm-ci", "local", "npm", `{"local":{"packageOwnership":"off"}}`)
	st.Policy("deployers", []string{"read", "deploy"}, []string{"raw-a", "raw-b", "npm-ci"}, dep)
	st.Bind("admin", admin)
	e.tokDeploy, e.tokAdm = st.Token(dep, scope.Default()), st.Token(admin, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", Env: []string{
		"QUADER_JOBS_POLL_INTERVAL=200ms", `QUADER_MAINTENANCE_TASKS={"quota-watch":{"enabled":false,"schedule":"* * * * *"}}`,
	}})
	return e
}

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

// hold adds n bytes to a repository's gross size as an unfolded delta, as an upload's trigger does.
func (e *env) hold(repo string, n int64) {
	e.t.Helper()
	e.st.Exec(`INSERT INTO storage_usage_deltas (repo_id, logical_bytes) SELECT id, $2 FROM repositories WHERE key = $1`, repo, n)
}

// refused asserts a 507 quota_exceeded naming the limit.
func (e *env) refused(a testenv.Answer, quota, scope string, limit int64) {
	e.t.Helper()
	p := e.must(a, 507)
	if p["code"] != "quota_exceeded" || p["quota"] != quota || p["scope"] != scope || int64(p["limitBytes"].(float64)) != limit {
		e.t.Fatalf("problem = %v", p)
	}
	if a.Header.Get("Retry-After") != "" {
		e.t.Fatalf("a quota answers Retry-After %q", a.Header.Get("Retry-After"))
	}
}

func (e *env) audits(action string) int64 {
	return e.st.Number(`SELECT count(*) FROM audit_event WHERE action = $1`, action)
}

// runTask asks for one run of a task and waits until that run's job ended successfully. The wait is on the job the 202 names, as long
// as any job of the suites may take on a loaded host (jobWait), not on what the run writes: the caller asserts that at once.
func (e *env) runTask(task string) {
	e.t.Helper()
	job, _ := e.must(e.do("POST", "/api/v1/system/tasks/"+task+"/run", e.tokAdm, nil), 202)["job"].(map[string]any)
	id, _ := job["id"].(string)
	if id == "" {
		e.t.Fatalf("the run of %s names no job: %v", task, job)
	}
	var state string
	testenv.WaitFor(e.t, "the run of "+task, jobWait, func() bool {
		state = e.st.Text(`SELECT state FROM job WHERE id = $1::uuid`, id)
		return state == "succeeded" || state == "failed" || state == "dead"
	})
	if state != "succeeded" {
		e.t.Fatalf("the run of %s ended %s: %s", task, state, e.st.Text(`SELECT COALESCE(error::text, '') FROM job WHERE id = $1::uuid`, id))
	}
}

// jobWait bounds the wait for one job to end: the job polls every 200 ms and runs in milliseconds, so only a loaded host comes near it.
const jobWait = 60 * time.Second

// runWatch runs quota-watch once and requires its audit events to be at the counts once the run ended: a transition recorded twice,
// or not at all, fails at once.
func (e *env) runWatch(want map[string]int64) {
	e.t.Helper()
	e.runTask("quota-watch")
	for action, n := range want {
		if got := e.audits(action); got != n {
			e.t.Fatalf("after the run of quota-watch, %s was recorded %d times, want %d (all wanted: %v)", action, got, n, want)
		}
	}
}

// TestR_STOR_029_QuotasRefuseUploadsBeforeTheBody: a repository's quota and a project's, through /files/ and through a format's host
// (npm), read with the deltas the fold has not taken, answered 507 with the limit's members, nothing stored; the project quota's API
// with its ETag; quota-watch records each transition once.
func TestR_STOR_029_QuotasRefuseUploadsBeforeTheBody(t *testing.T) {
	e := newEnv(t)

	t.Run("R-STOR-029 a repository's quota", func(t *testing.T) {
		e := e.at(t)
		e.must(e.do("PUT", "/files/it/raw-a/one.txt", e.tokDeploy, "hello"), 201)
		e.hold("raw-a", mib)
		e.refused(e.do("PUT", "/files/it/raw-a/two.txt", e.tokDeploy, "hello"), "it/raw-a", "repository", mib)
		if n := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'raw-a' AND i.path = 'two.txt'`); n != 0 {
			t.Fatalf("the refused upload stored %d items", n)
		}
		e.must(e.do("PUT", "/files/it/raw-b/one.txt", e.tokDeploy, "hello"), 201) // another repository has room
		// The repository list and its read show the quota and the figure it is measured against.
		rq := e.must(e.do("GET", "/api/v1/projects/it/repositories/raw-a/storage-quota", e.tokDeploy, nil), 200)
		if rq["reached"] != true || int64(rq["quotaBytes"].(float64)) != mib || rq["project"] != nil {
			t.Fatalf("repository read = %v", rq)
		}
	})

	var etag string
	t.Run("R-STOR-029 a project's quota and its API", func(t *testing.T) {
		e := e.at(t)
		e.must(e.do("PUT", "/api/v1/projects/it/storage-quota", e.tokDeploy, map[string]any{"quotaBytes": 4 * mib}), 403)
		e.must(e.do("PUT", "/api/v1/projects/it/storage-quota", e.tokAdm, map[string]any{"quotaBytes": 1000}), 422)
		a := e.do("PUT", "/api/v1/projects/it/storage-quota", e.tokAdm, map[string]any{"quotaBytes": 4 * mib})
		e.must(a, 201)
		etag = a.Header.Get("ETag")
		e.must(e.do("PUT", "/api/v1/projects/it/storage-quota", e.tokAdm, map[string]any{"quotaBytes": 5 * mib}, "If-Match", `"99"`), 412)
		got := e.must(e.do("GET", "/api/v1/projects/it/storage-quota", e.tokAdm, nil), 200)
		if int64(got["quotaBytes"].(float64)) != 4*mib || int64(got["usedBytes"].(float64)) < mib || got["reached"] != false {
			t.Fatalf("read = %v", got)
		}
		p := e.must(e.do("GET", "/api/v1/projects/it", e.tokAdm, nil), 200)
		if int64(p["quotaBytes"].(float64)) != 4*mib {
			t.Fatalf("project = %v", p)
		}

		e.hold("raw-b", 3*mib)
		e.refused(e.do("PUT", "/files/it/raw-b/two.txt", e.tokDeploy, "hello"), "it", "project", 4*mib)
		// A format's upload is refused by the host before the format stores anything: npm's own error body with the code.
		pub := e.do("PUT", "/api/npm/it/npm-ci/quota-demo", e.tokDeploy, npmBody(t, "quota-demo", "1.0.0"))
		if pub.Status != 507 || !strings.Contains(string(pub.Body), `"code":"quota_exceeded"`) {
			t.Fatalf("npm publish answered %d %s", pub.Status, pub.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = 'npm-ci'`); n != 0 {
			t.Fatalf("the refused publish stored %d packages", n)
		}
		// Deletes are never refused.
		e.must(e.do("DELETE", "/files/it/raw-b/one.txt", e.tokAdm, nil), 204)
	})

	t.Run("R-STOR-029 quota-watch records each transition once", func(t *testing.T) {
		e := e.at(t)
		e.runWatch(map[string]int64{"storage.quota.reached": 2, "storage.quota.cleared": 0})
		// raw-a gets room, the project's quota goes: one cleared event for raw-a, the project's state goes silently.
		e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{storage,quota}', to_jsonb($1::bigint)) WHERE key = 'raw-a'`, int64(64*mib))
		e.must(e.do("DELETE", "/api/v1/projects/it/storage-quota", e.tokAdm, nil, "If-Match", etag), 204)
		e.runWatch(map[string]int64{"storage.quota.reached": 2, "storage.quota.cleared": 1})
		if n := e.st.Number(`SELECT count(*) FROM storage_limit_state`); n != 0 {
			t.Fatalf("%d states left", n)
		}
		if n := e.audits("storage.quota.changed"); n != 2 {
			t.Fatalf("storage.quota.changed = %d, want 2 (set, removed)", n)
		}
	})
}

// TestMeasureTheProjectSum measures the admission statement with a project quota at 1, 50 and 500 repositories (the plan of W-68,
// section 2.2): a measurement, written down in docs/developer/quota.md, not a test.
//
//	QUADER_TEST_MEASURE_QUOTA=200 test/integration/run.sh -run TestMeasureTheProjectSum -v ./test/integration/quota/
func TestMeasureTheProjectSum(t *testing.T) {
	reps, _ := strconv.Atoi(os.Getenv("QUADER_TEST_MEASURE_QUOTA"))
	if reps < 1 {
		t.Skip("a measurement: set QUADER_TEST_MEASURE_QUOTA to the repetitions, such as 200")
	}
	st := testenv.NewStack(t, testenv.StackOptions{Name: "quotameasure"})
	st.Project("big")
	made := 0
	for _, n := range []int{1, 50, 500} {
		for ; made < n; made++ {
			st.RepositoryIn("big", fmt.Sprintf("r%03d", made), "local", "generic", "")
		}
		st.Exec(`INSERT INTO repository_usage (repo_id, logical_bytes) SELECT r.id, 1000 FROM repositories r JOIN project p ON p.id = r.project_id
			WHERE p.key = 'big' ON CONFLICT (repo_id) DO NOTHING`)
		st.Exec(`INSERT INTO storage_usage_deltas (repo_id, logical_bytes) SELECT r.id, 10 FROM repositories r JOIN project p ON p.id = r.project_id
			WHERE p.key = 'big'`)
		st.Exec(`INSERT INTO project_storage_quota (project_id, quota_bytes) SELECT id, 1073741824 FROM project WHERE key = 'big'
			ON CONFLICT (project_id) DO NOTHING`)
		pid := st.Text(`SELECT id::text FROM project WHERE key = 'big'`)
		rid := st.Text(`SELECT r.id::text FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = 'big' ORDER BY r.id LIMIT 1`)
		sql := `EXPLAIN (ANALYZE, FORMAT JSON) SELECT (COALESCE((SELECT u.logical_bytes FROM repository_usage u WHERE u.repo_id = ` + rid + `), 0)
		  + COALESCE((SELECT sum(d.logical_bytes) FROM storage_usage_deltas d WHERE d.repo_id = ` + rid + `), 0))::bigint,
		  (CASE WHEN q.quota_bytes IS NULL THEN 0 ELSE (SELECT COALESCE(sum(COALESCE(u.logical_bytes, 0)
		  + COALESCE((SELECT sum(d.logical_bytes) FROM storage_usage_deltas d WHERE d.repo_id = r.id), 0)), 0)
		  FROM repositories r LEFT JOIN repository_usage u ON u.repo_id = r.id WHERE r.project_id = q.project_id) END)::bigint
		  FROM (SELECT 1) AS one LEFT JOIN project_storage_quota q ON q.project_id = '` + pid + `'::uuid`
		var times []float64
		for range reps {
			var plan []struct {
				ExecutionTime float64 `json:"Execution Time"`
			}
			if err := json.Unmarshal([]byte(st.Text(sql)), &plan); err != nil || len(plan) == 0 {
				t.Fatal(err)
			}
			times = append(times, plan[0].ExecutionTime)
		}
		sortFloats(times)
		t.Logf("%d repositories: median %.3f ms, p95 %.3f ms over %d executions", n, times[len(times)/2], times[len(times)*95/100], reps)
	}
}

func sortFloats(f []float64) {
	for i := 1; i < len(f); i++ {
		for j := i; j > 0 && f[j] < f[j-1]; j-- {
			f[j], f[j-1] = f[j-1], f[j]
		}
	}
}

func npmBody(t testing.TB, name, version string) []byte {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"name": name, "version": version})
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
	file := fmt.Sprintf("%s-%s.tgz", name, version)
	m := map[string]any{
		"name": name, "version": version, "_id": name + "@" + version,
		"dist": map[string]any{
			"integrity": "sha512-" + base64.StdEncoding.EncodeToString(s512[:]), "shasum": hex.EncodeToString(s1[:]),
			"tarball": "http://x/" + name + "/-/" + file,
		},
	}
	doc := map[string]any{
		"_id": name, "name": name, "dist-tags": map[string]string{"latest": version}, "versions": map[string]any{version: m}, "access": nil,
		"_attachments": map[string]any{file: map[string]any{
			"content_type": "application/octet-stream", "data": base64.StdEncoding.EncodeToString(tgz), "length": len(tgz),
		}},
	}
	out, _ := json.Marshal(doc)
	return out
}
