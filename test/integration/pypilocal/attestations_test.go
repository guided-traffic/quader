//go:build integration

package pypilocal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/profile"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// The fixtures of the attested upload (internal/formats/pypi/testdata): a wheel of acme-tools 1.0 (564 bytes) and, made once by
// internal/tools/sigstorefixtures with one virtual Sigstore whose trusted_root.json lies beside them, three attestation objects of about
// 6 KB: of the wheel by acme/tools' workflow release.yml, of the wheel under another file's name, and of the wheel by acme/other's
// release.yml. No Sigstore package is imported and no request leaves the stack.
const (
	fixtures      = "../../../internal/formats/pypi/testdata/"
	attestedWheel = "acme_tools-1.0-py3-none-any.whl"
	// githubIssuer is GitHub Actions' issuer, which the OIDC double announces here, so that the statement Quader writes of the job names
	// github.com as the certificates of the virtual Sigstore do (signatures.md R-SIG-082).
	githubIssuer = "https://token.actions.githubusercontent.com"
	refused      = "signature.attestation_refused"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(fixtures + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_PYPI_026_AnUploadsAttestationsAreCheckedBeforeTheFileIsStored: a GitHub Actions job of acme/tools running release.yml uploads
// the wheel with its attestation of a virtual Sigstore whose root is an installation anchor: the file is stored with its provenance,
// served with its media type, and the worker reads the attestation valid (R-PYPI-027). An attestation that names another file, one of
// acme/other's workflow and the valid one through a person's token are each refused 400 attestation_invalid, store nothing and record
// signature.attestation_refused once. The page names the provenance by its absolute URL (R-PYPI-028), and so does that of a repository
// which held the wheel without it once a copy brought it (R-PYPI-012). The provenance goes with its file; a delete of it alone is 409.
//
// Integration, area pypilocal: the wheel of 564 bytes and about 19 KB of attestations, committed; the issuer double on the loopback; a
// few seconds with the replica's start and the worker's check.
func TestR_PYPI_026_AnUploadsAttestationsAreCheckedBeforeTheFileIsStored(t *testing.T) {
	e := newEnvWith(t,
		// the issuer double listens on the loopback address, which the egress policy denies by default
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.0/8"]`, "QUADER_CLUSTER_EPOCH_POLL_INTERVAL=300ms")
	wheel := fixture(t, attestedWheel)
	e.virtualSigstoreAnchor(fixture(t, "trusted_root.json"))
	cit := e.githubJobToken("acme/tools", "release.yml")
	field := func(names ...string) string {
		var objs []string
		for _, n := range names {
			objs = append(objs, string(fixture(t, n)))
		}
		return "[" + strings.Join(objs, ", ") + "]"
	}
	plain := twine("acme-tools", "1.0", attestedWheel, wheel)
	attested := func(names ...string) form { return plain.plus("attestations", field(names...)) }

	t.Run("R-PYPI-026 refused: another file, another workflow, a person's token", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct {
			name, token, attestation, reason string
		}{
			{"an attestation of another file", cit, "acme_tools-2.0-py3-none-any.whl.attestation", "subject_mismatch"},
			{"an attestation of acme/other's workflow", cit, "acme_other-release.attestation", "publisher_mismatch"},
			{"an upload with a person's token", e.tokA, attestedWheel + ".attestation", "publisher_unknown"},
		} {
			before := e.refusals()
			a := e.upload(c.token, base, attested(c.attestation))
			wantLine(t, a, http.StatusBadRequest, "attestation_invalid")
			if !strings.Contains(string(a.Body), ": Attestation 1: ") || !strings.Contains(string(a.Body), "("+c.reason+")") {
				t.Errorf("%s: the answer %q names no attestation 1 and reason %s", c.name, a.Body, c.reason)
			}
			if n := e.items("packages/acme-tools/" + attestedWheel); n != 0 {
				t.Fatalf("%s: the refused upload stored its file", c.name)
			}
			testenv.WaitFor(t, c.name+": its event", 10*time.Second, func() bool { return e.refusals() == before+1 })
			if got := e.st.Text(`SELECT details->>'reason' FROM audit_event WHERE action = $1 ORDER BY occurred_at DESC, id DESC LIMIT 1`, refused); got != c.reason {
				t.Errorf("%s: the event's reason %q, want %s", c.name, got, c.reason)
			}
		}
	})

	t.Run("R-PYPI-027 the attested upload keeps its provenance, and the worker reads it valid", func(t *testing.T) {
		e := e.at(t)
		if a := e.upload(cit, base, attested(attestedWheel+".attestation")); a.Status != http.StatusOK {
			t.Fatalf("the attested upload: %d %s", a.Status, a.Body)
		}
		prov := e.get(e.tokC, "packages/acme-tools/"+attestedWheel+".provenance")
		var doc struct {
			Version int `json:"version"`
			Bundles []struct {
				Publisher    map[string]any    `json:"publisher"`
				Attestations []json.RawMessage `json:"attestations"`
			} `json:"attestation_bundles"`
		}
		if prov.Status != http.StatusOK || prov.Header.Get("Content-Type") != "application/vnd.pypi.integrity.v1+json" ||
			json.Unmarshal(prov.Body, &doc) != nil || doc.Version != 1 || len(doc.Bundles) != 1 || len(doc.Bundles[0].Attestations) != 1 {
			t.Fatalf("the provenance: %d %s %s", prov.Status, prov.Header.Get("Content-Type"), prov.Body)
		}
		if p := doc.Bundles[0].Publisher; p["kind"] != "GitHub" || p["repository"] != "acme/tools" || p["workflow"] != "release.yml" {
			t.Fatalf("the provenance's publisher %v", p)
		}
		if got := e.st.Text(`SELECT encode(provenance_sha256, 'hex') FROM pypi_files WHERE filename = $1`, attestedWheel); got != sha256Hex(prov.Body) {
			t.Fatalf("the file's row records the provenance %q", got)
		}
		// R-PYPI-028: the page names the provenance it serves, by its absolute URL on the address it was read through.
		if pg, _ := e.page(e.tokC, "acme-tools"); len(pg.Files) != 1 || pg.Files[0].Provenance == nil ||
			*pg.Files[0].Provenance != "http://"+testenv.DefaultHost+base+"packages/acme-tools/"+attestedWheel+".provenance" {
			t.Fatalf("the page names the provenance %+v", pg.Files)
		}
		e.wantValidAttestation()
	})

	t.Run("R-PYPI-012 a provenance that a copy brings to a held file is named at it", func(t *testing.T) {
		e := e.at(t)
		aProvenanceThatArrivesLater(t, e, plain)
	})

	t.Run("R-SIG-063 the provenance passes the gate", func(t *testing.T) {
		e := e.at(t)
		// R-SIG-063: under the repository's signature gate the provenance passes as the signature file the verifier read, although
		// its objects are its attestations, each keyed by its own digest. The replica reads the setting at once rather than at its
		// next poll of the change.
		e.onlyVerified()
		if a := e.get(e.tokC, "packages/acme-tools/"+attestedWheel+".provenance"); a.Status != http.StatusOK {
			t.Fatalf("the provenance under the gate: %d %s", a.Status, a.Body)
		}
	})

	t.Run("R-PYPI-027 a delete of the provenance alone is 409; it goes with its file", func(t *testing.T) {
		e := e.at(t)
		files := "/files/" + project + "/" + repo + "/packages/acme-tools/"
		if a := e.st.Do(e.r, http.MethodDelete, files+attestedWheel+".provenance", e.tokA, nil); a.Status != http.StatusConflict {
			t.Fatalf("the delete of the provenance alone: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodDelete, files+attestedWheel, e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete of the wheel: %d %s", a.Status, a.Body)
		}
		if n := e.items("packages/acme-tools/" + attestedWheel + ".provenance"); n != 0 {
			t.Fatal("the provenance outlived its file")
		}
	})
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// plus returns the form with a field added before the file.
func (f form) plus(name, value string) form {
	out := form{filename: f.filename, content: f.content, fields: append([][2]string(nil), f.fields...)}
	out.fields = append(out.fields, [2]string{name, value})
	return out
}

// refusals counts the events of a refused attestation.
func (e *env) refusals() int64 {
	return e.st.Number(`SELECT count(*) FROM audit_event WHERE action = $1`, refused)
}

// virtualSigstoreAnchor makes the root of the fixtures' virtual Sigstore an installation anchor of its GitHub identities.
func (e *env) virtualSigstoreAnchor(trustedRoot []byte) {
	e.t.Helper()
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/signatures/anchors", e.tokAdmin, map[string]any{
		"key": "virtual-sigstore", "title": "Virtual Sigstore", "kind": "sigstore",
		"sigstore": map[string]any{
			"issuer": githubIssuer, "identityPattern": "https://github.com/acme/.*", "trustRoot": "own", "trustedRoot": json.RawMessage(trustedRoot),
		},
	}); a.Status != http.StatusCreated {
		e.t.Fatalf("the anchor: %d %s", a.Status, a.Body)
	}
}

// onlyVerified switches the repository's signature gate on in its row and drops the replica's snapshot of the repositories, so that
// its next request reads the gate. The row is written directly: the API's write of the document would also enforce the package
// ownership the seeded row leaves unset, and the CI job's claim would then refuse the people of the next case.
func (e *env) onlyVerified() {
	e.t.Helper()
	e.st.Exec(`UPDATE repositories SET config = config || '{"signatures": {"onlyVerified": true}}'::jsonb WHERE key = $1`, repo)
	e.r.App.Caches().FlushArea(cluster.AreaRepoConfig, "test")
}

// githubJobToken is the token of a GitHub Actions job of repository running workflow: an issuer of the OIDC double that announces
// GitHub's issuer (its discovery read from the double), a mapping of the project pinned on the repository's ID that may read and deploy
// the repository, and the exchange of an ID token of the double with the claims of GitHub's profile.
func (e *env) githubJobToken(repository, workflow string) string {
	t := e.t
	t.Helper()
	stub, err := oidcstub.New(oidcstub.Config{Audience: "http://quader.test"})
	if err != nil {
		t.Fatal(err)
	}
	run, ca, err := stub.StartSelfSigned()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	if err := stub.SetFault(oidcstub.Fault{IssuerMismatch: githubIssuer}); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "github-ca.crt")
	if err := os.WriteFile(bundle, ca.CAPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/ci/issuers", e.tokAdmin, map[string]any{
		"name": "github-actions", "kind": "github", "issuer": githubIssuer, "discoveryUrl": stub.DiscoveryURL(),
		"caBundleRef": "file:" + bundle, "availableToProjects": true,
	}); a.Status != http.StatusCreated {
		t.Fatalf("issuer: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/ci/mappings", e.tokAdmin, map[string]any{
		"name": "publish", "priority": 100, "issuer": "github-actions",
		"match": map[string]any{"all": []any{
			map[string]any{"claim": "repository_id", "equals": "74"}, map[string]any{"claim": "ref_protected", "equals": true},
		}},
		"grants": map[string]any{"inline": []any{map[string]any{"repositories": []string{repo}, "packages": map[string]any{"include": []string{"**"}}, "actions": []string{"read", "deploy"}}}},
	}); a.Status != http.StatusCreated {
		t.Fatalf("mapping: %d %s", a.Status, a.Body)
	}
	want := e.st.Number(`SELECT epoch FROM cluster_epoch WHERE area = $1`, cluster.AreaAuthz)
	eng, _ := e.r.App.Authorizer().(*authz.Engine)
	if eng == nil {
		t.Fatal("the replica has no grant index")
	}
	testenv.WaitFor(t, "the grant index at the epoch of the database", 10*time.Second, func() bool { return eng.Epoch() >= want })

	p, ok := profile.ByID("github")
	if !ok {
		t.Fatal("no profile github")
	}
	ref := repository + "/.github/workflows/" + workflow + "@refs/heads/main"
	subject, err := stub.Mint(oidcstub.MintOptions{Base: p.Fixture.Claims, Claims: map[string]any{
		"iss": githubIssuer, "aud": "http://quader.test", "repository": repository, "repository_owner": strings.Split(repository, "/")[0],
		"workflow_ref": ref, "job_workflow_ref": ref, "sub": "repo:" + repository + ":ref:refs/heads/main",
	}})
	if err != nil {
		t.Fatal(err)
	}
	f := url.Values{"grant_type": {ci.GrantTypeTokenExchange}, "subject_token_type": {ci.TokenTypeIDToken}, "subject_token": {subject}}
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/auth/oidc/token", "", []byte(f.Encode()), "Content-Type", "application/x-www-form-urlencoded")
	var tok struct {
		Token string `json:"access_token"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &tok) != nil || tok.Token == "" {
		t.Fatalf("exchange: %d %s", a.Status, a.Body)
	}
	return tok.Token
}

// wantValidAttestation waits for the worker's check of the stored attestation and reads it valid in the version's signatures.
func (e *env) wantValidAttestation() {
	e.t.Helper()
	path := "/api/v1/packages/" + view.ID("pypi", "acme-tools") + "/versions/1/signatures?repository=" + url.QueryEscape(project+"/"+repo)
	var last testenv.Answer
	testenv.WaitFor(e.t, "the attestation checked valid", 20*time.Second, func() bool {
		last = e.st.Do(e.r, http.MethodGet, path, e.tokAdmin, nil)
		var rep struct {
			Repositories []struct {
				Signatures []struct {
					State  string `json:"state"`
					Scheme string `json:"scheme"`
				} `json:"signatures"`
			} `json:"repositories"`
		}
		if last.Status != http.StatusOK || json.Unmarshal(last.Body, &rep) != nil {
			return false
		}
		for _, r := range rep.Repositories {
			for _, s := range r.Signatures {
				if s.Scheme == "pep740" && s.State == "valid" {
					return true
				}
			}
		}
		return false
	})
}
