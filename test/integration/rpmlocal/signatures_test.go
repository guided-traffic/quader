//go:build integration

package rpmlocal

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// signedFixture reads a file of the signature fixture make-signed-fixture.sh wrote with rpmsign 6.1.0: the package of rpm's format 4
// (9.4 KB) and the public half of the test key that signed it.
func signedFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "internal", "formats", "rpm", "testdata", "signed", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_RPM_030_TheGatePassesASignedPackageAndRefusesAnUnsignedOne: with the test key as an anchor of the installation and the gate on, the
// package rpmsign signed is stored with the key its signature names as rpm.signatureKey, checked valid and trusted by the worker and
// served; a package without a signature is refused 403 signature_not_verified in the format's line of text (R-RPM-030, signatures.md
// R-SIG-063, R-SIG-064). A verdict that does not come names the signatures of the package and the runs of the queue signatures
// (testenv.SignatureDiagnosis). Integration, about 1 s beside the stack's start, the fixture of 9.4 KB and a package of a few hundred
// bytes.
func TestR_RPM_030_TheGatePassesASignedPackageAndRefusesAnUnsignedOne(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "rpmlocal", Env: []string{
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_SIGNATURES_GATE_DOWNLOAD_WAIT=2s",
	}})
	e := &env{t: t, st: st}
	alice, ops := st.User("alice"), st.User("ops")
	st.Repository(repo, "local", "rpm", `{"rpm":{"depth":2}}`)
	st.Policy("rpm-writers", []string{"read", "deploy"}, []string{repo}, alice)
	st.Bind("admin", ops)
	e.tokA, e.admin = st.Token(alice, scope.Default()), st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})

	if a := st.Do(e.r, http.MethodPost, "/api/v1/signatures/anchors", e.admin, map[string]any{
		"key": "rpm-publisher", "title": "RPM publisher", "kind": "openpgp", "openpgp": map[string]string{"keys": string(signedFixture(t, "publisher.asc"))},
	}); a.Status != http.StatusCreated {
		t.Fatalf("the anchor: %d %s", a.Status, a.Body)
	}
	const (
		signed   = "el10/noarch/quader-hello-1.0-1.noarch.rpm"
		unsigned = "el10/noarch/hello-1.0-1.noarch.rpm"
	)
	status(t, e.put(e.tokA, signed, signedFixture(t, "quader-hello-1.0-1.noarch.rpm")), http.StatusCreated, "")
	status(t, e.put(e.tokA, unsigned, rpmtest.Build(rpmtest.Spec{Name: "hello", PayloadDigest: true})), http.StatusCreated, "")
	fp := st.Text(`SELECT p.value FROM item_properties p JOIN items i ON i.id = p.item_id JOIN repositories r ON r.id = i.repo_id
		WHERE r.key = $1 AND i.path = $2 AND p.key = 'rpm.signatureKey'`, repo, signed)
	if checksig := string(signedFixture(t, "quader-hello-1.0-1.noarch.rpm.checksig")); len(fp) != 40 || !strings.Contains(checksig, fp) {
		t.Fatalf("rpm.signatureKey is %q; rpm -Kv says %s", fp, checksig)
	}

	trust := `SELECT s.state || ' ' || t.state FROM signature_trust t JOIN signatures s ON s.id = t.signature_id
		JOIN items i ON i.blob_sha256 = s.subject_sha256 JOIN repositories r ON r.id = i.repo_id
		WHERE r.key = $1 AND i.path = $2 AND t.project_id IS NULL`
	deadline := time.Now().Add(20 * time.Second)
	for got, _ := st.TryText(trust, repo, signed); got != "valid internal"; got, _ = st.TryText(trust, repo, signed) {
		if time.Now().After(deadline) {
			t.Fatalf("the signature of the signed package is %q, want valid and trusted\n%s", got, st.SignatureDiagnosis(repo, signed))
		}
		time.Sleep(100 * time.Millisecond)
	}

	path := "/api/v1/projects/" + project + "/repositories/" + repo
	cur := st.Do(e.r, http.MethodGet, path, e.admin, nil)
	if a := st.Do(e.r, http.MethodPatch, path, e.admin, `{"signatures":{"onlyVerified":true}}`, "Content-Type", "application/merge-patch+json",
		"If-Match", cur.Header.Get("ETag")); a.Status != http.StatusOK {
		t.Fatalf("the gate: %d %s", a.Status, a.Body)
	}
	if a := e.get(e.tokA, signed); a.Status != http.StatusOK || a.Header.Get("Content-Type") != "application/x-rpm" {
		t.Fatalf("the signed package: %d %s", a.Status, a.Body)
	}
	status(t, e.get(e.tokA, unsigned), http.StatusForbidden, "signature_not_verified")
}
