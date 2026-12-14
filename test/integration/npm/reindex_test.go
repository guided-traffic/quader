//go:build integration

package npm

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_NPM_035_AReindexRestoresTheFileCountAfterItsCheckpoint: five packages of one version each (a package.json and a README, two
// files) whose file count is cleared in the column and in the stored manifest. A reindex requested on the api role waits while no worker
// runs; its checkpoint is set to the third package, as a run released after its third package would have left it (R-ARCH-016). The
// worker that takes it reads only the fourth and the fifth: their file count is two again and their revision rose, the first three keep
// theirs and their cleared count. A second reindex restores those three and raises nothing else, and the version document answers
// dist.fileCount 2.
// One stack, five tarballs of about 200 bytes, about 2 s.
func TestR_NPM_035_AReindexRestoresTheFileCountAfterItsCheckpoint(t *testing.T) {
	e := newEnv(t)
	keeper := e.st.User("keeper")
	e.st.Policy("npm-keepers", []string{"read", "manage"}, []string{"npm-local"}, keeper)
	tokKeeper := e.st.Token(keeper, scope.Default())
	web := e.replica("web-a")
	names := []string{"reindex-a", "reindex-b", "reindex-c", "reindex-d", "reindex-e"}
	for _, n := range names {
		e.mustPublish(web, "npm-local", e.tokA, pkg{Name: n})
	}
	e.st.Exec(`UPDATE npm_versions nv SET file_count = 0, manifest = jsonb_set(nv.manifest, '{dist,fileCount}', '0')
		FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE nv.version_id = pv.id AND r.key = 'npm-local'`)
	revs := map[string]int64{}
	for _, n := range names {
		revs[n] = e.revSeq("npm-local", n)
	}

	api := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	const reindex = "/api/v1/projects/it/repositories/npm-local/reindex"
	if ans := e.st.Do(api, "POST", reindex, tokKeeper, nil); ans.Status != 202 {
		t.Fatalf("reindex: %d %s", ans.Status, ans.Body)
	}
	if ans := e.st.Do(api, "POST", reindex, tokKeeper, nil); ans.Status != 409 {
		t.Errorf("a second reindex while the first waits: %d, want 409 reindex_running", ans.Status)
	}
	third := e.st.Number(`SELECT p.id FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = 'npm-local' AND p.name = $1`, names[2])
	e.st.Exec(`UPDATE job SET checkpoint = jsonb_build_object('after', $1::bigint) WHERE kind = 'npm-reindex'`, third)
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-a", Role: "worker", Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})
	waitReindexes(t, e, 1)
	for i, n := range names {
		count, raised := fileCount(e, n), e.revSeq("npm-local", n) > revs[n]
		if before := i <= 2; before && (count != 0 || raised) || !before && (count != 2 || !raised) {
			t.Errorf("%s after the resumed reindex: file count %d, revision raised %v", n, count, raised)
		}
		revs[n] = e.revSeq("npm-local", n)
	}
	if got := e.st.Text(`SELECT concat_ws('|', result->>'packages', result->>'rewritten', result->>'damaged') FROM job WHERE kind = 'npm-reindex'`); got != "2|2|0" {
		t.Errorf("the resumed reindex recorded packages|rewritten|damaged %s, want 2|2|0", got)
	}

	if ans := e.st.Do(api, "POST", reindex, tokKeeper, nil); ans.Status != 202 {
		t.Fatalf("second reindex: %d %s", ans.Status, ans.Body)
	}
	waitReindexes(t, e, 2)
	for i, n := range names {
		count, raised := fileCount(e, n), e.revSeq("npm-local", n) > revs[n]
		if count != 2 || raised != (i <= 2) {
			t.Errorf("%s after the second reindex: file count %d, revision raised %v", n, count, raised)
		}
	}
	var doc struct {
		Dist struct {
			FileCount int `json:"fileCount"`
		} `json:"dist"`
	}
	if v := e.get(web, "npm-local", names[0]+"/1.0.0", e.tokA); v.Status != 200 || json.Unmarshal(v.Body, &doc) != nil || doc.Dist.FileCount != 2 {
		t.Errorf("the version document after the reindex: %d %s", v.Status, v.Body)
	}
}

// waitReindexes waits until n reindex jobs of npm have succeeded.
func waitReindexes(t *testing.T, e *env, n int64) {
	t.Helper()
	testenv.WaitFor(t, fmt.Sprintf("reindex %d", n), 60*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'npm-reindex' AND state = 'succeeded'`) == n
	})
}

// fileCount is the file count of version 1.0.0 of a package of npm-local, -1 when the column and the stored manifest differ.
func fileCount(e *env, name string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT CASE WHEN nv.file_count = (nv.manifest #>> '{dist,fileCount}')::int THEN nv.file_count ELSE -1 END
		FROM npm_versions nv JOIN package_versions pv ON pv.id = nv.version_id JOIN packages p ON p.id = pv.package_id
		JOIN repositories r ON r.id = p.repo_id WHERE r.key = 'npm-local' AND p.name = $1 AND pv.version = '1.0.0'`, name)
}
