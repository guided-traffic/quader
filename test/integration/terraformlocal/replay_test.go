//go:build integration

package terraformlocal

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
)

// TestR_TF_011_ABackupsReplayBringsARestoredProviderVersionBack: a provider version with a zip deleted into the trash can and restored
// from it journals both (storage.md Q-STOR-792). A backup from before the deletion holds the version as it is live now: the replay of
// the deletion withholds it, and the replay of the restore, through the restore's item store, which holds no key ring, brings it back
// with the signatures the backup holds, served under its key, and queues the reindex that signs it with the keys that sign then
// (Q-HA-587; TestR_TF_021_APostRestoreQueuesTheReindexThatSignsWithTheNewKey runs it through the command).
//
// Integration, area terraformlocal: the two fixture zips of a few hundred bytes and the RSA-3072 key generated at the creation; about
// 2 s past the stack.
func TestR_TF_011_ABackupsReplayBringsARestoredProviderVersionBack(t *testing.T) {
	e := newEnv(t)
	mgmt := "/api/v1/projects/" + project + "/repositories/" + providerRepo
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories", e.tokAdmin,
		map[string]any{"key": providerRepo, "class": "local", "format": "terraform"}); a.Status != http.StatusCreated {
		t.Fatalf("the creation of the repository: %d %s", a.Status, a.Body)
	}
	if a := e.publishProvider(e.tokAdmin, providerParts(t, false, nil)); a.Status != http.StatusCreated {
		t.Fatalf("the publish: %d %s", a.Status, a.Body)
	}
	key := e.st.Text(`SELECT k.fingerprint FROM tf_signing_keys k JOIN repositories r ON r.id = k.repo_id WHERE r.key = $1`, providerRepo)
	zip := "providers/" + providerName + "/0.3.0/" + providerRel + "linux_amd64.zip"
	if a := e.st.Do(e.r, http.MethodDelete, mgmt+"/items?path="+url.QueryEscape(zip), e.tokAdmin, nil); a.Status != http.StatusNoContent {
		t.Fatalf("the trash: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.tokAdmin,
		map[string]any{"source": map[string]string{"repository": project + "/" + providerRepo, "path": zip}}); a.Status != http.StatusOK {
		t.Fatalf("the restore: %d %s", a.Status, a.Body)
	}
	entries := func(event string) []string {
		t.Helper()
		var out []string
		for _, j := range e.st.Journal(t, event) {
			out = append(out, string(j.Raw))
		}
		if len(out) == 0 {
			t.Fatalf("the trash and the restore journaled no %s", event)
		}
		return out
	}
	removed, restored := entries(audit.EventArtifactDeleted), entries(audit.EventArtifactRestored)
	download := func() int {
		t.Helper()
		return e.st.Do(e.r, http.MethodGet, providerBase+"v1/providers/"+providerName+"/0.3.0/download/linux/amd64", e.tokAdmin, nil).Status
	}
	for _, entry := range removed {
		if res := e.st.Replay(audit.EventArtifactDeleted, entry); res.Outcome != journal.Applied {
			t.Fatalf("the replay of the deletion: %q %s", res.Outcome, res.Detail)
		}
	}
	if got := download(); got != http.StatusNotFound {
		t.Errorf("the download answer after the replay of the deletion: %d, want 404", got)
	}
	for _, entry := range restored {
		if res := e.st.Replay(audit.EventArtifactRestored, entry); res.Outcome != journal.Applied {
			t.Fatalf("the replay of the restore: %q %s", res.Outcome, res.Detail)
		}
	}
	if id := e.download(t, providerBase, key); id != key {
		t.Errorf("after the replay of the restore the answer names %s, want the repository's key %s", id, key)
	}
	if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'terraform-reindex'`); n != 1 {
		t.Errorf("%d reindexes, want the one the replay of the restore queued", n)
	}
}
