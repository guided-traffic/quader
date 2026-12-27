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

// TestR_STOR_019_ACopyThatHasToAskAnUpstreamIsHandedOverByTheRoleAPI: a version copy of a chart whose provenance file the remote has not
// stored, sent to a replica of the role api, is answered with its job, which the worker runs (R-ARCH-001, Q-STOR-808): the signed chart
// arrives with its .prov, the unsigned one without, and the upstream is asked once for each, by the worker alone. A dry run is handed over
// too and stores nothing in the target. The same copy again, which finds the .prov in the remote, is answered in its request. One web, one
// api and one worker replica, two charts of about 300 bytes, about 3 s.
func TestR_STOR_019_ACopyThatHasToAskAnUpstreamIsHandedOverByTheRoleAPI(t *testing.T) {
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
	env := []string{"QUADER_PROXY_UPSTREAM_DOWNLOADS_PUBLISH_INTERVAL=1s"}
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web", Role: "web", DialOverride: e.run.DialOverride(), Env: env})
	api := e.st.Start(t, testenv.ReplicaOptions{Name: "api", Role: "api", DialOverride: e.run.DialOverride(), Env: env})
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker", DialOverride: e.run.DialOverride(), Env: env})

	type result struct {
		Files    int
		Messages []struct{ Code, Text string }
	}
	send := func(c helmstub.Chart, dry bool) testenv.Answer {
		t.Helper()
		return e.st.Do(api, http.MethodPost, "/api/v1/projects/"+project+"/repositories/helm-signed/packages/"+c.Name+"/versions/"+c.Version+"/copy", token,
			map[string]any{"target": project + "/helm-release", "dryRun": dry})
	}
	job := func(c helmstub.Chart, dry bool) (out result) {
		t.Helper()
		a := send(c, dry)
		var queued struct{ Job struct{ ID string } }
		if err := json.Unmarshal(a.Body, &queued); a.Status != http.StatusAccepted || err != nil {
			t.Fatalf("the copy of %s is no job: %d %s", c.Name, a.Status, a.Body)
		}
		if end := e.st.WaitJob(t, queued.Job.ID); json.Unmarshal([]byte(end.Result), &out) != nil {
			t.Fatalf("the copy of %s ended with %q", c.Name, end.Result)
		}
		return out
	}
	for _, c := range []helmstub.Chart{signed, unsigned} {
		if a := e.get("helm-signed", helm.ArchivePath(c.Name, c.Version)); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %.200s", c.Name, a.Status, a.Body)
		}
	}
	prov := helm.ArchivePath(signed.Name, signed.Version) + ".prov"

	if out := job(signed, true); out.Files != 2 || len(out.Messages) != 0 {
		t.Errorf("the dry run of the signed chart: %+v, want the archive and its .prov", out)
	}
	if n := e.count("items", "helm-release"); n != 0 {
		t.Errorf("a dry run left %d items in the target", n)
	}
	if a := send(signed, false); a.Status != http.StatusOK {
		t.Errorf("a copy that finds the .prov in the remote: %d %s, want its result in the request", a.Status, a.Body)
	}
	if out := job(unsigned, false); out.Files != 1 || len(out.Messages) != 0 {
		t.Errorf("the copy of the unsigned chart: %+v, want the archive alone", out)
	}
	if a := e.get("helm-release", prov); a.Status != http.StatusOK || !bytes.Equal(a.Body, signed.Prov) {
		t.Errorf("the target's .prov: %d %q", a.Status, a.Body)
	}
	for _, c := range []helmstub.Chart{signed, unsigned} {
		if n := e.requests(helmstub.KindProv, "/signed/"+c.File()+".prov"); n != 1 {
			t.Errorf("the stub was asked for the .prov of %s %d times, want once", c.Name, n)
		}
	}
	finished := func(replica string) int64 {
		return e.st.Number(`SELECT count(*) FROM upstream_download_finished WHERE path = $1 AND replica_name = $2`, prov, replica)
	}
	testenv.WaitFor(t, "the worker's fetch among the downloads from upstreams", 30*time.Second, func() bool { return finished("worker") == 1 })
	if n := finished("api"); n != 0 {
		t.Errorf("the replica api fetched the .prov %d times", n)
	}
}
