//go:build integration

package deblocal

import (
	"bytes"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_DEB_032_APostRestoreReplaysAKeyPromotionWithTheCommand: the replay of `quader admin post-restore`, the binary with the ports it
// composes for the journal's hooks (app.BindReplayHooks, Q-ARCH-1511), brings back a promotion made after the restore point
// (R-REPO-080, R-HA-025). The repository's primary key A and next key B are the state of the restore point; B is promoted, its
// journal entry shipped, the replica stopped, and the key rows put back as they were at the restore point. The command applies the
// entry: B is primary, A withheld with its sealed key, and the index build of the raised suite is queued in the entry's transaction
// (jobs.DeclaredQueue, Q-ARCH-1512), not by a replica. A replica started afterwards publishes a generation signed by B alone. The
// generations stay as they were: only the key rows go back. One installation, one package of a few hundred bytes; about 10 s, most of
// it the two replica starts and the command.
func TestR_DEB_032_APostRestoreReplaysAKeyPromotionWithTheCommand(t *testing.T) {
	e := newEnvOpts(t, envOpts{env: []string{"QUADER_BACKUP_REVOCATION_JOURNAL_SHIP_INTERVAL=1s"}})
	id := e.repoID()
	body := build(t, "hello", "2.10-3", nil)
	e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", body, 201, []string{"stable"})
	keys := "/api/v1/projects/" + project + "/repositories/" + repo + "/signing-keys"
	a := e.st.Text(`SELECT fingerprint FROM repo_signing_keys WHERE repo_id = $1 AND state = 'primary'`, id)
	next := e.st.Do(e.r, "POST", keys, e.tokAdmin, map[string]any{"generate": true})
	if next.Status != 201 {
		t.Fatalf("the next key: %d %s", next.Status, next.Body)
	}
	b, _ := next.JSON(t)["fingerprint"].(string)

	// The restore point: A primary, B next.
	snapshot := e.st.Text(`SELECT json_agg(k)::text FROM repo_signing_keys k WHERE repo_id = $1`, id)
	restoredTo := e.dbNow().Add(-time.Second)
	if p := e.st.Do(e.r, "POST", keys+"/promote", e.tokAdmin, nil); p.Status != 200 {
		t.Fatalf("the promotion: %d %s", p.Status, p.Body)
	}
	// The replica ships the entry and builds what the promotion queued; then it stops, as the pods of a platform restore do.
	deadline := time.Now().Add(30 * time.Second)
	for e.st.Number(`SELECT count(*) FROM revocation_outbox`)+e.queuedBuilds(id) > 0 {
		if time.Now().After(deadline) {
			t.Fatalf("the replica left %d journal entries unshipped and %d builds queued", e.st.Number(`SELECT count(*) FROM revocation_outbox`), e.queuedBuilds(id))
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := e.r.Stop(); err != nil {
		t.Fatal(err)
	}
	e.st.Exec(`DELETE FROM repo_signing_keys WHERE repo_id = $1`, id)
	e.st.Exec(`INSERT INTO repo_signing_keys SELECT * FROM json_populate_recordset(NULL::repo_signing_keys, $1::json)`, snapshot)
	before := e.changeSeq("stable")

	cmd := exec.Command(testenv.QuaderBinary(t), "admin", "post-restore", "--restored-to", restoredTo.Format(time.RFC3339)) //nolint:gosec // G204: the binary of this tree
	cmd.Env = testenv.ChildEnv(append(e.st.Environ(), "QUADER_POD_NAME=post-restore")...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("quader admin post-restore: %v\nstdout:\n%s\nstderr:\n%s", err, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "1 applied") || !strings.Contains(out.String(), "repository.signing_key.promoted") {
		t.Errorf("the replay does not list the promotion as applied:\n%s", out.String())
	}
	if st := e.st.Text(`SELECT state FROM repo_signing_keys WHERE fingerprint = $1`, b); st != "primary" {
		t.Errorf("B is %s after the replay, want primary", st)
	}
	if st := e.st.Text(`SELECT state || ' ' || (private_key IS NOT NULL)::text FROM repo_signing_keys WHERE fingerprint = $1`, a); st != "withheld true" {
		t.Errorf("A is %q after the replay, want withheld with its sealed key", st)
	}
	after := e.changeSeq("stable")
	if after <= before {
		t.Fatalf("the replay left change_seq at %d", after)
	}
	if n := e.queuedBuilds(id); n != 1 {
		t.Fatalf("%d builds of the repository queued after the replay, want the one the entry's transaction wrote", n)
	}

	r := e.st.Start(t, testenv.ReplicaOptions{Name: "web-restored", Role: "all", Env: []string{"QUADER_DEB_INDEX_WAIT_MAX=2s", "QUADER_JOBS_POLL_INTERVAL=200ms"}})
	e.r, e.rs = r, []*testenv.Replica{r}
	s := e.waitIndex("stable", after)
	if !slices.Equal(s.SignedBy, []string{b}) {
		t.Errorf("the generation published after the restore is signed by %v, want B (%s) alone", s.SignedBy, b)
	}
}

// queuedBuilds counts the index builds of the repository that wait or run.
func (e *env) queuedBuilds(repoID int64) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'deb-index' AND target_key = $1 AND state IN ('queued', 'running')`, strconv.FormatInt(repoID, 10))
}
