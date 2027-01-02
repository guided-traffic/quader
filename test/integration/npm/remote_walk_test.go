//go:build integration

package npm

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub"
)

// TestR_REPO_019_ATarballWhoseMemberCannotCheckItIsServedByTheNextMember: a remote that refuses removed versions holds a tarball, but
// neither its version's row nor its document, and its upstream is down, so the check of the stored tarball fails. The virtual repository
// serves the tarball from the next member that stores it (step 7, Q-REPO-24640); one with no other member answers the failure.
//
// Integration, in process against the stack; one tarball of a few hundred bytes.
func TestR_REPO_019_ATarballWhoseMemberCannotCheckItIsServedByTheNextMember(t *testing.T) {
	const pair = "npm-pair" // virtual: npm-remote, npm-fast
	r := newRemoteEnv(t, remoteOptions{NPM: map[string]any{"serveRemovedVersions": false}})
	r.st.Repository(pair, "virtual", "npm", "{}")
	r.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id) SELECT v.id, CASE m.key WHEN $2 THEN 0 ELSE 1 END, m.id
		FROM repositories v, repositories m WHERE v.key = $1 AND m.key IN ($2, $3)`, pair, rRemote, rFast)
	rep := r.start(1)[0]
	p := upstreamPackage(t, 1)
	v := p.Versions[0].Version
	var want []byte
	for _, m := range []string{rRemote, rFast} {
		a := r.tarball(rep, m, p.Name, v, r.opsPAT)
		if a.Status != http.StatusOK {
			t.Fatalf("the tarball through %s: %d %.300s", m, a.Status, a.Body)
		}
		want = a.Body
	}
	from := func(a testenv.Answer) string { return a.Header.Get("Quader-Resolved-From") }
	if a := r.tarball(rep, pair, p.Name, v, r.opsPAT); a.Status != http.StatusOK || from(a) != rRemote {
		t.Fatalf("the tarball through %s: %d from %q, want it from %s", pair, a.Status, from(a), rRemote)
	}

	r.st.Exec(`DELETE FROM npm_remote_versions v USING repositories r WHERE r.id = v.repo_id AND r.key = $1`, rRemote)
	r.st.Exec(`DELETE FROM remote_cache_entries e USING repositories r WHERE r.id = e.repo_id AND r.key = $1 AND e.path = $2`, rRemote, p.Name)
	if err := r.stub.SetMode(npmstub.Mode{Down: npmstub.DownUnavailable}); err != nil {
		t.Fatal(err)
	}
	if a := r.tarball(rep, pair, p.Name, v, r.opsPAT); a.Status != http.StatusOK || from(a) != rFast || !bytes.Equal(a.Body, want) {
		t.Errorf("with the first member's check failing: %d from %q, %.300s, want the tarball from %s", a.Status, from(a), a.Body, rFast)
	}
	if a := r.tarball(rep, rCustomers, p.Name, v, r.opsPAT); a.Status != http.StatusBadGateway {
		t.Errorf("through a virtual repository of that member alone: %d %.300s, want the failure of its check, 502", a.Status, a.Body)
	}
}
