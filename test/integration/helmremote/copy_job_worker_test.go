//go:build integration

package helmremote

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/helm"
	"github.com/guided-traffic/quader/test/helmstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_STOR_019_ACopyJobOnAWorkerFetchesWhatAVersionLacks: a copy of two charts out of a remote, above storage.delete.max_sync_items,
// runs on a replica of the role worker alone, which fetches the provenance file the remote lacks of each through its own remote engine as
// the caller's read, once per chart (Q-STOR-808, Q-ARCH-26810): the target serves the signed chart's, the unsigned chart is copied without
// one, and the fetch counts for the caller (Q-STOR-15190). One web and one worker replica, two charts of about 300 bytes, about 3 s.
func TestR_STOR_019_ACopyJobOnAWorkerFetchesWhatAVersionLacks(t *testing.T) {
	e := newEnv(t)
	signed := helmstub.Chart{Name: "signed", Version: "0.1.0", Body: chart(t, "signed", "0.1.0", "m")}
	signed.Prov = provenance(t, signed)
	unsigned := helmstub.Chart{Name: "unsigned", Version: "0.1.0", Body: chart(t, "unsigned", "0.1.0", "n")}
	e.stub.SetCharts("signed", signed, unsigned)
	e.repo("helm-signed", "signed")
	e.st.Repository("helm-release", "local", "helm", "")
	carol := e.st.User("carol")
	e.st.Policy("carol-reads", []string{"read"}, []string{"helm-signed"}, carol)
	e.st.Policy("carol-deploys", []string{"read", "deploy"}, []string{"helm-release"}, carol)
	token := e.st.Token(carol, scope.Default())
	env := []string{
		"QUADER_STORAGE_DELETE_MAX_SYNC_ITEMS=1", "QUADER_LIMITS_USAGE_FLUSH_INTERVAL=1s",
		"QUADER_PROXY_UPSTREAM_DOWNLOADS_PUBLISH_INTERVAL=1s",
	}
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web", Role: "web", DialOverride: e.run.DialOverride(), Env: env})
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker", DialOverride: e.run.DialOverride(), Env: env})
	for _, c := range []helmstub.Chart{signed, unsigned} {
		if a := e.get("helm-signed", helm.ArchivePath(c.Name, c.Version)); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %.200s", c.Name, a.Status, a.Body)
		}
	}

	a := e.st.Do(e.r, http.MethodPost, "/api/v1/content/copy", token, map[string]any{
		"source": map[string]string{"repository": project + "/helm-signed", "path": "charts"},
		"target": map[string]string{"repository": project + "/helm-release", "path": "charts"},
	})
	var queued struct{ Job struct{ ID string } }
	if err := json.Unmarshal(a.Body, &queued); a.Status != http.StatusAccepted || err != nil {
		t.Fatalf("the copy is no job: %d %s", a.Status, a.Body)
	}
	var out struct {
		Files    int
		Messages []struct{ Code string }
	}
	if end := e.st.WaitJob(t, queued.Job.ID); json.Unmarshal([]byte(end.Result), &out) != nil || out.Files != 3 || len(out.Messages) != 0 {
		t.Fatalf("the copy ended with %s, want two archives and a .prov", end.Result)
	}
	for _, c := range []helmstub.Chart{signed, unsigned} {
		if n := e.requests(helmstub.KindProv, "/signed/"+c.File()+".prov"); n != 1 {
			t.Errorf("the stub was asked for the .prov of %s %d times, want once", c.Name, n)
		}
	}
	prov := helm.ArchivePath(signed.Name, signed.Version) + ".prov"
	if a := e.get("helm-release", prov); a.Status != http.StatusOK || !bytes.Equal(a.Body, signed.Prov) {
		t.Errorf("the target's .prov: %d %q", a.Status, a.Body)
	}
	testenv.WaitFor(t, "the caller's usage of what the job fetched", 30*time.Second, func() bool {
		return e.st.Number(`SELECT COALESCE(sum(uncached_bytes), 0) FROM usage_bucket WHERE granularity = '5m' AND subject_kind = 'user'
			AND subject_ref = $1 AND repository_id = $2`, carol.ID, e.repoID("helm-signed")) >= int64(len(signed.Prov))
	})
	// The downloads from upstreams list the fetch as the caller's, on the worker (R-OPS-049).
	testenv.WaitFor(t, "the fetch among the downloads from upstreams", 30*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM upstream_download_finished WHERE path = $1 AND origin = 'client' AND by_principal = $2::uuid
			AND replica_name = 'worker' AND outcome = 'completed'`, prov, carol.ID) == 1
	})
}
