//go:build integration

package virtual

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_048_AChangeIsAnsweredWhileARemoteMemberIsSilent: a remote member is added beside a local one while its upstream accepts the
// request of its index and never answers it. The change is answered with 409 shadowing_unconfirmed inside the handler's bound, the names
// unchecked and counted as late, and the same change with the confirmation is stored (R-REPO-048 "Configuration changes", Q-REPO-45760).
// Integration tier: one replica of the whole server with the harness's handler's bound of 5 s, two charts of about 200 bytes, two waits
// of 2.5 s. The asking takes half of what the first run of the write left, and the second run needs its time again: 5 s leaves each run
// 1.6 s, and on a machine that builds beside the test a run took 0.9 s. What the bound does to each kind of question is the unit test of
// internal/virtual, that a cut probe counts toward no circuit the engine's (integration area proxy).
func TestR_REPO_048_AChangeIsAnsweredWhileARemoteMemberIsSilent(t *testing.T) {
	silent := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(silent.Close)
	st := testenv.NewStack(t, testenv.StackOptions{Name: "virtualsilent", Env: []string{
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
	}})
	st.Repository("helm-local", "local", "helm", `{"local":{"autoClaim":false}}`)
	remote, err := json.Marshal(map[string]any{"remote": map[string]any{"url": silent.URL + "/", "authMode": "none", "connectTimeoutMs": 5000, "readTimeoutMs": 60000}})
	if err != nil {
		t.Fatal(err)
	}
	st.Repository("helm-remote", "remote", "helm", string(remote))
	st.Repository("helm-all", "virtual", "helm", "")
	ops := st.User("ops")
	st.Bind("admin", ops)
	token := st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	r := st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all"})
	names := []string{"acme-app", "acme-db"}
	for _, n := range names {
		chart := targz(t, map[string]string{n + "/Chart.yaml": "apiVersion: v2\nname: " + n + "\nversion: 1.0.0\n"})
		if a := st.Do(r, http.MethodPut, "/files/"+testenv.DefaultProject+"/helm-local/charts/"+n+"/"+n+"-1.0.0.tgz", token, chart); a.Status != http.StatusCreated {
			t.Fatalf("PUT %s: %d %s", n, a.Status, a.Body)
		}
	}

	const repo = "/api/v1/projects/" + testenv.DefaultProject + "/repositories/helm-all"
	change := func(query string) testenv.Answer {
		return st.Do(r, http.MethodPatch, repo+query, token, []byte(`{"virtual":{"members":["helm-local","helm-remote"]}}`),
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
	}
	asked := change("")
	var refusal struct {
		Code          string   `json:"code"`
		Shadowed      []string `json:"shadowed"`
		Unchecked     []string `json:"unchecked"`
		UncheckedLate int      `json:"uncheckedLate"`
		Confirmation  string   `json:"confirmation"`
	}
	if err := json.Unmarshal(asked.Body, &refusal); err != nil {
		t.Fatal(err)
	}
	if asked.Status != http.StatusConflict || refusal.Code != "shadowing_unconfirmed" || len(refusal.Shadowed) != 0 ||
		!slices.Equal(refusal.Unchecked, names) || refusal.UncheckedLate != len(names) {
		t.Fatalf("the change: %d %s, want 409 shadowing_unconfirmed with %v unchecked and late", asked.Status, asked.Body, names)
	}
	if a := change("?confirmShadowing=" + refusal.Confirmation); a.Status != http.StatusOK {
		t.Fatalf("the confirmed change: %d %s, want 200", a.Status, a.Body)
	}
	if n := st.Number(`SELECT count(*) FROM virtual_members m JOIN repositories v ON v.id = m.virtual_id WHERE v.key = 'helm-all'`); n != 2 {
		t.Errorf("%d members are stored, want 2", n)
	}
}
