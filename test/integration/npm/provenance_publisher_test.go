//go:build integration

package npm

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_SIG_084_ALocalProvenanceIsHeldToTheRepositoryItsVersionNames: one provenance bundle of a virtual Sigstore, signed for the
// workflow of acme/tools and committed with the tarball it covers (testdata/provenance, written by internal/tools/sigstorefixtures; its
// root an installation anchor), published with the same tarball to two local repositories: where the version's repository is
// "github:acme/tools" it reads valid, held to https://github.com/acme/tools; where it is "acme/other" it reads invalid,
// publisher_mismatch (R-SIG-080, Q-SIG-455). Integration, about 1 s after the stack, a tarball of 208 bytes and a bundle of 6.4 KB.
func TestR_SIG_084_ALocalProvenanceIsHeldToTheRepositoryItsVersionNames(t *testing.T) {
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile("testdata/provenance/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	tgz, bundle, root := read("acme-tools-1.0.0.tgz"), read("acme-tools-1.0.0.sigstore"), read("trusted_root.json")
	e := newEnv(t)
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	env := []string{"QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_API_RATE_LIMITS_ENABLED=false"}
	web := e.replica("web-a", env...)
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-a", Role: "worker", Env: env})

	anchor, _ := json.Marshal(map[string]any{
		"key": "virtual-sigstore", "title": "Virtual Sigstore", "kind": "sigstore",
		"sigstore": map[string]any{
			"issuer": "https://token.actions.githubusercontent.com", "identityPattern": ".*", "trustRoot": "own",
			"trustedRoot": json.RawMessage(root),
		},
	})
	if a := e.st.Do(web, http.MethodPost, "/api/v1/signatures/anchors", e.st.Token(ops, scope.Scope{Inherit: true, Admin: true}), anchor,
		"Content-Type", "application/json"); a.Status != http.StatusCreated {
		t.Fatalf("the anchor: %d %s", a.Status, a.Body)
	}
	for repo, repository := range map[string]string{"npm-local": "github:acme/tools", "npm-claims": "acme/other"} {
		e.mustPublish(web, repo, e.tokA, pkg{Name: "acme-tools", Tarball: tgz, Sigstore: bundle, Manifest: func(m map[string]any) {
			m["repository"] = repository
		}})
	}

	const verdict = `SELECT COALESCE(string_agg(r.key || ' ' || s.state || ' ' || COALESCE(s.reason, '-') || ' ' || (s.publisher ->> 'repository'),
		', ' ORDER BY r.key), '')
		FROM signature_attachments a JOIN signatures s ON s.id = a.signature_id JOIN repositories r ON r.id = a.repo_id
		WHERE a.location = 'acme-tools/-/acme-tools-1.0.0.sigstore'`
	want := "npm-claims invalid publisher_mismatch https://github.com/acme/other, npm-local valid - https://github.com/acme/tools"
	deadline := time.Now().Add(20 * time.Second)
	got := ""
	for time.Now().Before(deadline) {
		if got = e.st.Text(verdict); got == want {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("the provenances read %q, want %q\n%s", got, want,
		e.st.SignatureDiagnosisOf(`s.id IN (SELECT a.signature_id FROM signature_attachments a WHERE a.location = $1)`, "acme-tools/-/acme-tools-1.0.0.sigstore"))
}
