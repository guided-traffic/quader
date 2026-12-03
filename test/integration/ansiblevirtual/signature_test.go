//go:build integration

package ansiblevirtual

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_SIG_031_ASignaturePostedThroughAVirtualRepositoryIsStoredInItsTargetAndLetsTheGatePass: a collection published through the
// virtual repository, whose gate is on, is refused through it for want of a signature; its signature posted through the virtual repository
// is stored in the deployment target, the job checks it against an anchor of the release key, and the archive is then served through the
// virtual repository; a virtual repository without a deployment target is refused as the publish is (R-SIG-031, Q-ANS-145).
// Integration, about 5 s with the stub and a worker, archives and a signature of bytes.
func TestR_SIG_031_ASignaturePostedThroughAVirtualRepositoryIsStoredInItsTargetAndLetsTheGatePass(t *testing.T) {
	e := newEnv(t, options{})
	worker := testenv.ReplicaOptions{Name: "worker-1", Role: "worker", DialOverride: e.run.DialOverride(), Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}}
	e.st.Start(t, worker)
	s := spec("sig", "tools", "1.0.0")
	if a, _ := e.publish(rVirtual, e.writer, s); a.Status != http.StatusAccepted {
		t.Fatalf("publish: %d %s", a.Status, a.Body)
	}

	// The release key and its anchor, and the gate of the virtual repository.
	secret, public, fp, err := openpgp.Generate("Release key", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	fp = strings.ToLower(strings.ReplaceAll(fp, " ", ""))
	key, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var manifest []byte
	for _, en := range collectiontest.Entries(s) {
		if en.Name == "MANIFEST.json" {
			manifest = en.Body
		}
	}
	sig, err := openpgp.DetachSign(manifest, []*openpgp.Key{key}, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	anchor, _ := json.Marshal(map[string]any{"key": "release-key", "title": "Release key", "kind": "openpgp", "openpgp": map[string]string{"keys": string(public)}})
	if a := e.st.Do(e.rep, http.MethodPost, "/api/v1/signatures/anchors", e.admin, anchor, "Content-Type", "application/json"); a.Status != http.StatusCreated {
		t.Fatalf("the anchor: %d %s", a.Status, a.Body)
	}
	repoPath := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + rVirtual
	cur := e.st.Do(e.rep, http.MethodGet, repoPath, e.admin, nil)
	if a := e.st.Do(e.rep, http.MethodPatch, repoPath, e.admin, []byte(`{"signatures":{"onlyVerified":true}}`),
		"Content-Type", "application/merge-patch+json", "If-Match", cur.Header.Get("ETag")); a.Status != http.StatusOK {
		t.Fatalf("the gate: %d %s", a.Status, a.Body)
	}
	archive := "v3/artifacts/collections/" + s.FileName()
	waitFor := func(what string, want int) {
		t.Helper()
		var got testenv.Answer
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			if got = e.get(rVirtual, archive, e.reader); got.Status == want {
				return
			}
		}
		t.Fatalf("%s: the archive through the virtual repository answered %d %s, want %d", what, got.Status, got.Body, want)
	}
	waitFor("unsigned", http.StatusForbidden)

	op := func(repo string) string {
		return "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + repo + "/ansible/collections/sig.tools/versions/1.0.0/signatures"
	}
	body, _ := json.Marshal(map[string]string{"signature": string(sig)})
	// The decision point refuses deploy on a virtual repository without a target before the operation runs, as it refuses the publish
	// (TestR_ANS_024_AVirtualRepositoryWithoutADeploymentTargetTakesNoPublish); a target that is no local repository is the format's
	// 405 no_deploy_target, proven by the unit test of ansible.SignatureTarget.
	if a := e.st.Do(e.rep, http.MethodPost, op(rNoLocal), e.writer, body, "Content-Type", "application/json"); a.Status != http.StatusForbidden {
		t.Errorf("through a virtual repository without a target: %d %s", a.Status, a.Body)
	}
	a := e.st.Do(e.rep, http.MethodPost, op(rVirtual), e.writer, body, "Content-Type", "application/json")
	if a.Status != http.StatusCreated || a.JSON(t)["fingerprint"] != fp {
		t.Fatalf("the post through the virtual repository: %d %s, want 201 with %s", a.Status, a.Body, fp)
	}
	if n := e.st.Number(`SELECT count(*) FROM ansible_version_signatures s JOIN repositories r ON r.id = s.repo_id
	                     WHERE r.key = $1 AND s.name = 'sig.tools' AND s.fingerprint = $2`, rLocal, fp); n != 1 {
		t.Errorf("%d signatures stored in the target %s, want 1", n, rLocal)
	}
	waitFor("signed", http.StatusOK)
}
