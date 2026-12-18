//go:build integration

package npm

import (
	"crypto/sha1" //nolint:gosec // the document announces the legacy shasum npm's documents carry
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"testing"
	"testing/fstest"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub"
)

// TestR_SIG_084_ARemoteProvenanceIsHeldToTheRepositoryItsDocumentNames: the committed provenance of PY-P7's area test (testdata/provenance,
// a bundle of the virtual Sigstore signed for the workflow of acme/tools, its root an installation anchor) served by two upstreams
// beside the tarball it covers: npm-remote's upstream names the version's repository "github:acme/tools", a second upstream (a mirror
// that rewrote the document) names git+https://github.com/acme/other.git behind a remote of its own. A document and a tarball fetched
// through each remote store the version's attestations in the background: through npm-remote the provenance reads valid, held to
// https://github.com/acme/tools; through the mirror's remote invalid, publisher_mismatch (R-SIG-080, Q-SIG-455). Integration, about 1 s
// after the stack, a tarball of 208 bytes and a bundle of 6.4 KB from each upstream.
func TestR_SIG_084_ARemoteProvenanceIsHeldToTheRepositoryItsDocumentNames(t *testing.T) {
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile("testdata/provenance/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	tgz, bundle, root := read("acme-tools-1.0.0.tgz"), read("acme-tools-1.0.0.sigstore"), read("trusted_root.json")
	const spec = "acme-tools@1.0.0"
	upstream := func(repository string) fs.FS {
		sum := sha1.Sum(tgz) //nolint:gosec // see the import
		doc, err := json.Marshal(map[string]any{
			"name": "acme-tools", "dist-tags": map[string]string{"latest": "1.0.0"},
			"time": map[string]string{"created": "2026-12-01T00:00:00.000Z", "modified": "2026-12-01T00:00:00.000Z", "1.0.0": "2026-12-01T00:00:00.000Z"},
			"versions": map[string]any{"1.0.0": map[string]any{
				"name": "acme-tools", "version": "1.0.0", "repository": json.RawMessage(repository),
				"dist": map[string]any{
					"integrity": integrityOf(tgz), "shasum": hex.EncodeToString(sum[:]),
					"tarball":      "https://registry.npmjs.org/acme-tools/-/acme-tools-1.0.0.tgz",
					"attestations": map[string]any{"url": "https://registry.npmjs.org/-/npm/v1/attestations/" + spec, "provenance": map[string]string{"predicateType": "https://slsa.dev/provenance/v1"}},
				},
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return fstest.MapFS{"acme-tools/document.json": {Data: doc}, "acme-tools/acme-tools-1.0.0.tgz": {Data: tgz}}
	}
	att, err := json.Marshal(map[string]any{"attestations": []any{
		map[string]any{"predicateType": "https://slsa.dev/provenance/v1", "bundle": json.RawMessage(bundle)},
	}})
	if err != nil {
		t.Fatal(err)
	}

	r := newRemoteEnv(t, remoteOptions{Recorded: upstream(`"github:acme/tools"`)})
	r.stub.SetAttestations(spec, att)
	// The mirror: a second upstream with the same tarball and provenance, whose document names another repository.
	mirror, err := npmstub.New(npmstub.Config{Recorded: upstream(`{"type":"git","url":"git+https://github.com/acme/other.git"}`)})
	if err != nil {
		t.Fatal(err)
	}
	mirror.SetAttestations(spec, att)
	run, err := mirror.Start("127.0.0.1:0", r.ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	const rMirror = "npm-mirror"
	r.st.Repository(rMirror, "remote", "npm", r.remoteConfig(3600, map[string]any{"url": run.URL + "/"}, nil))
	r.st.Policy("npm-mirror-readers", []string{"read"}, []string{rMirror}, r.alice)

	web := r.start(1)[0]
	r.st.Start(t, testenv.ReplicaOptions{Name: "worker-a", Role: "worker", Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})
	anchor, _ := json.Marshal(map[string]any{
		"key": "virtual-sigstore", "title": "Virtual Sigstore", "kind": "sigstore",
		"sigstore": map[string]any{
			"issuer": "https://token.actions.githubusercontent.com", "identityPattern": ".*", "trustRoot": "own",
			"trustedRoot": json.RawMessage(root),
		},
	})
	if a := r.st.Do(web, http.MethodPost, "/api/v1/signatures/anchors", r.opsPAT, anchor, "Content-Type", "application/json"); a.Status != http.StatusCreated {
		t.Fatalf("the anchor: %d %s", a.Status, a.Body)
	}
	for _, repo := range []string{rRemote, rMirror} {
		doc := r.view(web, repo, "acme-tools", r.tokA)
		if doc.Status != http.StatusOK {
			t.Fatalf("the document through %s: %d %s", repo, doc.Status, doc.Body)
		}
		if a := r.install(web, tarballsOf(t, doc)["1.0.0"], r.tokA); a.Status != http.StatusOK {
			t.Fatalf("the tarball through %s: %d %s", repo, a.Status, a.Body)
		}
	}

	const verdict = `SELECT COALESCE(string_agg(r.key || ' ' || s.state || ' ' || COALESCE(s.reason, '-') || ' ' || COALESCE(s.publisher ->> 'repository', '-'),
		', ' ORDER BY r.key), '')
		FROM signature_attachments a JOIN signatures s ON s.id = a.signature_id JOIN repositories r ON r.id = a.repo_id
		WHERE a.location = '-/npm/v1/attestations/acme-tools@1.0.0#/attestations/0'`
	want := "npm-mirror invalid publisher_mismatch https://github.com/acme/other, npm-remote valid - https://github.com/acme/tools"
	deadline := time.Now().Add(20 * time.Second)
	got := ""
	for time.Now().Before(deadline) {
		if got = r.st.Text(verdict); got == want {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("the provenances read %q, want %q\n%s", got, want,
		r.st.SignatureDiagnosisOf(`s.id IN (SELECT a.signature_id FROM signature_attachments a WHERE a.location = $1)`, "-/npm/v1/attestations/acme-tools@1.0.0#/attestations/0"))
}
