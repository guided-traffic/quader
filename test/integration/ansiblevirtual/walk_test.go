//go:build integration

package ansiblevirtual

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/ansiblestub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_019_AnArchiveWhoseMemberCannotCheckItIsServedByTheNextMember: a remote holds a collection's archive, but not the digest its
// version document announced, and its upstream is down, so the check of the stored archive fails. The virtual repository serves the archive
// from the next member that stores it (step 7, Q-REPO-24640); one with no other member answers the failure.
//
// Integration, in process against the stack; one archive of about a kilobyte.
func TestR_REPO_019_AnArchiveWhoseMemberCannotCheckItIsServedByTheNextMember(t *testing.T) {
	const (
		second, pair = "galaxy-second", "ans-pair" // pair is virtual: galaxy, galaxy-second
		archive      = "v3/artifacts/collections/acme-tools-1.0.0.tar.gz"
	)
	e := newEnv(t, options{})
	e.remote(second, e.run.APIRoot())
	e.st.Repository(pair, "virtual", "ansible", "{}")
	e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id) SELECT v.id, CASE m.key WHEN $2 THEN 0 ELSE 1 END, m.id
		FROM repositories v, repositories m WHERE v.key = $1 AND m.key IN ($2, $3)`, pair, rGalaxy, second)
	e.rep = e.st.Start(t, testenv.ReplicaOptions{Name: "web-2", DialOverride: e.run.DialOverride()}) // it reads the repositories above as it starts
	var want []byte
	for _, m := range []string{rGalaxy, second} {
		a := e.get(m, archive, e.admin)
		if a.Status != http.StatusOK {
			t.Fatalf("the archive through %s: %d %.300s", m, a.Status, a.Body)
		}
		want = a.Body
	}
	from := func(a testenv.Answer) string { return a.Header.Get("Quader-Resolved-From") }
	if a := e.get(pair, archive, e.admin); a.Status != http.StatusOK || from(a) != rGalaxy {
		t.Fatalf("the archive through %s: %d from %q, want it from %s", pair, a.Status, from(a), rGalaxy)
	}

	e.st.Exec(`DELETE FROM ansible_upstream_versions v USING repositories r WHERE r.id = v.repo_id AND r.key = $1`, rGalaxy)
	e.st.Exec(`DELETE FROM remote_cache_entries e USING repositories r WHERE r.id = e.repo_id AND r.key = $1 AND e.kind = 'metadata'`, rGalaxy)
	if err := e.stub.SetMode(ansiblestub.Mode{Down: ansiblestub.DownUnavailable}); err != nil {
		t.Fatal(err)
	}
	if a := e.get(pair, archive, e.admin); a.Status != http.StatusOK || from(a) != second || !bytes.Equal(a.Body, want) {
		t.Errorf("with the first member's check failing: %d from %q, %.300s, want the archive from %s", a.Status, from(a), a.Body, second)
	}
	if a := e.get(rNoLocal, archive, e.admin); a.Status != http.StatusServiceUnavailable || errorCode(a) != "upstream_unavailable" {
		t.Errorf("through a virtual repository of that member alone: %d %.300s, want the failure of its check, 503 upstream_unavailable", a.Status, a.Body)
	}
}
