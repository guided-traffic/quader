//go:build integration

package terraformlocal

import (
	"net/http"
	"testing"
	"time"
)

// TestR_TF_011_AReindexRebuildsTheRowsFromTheArchives: after the row of one version was corrupted and the rows of another were lost (an
// import by copy, a restore of the items alone), the job terraform-reindex writes both again from the stored archives, raises the
// revision of the module, changes no stored byte, and a second run finds nothing to change (R-TF-011).
//
// Integration, area terraformlocal: two archives of about 300 bytes; a few seconds with the replica's start and two jobs.
func TestR_TF_011_AReindexRebuildsTheRowsFromTheArchives(t *testing.T) {
	e := newEnv(t)
	e.mustPublish("1.0.0", fixture(t, "module.tar.gz"))
	e.mustPublish("1.1.0", fixture(t, "module.zip"))
	id := e.repoID()
	rows := func() string {
		return e.st.Text(`SELECT string_agg(v.version || ' ' || encode(v.sort_key, 'hex') || ' ' || f.file || ' ' || encode(f.sha256, 'hex'), ',' ORDER BY v.version)
			FROM tf_versions v JOIN tf_files f USING (repo_id, name, version) WHERE v.repo_id = $1`, id)
	}
	want := rows()
	revision := func() int64 {
		return e.st.Number(`SELECT rev_seq FROM packages WHERE repo_id = $1 AND name = $2`, id, module)
	}
	before := revision()
	blobs := e.st.Text(`SELECT string_agg(blob_sha256::text, ',' ORDER BY path) FROM items WHERE repo_id = $1 AND kind = 'file'`, id)
	e.st.Exec(`UPDATE tf_versions SET sort_key = '\x00' WHERE repo_id = $1 AND version = '1.0.0'`, id)
	e.st.Exec(`DELETE FROM tf_versions WHERE repo_id = $1 AND version = '1.1.0'`, id)

	reindex := func() map[string]any {
		t.Helper()
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+repo+"/reindex", e.tokAdmin, nil)
		if a.Status != http.StatusAccepted {
			t.Fatalf("reindex: %d %s", a.Status, a.Body)
		}
		job, _ := a.JSON(t)["job"].(map[string]any)
		jobID, _ := job["id"].(string)
		waitFor(t, "the reindex job", 30*time.Second, func() bool {
			return e.st.Text(`SELECT state FROM job WHERE id = $1::uuid`, jobID) == "succeeded"
		})
		return job
	}
	reindex()
	if got := rows(); got != want {
		t.Errorf("the rows after the reindex:\n%s\nwant\n%s", got, want)
	}
	if got := revision(); got <= before {
		t.Errorf("rev_seq %d did not rise above %d", got, before)
	}
	if got := e.st.Text(`SELECT string_agg(blob_sha256::text, ',' ORDER BY path) FROM items WHERE repo_id = $1 AND kind = 'file'`, id); got != blobs {
		t.Error("the reindex changed stored bytes")
	}
	if a := e.get(e.tokC, "v1/modules/acme/network/aws/versions"); string(a.Body) != `{"modules":[{"versions":[{"version":"1.1.0"},{"version":"1.0.0"}]}]}` {
		t.Errorf("the version list after the reindex: %d %s", a.Status, a.Body)
	}

	waitFor(t, "the job to leave the queue", 10*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'terraform-reindex' AND state NOT IN ('succeeded', 'failed', 'cancelled')`) == 0
	})
	rev := revision()
	reindex()
	if got := revision(); got != rev {
		t.Errorf("an unchanged reindex raised the revision: %d to %d", rev, got)
	}
}
