//go:build integration

package helmlocal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_HELM_012_ACopiedChartKeepsItsDigestItsProvenanceAndItsDeprecation: the committed signed fixture, deprecated through the platform,
// is copied by the version route into a second local repository, whose index lists it with the archive's digest and the deprecation
// and serves its .prov byte for byte, recorded as package.published with copiedFrom; a move of another chart through /content/move
// leaves the source its tombstone, which refuses other bytes (R-HELM-012, Q-HELM-38). What the kit cannot show: the store's SQL of
// the copied row. One replica; a 211-byte archive, its 556-byte .prov and a chart of a few hundred bytes; about 1 s past the stack.
func TestR_HELM_012_ACopiedChartKeepsItsDigestItsProvenanceAndItsDeprecation(t *testing.T) {
	const release = "helm-release"
	st := testenv.NewStack(t, testenv.StackOptions{Name: "helmlocal", Env: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off"}})
	alice := st.User("alice")
	st.Repository(repo, "local", "helm", "")
	st.Repository(release, "local", "helm", "")
	st.Policy("helm-writers", []string{"read", "deploy", "delete"}, []string{repo, release}, alice)
	e := &env{t: t, st: st, tokA: st.Token(alice, scope.Default())}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})

	archive, err := os.ReadFile("testdata/signed-0.1.0.tgz")
	if err != nil {
		t.Fatal(err)
	}
	prov, err := os.ReadFile("testdata/signed-0.1.0.tgz.prov")
	if err != nil {
		t.Fatal(err)
	}
	ct, body := formTwo(t, "signed-0.1.0.tgz", archive, prov)
	wantSaved(t, e.send(http.MethodPost, base+"api/charts", e.tokA, ct, body, true))
	if a := st.Do(e.r, http.MethodPut, "/api/v1/projects/"+project+"/repositories/"+repo+"/packages/signed/deprecation", e.tokA,
		map[string]any{"version": "0.1.0"}); a.Status != http.StatusOK {
		t.Fatalf("deprecate: %d %s", a.Status, a.Body)
	}

	a := st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+repo+"/packages/signed/versions/0.1.0/copy", e.tokA,
		map[string]any{"target": project + "/" + release})
	if a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"files":2`)) {
		t.Fatalf("the copy: %d %s", a.Status, a.Body)
	}
	target := "/api/helm/" + project + "/" + release + "/"
	ix := st.Do(e.r, http.MethodGet, target+"index.yaml", e.tokA, nil)
	sum := sha256.Sum256(archive)
	if ix.Status != http.StatusOK || !bytes.Contains(ix.Body, []byte(`digest: "`+hex.EncodeToString(sum[:])+`"`)) ||
		!bytes.Contains(ix.Body, []byte("deprecated: true")) {
		t.Fatalf("the target's index: %d %s", ix.Status, ix.Body)
	}
	if got := st.Do(e.r, http.MethodGet, target+"charts/signed/signed-0.1.0.tgz.prov", e.tokA, nil); got.Status != http.StatusOK || !bytes.Equal(got.Body, prov) {
		t.Fatalf("the target's .prov: %d, %d bytes", got.Status, len(got.Body))
	}
	if n := st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1 AND details->>'copiedFrom' = $2`,
		project+"/"+release, project+"/"+repo); n != 1 {
		t.Errorf("%d package.published events of the copy", n)
	}

	// A move: the source keeps the tombstone of a permanent removal, which takes only the same archive back.
	wantSaved(t, e.push(e.tokA, "", "plain-1.0.0.tgz", chart(t, "plain", "1.0.0", "y")))
	mv := st.Do(e.r, http.MethodPost, "/api/v1/content/move", e.tokA, map[string]any{
		"source": map[string]string{"repository": project + "/" + repo, "path": "charts/plain/plain-1.0.0.tgz"},
		"target": map[string]string{"repository": project + "/" + release, "path": "charts/plain/plain-1.0.0.tgz"},
	})
	if mv.Status != http.StatusOK || e.row("plain", "1.0.0") != "deleted" {
		t.Fatalf("the move: %d %s, the source's row %q", mv.Status, mv.Body, e.row("plain", "1.0.0"))
	}
	wantError(t, e.push(e.tokA, "", "plain-1.0.0.tgz", chart(t, "plain", "1.0.0", "other")), http.StatusConflict, "deleted")
}
