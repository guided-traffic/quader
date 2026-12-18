//go:build integration

package npm

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_SIG_028_ALocalDocumentNamesTheProvenanceTheEndpointServes: the committed provenance of acme-tools@1.0.0 (testdata/provenance, a
// bundle of a virtual Sigstore whose root the test stores as the public root in use), published to npm-local with its tarball. Once the
// signature job vouches for it under sigstore-public, the document of npm-local and that of the virtual repository npm-all over it name
// dist.attestations at their own attestations endpoint, as npmjs.org does, and the endpoint serves the bundle; once a block of its signer
// turns its trust verdict, both stop naming it (Q-SIG-103 revised: the job raises the package's revision with the verdict). The same
// bundle held to another repository in npm-claims (R-SIG-084) is named and served alike, and its document stops naming it with the same
// block, which writes no verdict of it (Q-SIG-103). Integration, about 1 s after the stack and its one replica (2 to 3 s in all), a
// tarball of 208 bytes and a bundle of 6.4 KB published twice.
func TestR_SIG_028_ALocalDocumentNamesTheProvenanceTheEndpointServes(t *testing.T) {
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
	e.st.Repository("npm-all", "virtual", "npm", `{}`)
	e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
		SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = 'npm-all' AND m.key = 'npm-local'`)
	e.st.Policy("npm-all-readers", []string{"read"}, []string{"npm-all"}, e.alice)
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	// The release's shipped anchors, which quader migrate writes and the stack does not, sigstore-public switched on; the fixture's
	// Sigstore is the public one in use: a stored root newer than the release's snapshot (R-SIG-017).
	if err := e.st.DeclareWith(func(*config.Config) {}); err != nil {
		t.Fatal(err)
	}
	e.st.Exec(`UPDATE signature_anchors SET enabled = true WHERE scope = 'shipped' AND key = 'sigstore-public'`)
	e.st.Exec(`INSERT INTO signature_trust_roots (name, document, tuf_version_number) VALUES ('trusted_root.json', $1, 9223372036854775807)
		ON CONFLICT (name) DO UPDATE SET document = EXCLUDED.document, tuf_version_number = EXCLUDED.tuf_version_number`, root)
	env := []string{"QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_API_RATE_LIMITS_ENABLED=false"}
	// One replica serves the requests and runs the signature job.
	web := e.st.Start(t, testenv.ReplicaOptions{Name: "all-a", Role: "all", Env: env})

	// The same tarball and bundle in npm-claims, whose version names another repository: the provenance is held there (R-SIG-084,
	// H-3313), invalid without a trust row, and still served and named while no block matches its signer.
	for repo, repository := range map[string]string{"npm-local": "github:acme/tools", "npm-claims": "acme/other"} {
		e.mustPublish(web, repo, e.tokA, pkg{Name: "acme-tools", Tarball: tgz, Sigstore: bundle, Manifest: func(m map[string]any) {
			m["repository"] = repository
		}})
	}

	// named is the dist.attestations of acme-tools@1.0.0 in the document of a repository, "" for none, with the endpoint's URL beside
	// the tarball's written as "<registry>".
	named := func(repo string) string {
		t.Helper()
		a := e.get(web, repo, "acme-tools", e.tokA, "Accept", "application/vnd.npm.install-v1+json")
		if a.Status != http.StatusOK {
			t.Fatalf("the document of %s: %d %s", repo, a.Status, a.Body)
		}
		var doc struct {
			Versions map[string]struct {
				Dist struct {
					Tarball      string          `json:"tarball"`
					Attestations json.RawMessage `json:"attestations"`
				} `json:"dist"`
			} `json:"versions"`
		}
		if err := json.Unmarshal(a.Body, &doc); err != nil {
			t.Fatal(err)
		}
		d := doc.Versions["1.0.0"].Dist
		if len(d.Attestations) == 0 {
			return ""
		}
		var att map[string]any // its members in one order
		if err := json.Unmarshal(d.Attestations, &att); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(att)
		return strings.ReplaceAll(string(b), strings.TrimSuffix(d.Tarball, "acme-tools/-/acme-tools-1.0.0.tgz"), "<registry>")
	}
	wait := func(what string, want map[string]string) {
		t.Helper()
		got := map[string]string{}
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			same := true
			for repo, w := range want {
				if got[repo] = named(repo); got[repo] != w {
					same = false
				}
			}
			if same {
				return
			}
		}
		t.Fatalf("%s: the documents name %q, want %q\n%s", what, got, want, e.st.SignatureDiagnosis("npm-local", "acme-tools/-/acme-tools-1.0.0.tgz"))
	}
	const at = `{"provenance":{"predicateType":"https://slsa.dev/provenance/v1"},"url":"<registry>-/npm/v1/attestations/acme-tools@1.0.0"}`

	wait("the verdict under sigstore-public", map[string]string{"npm-local": at, "npm-all": at, "npm-claims": at})
	for _, repo := range []string{"npm-local", "npm-claims"} {
		if a := e.get(web, repo, "-/npm/v1/attestations/acme-tools@1.0.0", e.tokA); a.Status != http.StatusOK {
			t.Fatalf("the attestations the document of %s names: %d %s", repo, a.Status, a.Body)
		}
	}

	block, _ := json.Marshal(map[string]string{
		"kind": "identity", "value": `https://github\.com/acme/tools/.*`, "issuer": "https://token.actions.githubusercontent.com",
		"reason": "the workflow was taken over",
	})
	if a := e.st.Do(web, http.MethodPost, "/api/v1/signatures/blocks", e.st.Token(ops, scope.Scope{Inherit: true, Admin: true}), block,
		"Content-Type", "application/json"); a.Status != http.StatusCreated {
		t.Fatalf("the block: %d %s", a.Status, a.Body)
	}
	// The held provenance's block is read by the endpoint when it answers, and has no trust row to write: the trust step the block woke
	// raises its package's revision too (Q-SIG-103), so no document names what the endpoint no longer serves.
	wait("the signer blocked", map[string]string{"npm-local": "", "npm-all": "", "npm-claims": ""})
	for _, repo := range []string{"npm-local", "npm-claims"} {
		if a := e.get(web, repo, "-/npm/v1/attestations/acme-tools@1.0.0", e.tokA); a.Status != http.StatusNotFound {
			t.Fatalf("the attestations of a blocked signer in %s: %d %s", repo, a.Status, a.Body)
		}
	}
}
