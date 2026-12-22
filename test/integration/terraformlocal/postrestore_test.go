//go:build integration

package terraformlocal

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_TF_021_APostRestoreQueuesTheReindexThatSignsWithTheNewKey: a provider version that lay in the trash across a promotion, when the
// backup was taken, has its publish's signature alone, and was restored from the trash afterwards. The replay of `quader admin
// post-restore`, the binary with the item store of the replay (app.ReplayContent), leaves the deletion the backup holds and lifts the
// version for the journaled restore; its port holds no key ring, so the lift queues terraform-reindex in the entry's transaction, a kind
// the replay's queue takes because the format declares it (jobs.DeclaredQueue, Q-ARCH-1513, Q-HA-587). A replica started afterwards runs
// the reindex, which signs the version with the new primary key, and the download answer names that key. The restore point is a copy of
// the installation's database. One installation, the two fixture zips of a few hundred bytes and two generated RSA-3072 keys; 14.4 s with a
// relink of the binary, most of it the two replica starts and the command.
func TestR_TF_021_APostRestoreQueuesTheReindexThatSignsWithTheNewKey(t *testing.T) {
	e := newEnvWith(t, envOptions{env: []string{"QUADER_BACKUP_REVOCATION_JOURNAL_SHIP_INTERVAL=1s"}})
	mgmt := "/api/v1/projects/" + project + "/repositories/" + providerRepo
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories", e.tokAdmin,
		map[string]any{"key": providerRepo, "class": "local", "format": "terraform"}); a.Status != http.StatusCreated {
		t.Fatalf("the creation of the repository: %d %s", a.Status, a.Body)
	}
	if a := e.publishProvider(e.tokAdmin, providerParts(t, false, nil)); a.Status != http.StatusCreated {
		t.Fatalf("the publish: %d %s", a.Status, a.Body)
	}
	repoID := e.st.Number(`SELECT id FROM repositories WHERE key = $1`, providerRepo)
	old := e.st.Text(`SELECT fingerprint FROM tf_signing_keys WHERE repo_id = $1`, repoID)

	// The version goes to the trash, a next key is made and promoted while it lies there, the backup is taken, and it is restored.
	zip := "providers/" + providerName + "/0.3.0/" + providerRel + "linux_amd64.zip"
	if a := e.st.Do(e.r, http.MethodDelete, mgmt+"/items?path="+url.QueryEscape(zip), e.tokAdmin, nil); a.Status != http.StatusNoContent {
		t.Fatalf("the trash: %d %s", a.Status, a.Body)
	}
	created := e.st.Do(e.r, http.MethodPost, mgmt+"/terraform/signing-keys", e.tokAdmin, map[string]any{"generate": true})
	var next struct{ Fingerprint string }
	if created.Status != http.StatusCreated || json.Unmarshal(created.Body, &next) != nil || next.Fingerprint == "" {
		t.Fatalf("the next key: %d %s", created.Status, created.Body)
	}
	active := func() int64 {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind LIKE 'terraform-%' AND state NOT IN ('succeeded', 'failed', 'cancelled')`)
	}
	waitFor(t, "the re-signing", 30*time.Second, func() bool { return active() == 0 })
	if a := e.st.Do(e.r, http.MethodPost, mgmt+"/terraform/signing-keys/promote", e.tokAdmin, nil); a.Status != http.StatusOK {
		t.Fatalf("the promotion: %d %s", a.Status, a.Body)
	}
	database, at := e.st.RestorePoint(t)
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.tokAdmin,
		map[string]any{"source": map[string]string{"repository": project + "/" + providerRepo, "path": zip}}); a.Status != http.StatusOK {
		t.Fatalf("the restore: %d %s", a.Status, a.Body)
	}
	// The replica ships the deletion's and the restore's entries; then it stops, as the pods of a platform restore do.
	waitFor(t, "the journal shipped", 30*time.Second, func() bool {
		return active()+e.st.Number(`SELECT count(*) FROM revocation_outbox`) == 0
	})
	if err := e.r.Stop(); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(testenv.QuaderBinary(t), "admin", "post-restore", "--restored-to", at.Format(time.RFC3339)) //nolint:gosec // G204: the binary of this tree
	cmd.Env = testenv.ChildEnv(append(e.st.Environ(), "QUADER_DATABASE_NAME="+database, "QUADER_POD_NAME=post-restore")...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("quader admin post-restore: %v\nstdout:\n%s\nstderr:\n%s", err, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "artifact.restored") {
		t.Errorf("the replay does not list the restore:\n%s", out.String())
	}
	restored, err := pgx.Connect(context.Background(), testenv.PgDSN(t, database))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = restored.Close(context.Background()) }()
	reindexes := func(state string) (n int) {
		t.Helper()
		id := strconv.FormatInt(repoID, 10)
		if err := restored.QueryRow(context.Background(), `SELECT count(*) FROM quader.job WHERE kind = 'terraform-reindex' AND queue = 'index'
			AND dedup_key = $1 AND target_key = $2 AND state = $3`, "index:"+id, id, state).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := reindexes("queued"); n != 1 {
		t.Fatalf("%d reindexes of the repository queued by the replay, want the one the restore's entry wrote\nstdout:\n%s", n, out.String())
	}

	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web-restored", Role: "all", Env: []string{"QUADER_DATABASE_NAME=" + database, "QUADER_JOBS_POLL_INTERVAL=200ms"}})
	waitFor(t, "the reindex", 30*time.Second, func() bool { return reindexes("succeeded") == 1 })
	if id := e.download(t, providerBase, next.Fingerprint); id != next.Fingerprint {
		t.Errorf("after the restore's reindex the answer names %s, want the new primary key %s (the retired one is %s)", id, next.Fingerprint, old)
	}
}
