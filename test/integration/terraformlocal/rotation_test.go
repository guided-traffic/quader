//go:build integration

package terraformlocal

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_TF_021_TheSigningKeyRotatesAndTheReindexRebuildsAProvider: on a replica of role api, an administrator imports the next key of a
// repository with a stored provider version (a key that is no OpenPGP key is refused, a second next key too); the job terraform-resign
// that the creation queued signs the version with it, and its
// signature verifies under the next key while the download answer still names the primary key. The promotion retires the old key,
// erases its private key and records its event; from then on the download answer names the new key and points at its signature,
// which verifies over the unchanged SHA256SUMS, and the same key cannot be imported again. Two more provider versions, each with one zip
// in the trash since before the import, are restored on the api replica: the one restored during the overlap holds the next key's
// signature at once, so the promotion does not wait for it, and the one restored after the promotion is served under the new key at once;
// neither restore queues terraform-reindex (Q-TF-59). After the rows of the versions were lost, the job terraform-reindex rebuilds them
// from the stored files, signatures included, and the answer names the new key again (R-TF-011, R-TF-021).
//
// Integration, area terraformlocal: the two fixture zips of a few hundred bytes published as three providers, an ECDSA key generated at
// the creation and the RSA fixture of internal/openpgp/openpgptest for the import, so that each key signs with its own algorithm, three
// jobs; about 11 s with the two replicas' start.
func TestR_TF_021_TheSigningKeyRotatesAndTheReindexRebuildsAProvider(t *testing.T) {
	e := newEnv(t)
	api := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	mgmt := "/api/v1/projects/" + project + "/repositories/" + providerRepo
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories", e.tokAdmin,
		map[string]any{"key": providerRepo, "class": "local", "format": "terraform"}); a.Status != http.StatusCreated {
		t.Fatalf("the creation of the repository: %d %s", a.Status, a.Body)
	}
	if a := e.publishProvider(e.tokAdmin, providerParts(t, false, nil)); a.Status != http.StatusCreated {
		t.Fatalf("the publish: %d %s", a.Status, a.Body)
	}
	old := e.st.Text(`SELECT k.fingerprint FROM tf_signing_keys k JOIN repositories r ON r.id = k.repo_id WHERE r.key = $1`, providerRepo)
	// Two more providers of the same zips, each with its linux zip in the trash before the rotation starts.
	const overlap, late = "beta/inventory", "gamma/inventory"
	zipOf := func(name string) string { return "providers/" + name + "/0.3.0/" + providerRel + "linux_amd64.zip" }
	for _, name := range []string{overlap, late} {
		if a := e.publishProviderAs(e.tokAdmin, name, providerParts(t, false, nil)); a.Status != http.StatusCreated {
			t.Fatalf("the publish of %s: %d %s", name, a.Status, a.Body)
		}
		if a := e.st.Do(api, http.MethodDelete, mgmt+"/items?path="+url.QueryEscape(zipOf(name)), e.tokAdmin, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the trash of %s: %d %s", name, a.Status, a.Body)
		}
	}
	restore := func(name string) {
		t.Helper()
		a := e.st.Do(api, http.MethodPost, "/api/v1/trash-can/restorations", e.tokAdmin,
			map[string]any{"source": map[string]string{"repository": project + "/" + providerRepo, "path": zipOf(name)}})
		var res struct{ Restored, Skipped int }
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &res) != nil || res.Restored != 1 || res.Skipped != 0 {
			t.Fatalf("the restore of %s: %d %s", name, a.Status, a.Body)
		}
	}
	reindexes := func() int64 { return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'terraform-reindex'`) }
	waitJob := func(kind string) {
		t.Helper()
		waitFor(t, "the job "+kind, 30*time.Second, func() bool {
			return e.st.Number(`SELECT count(*) FROM job WHERE kind = $1 AND state = 'succeeded'`, kind) > 0 &&
				e.st.Number(`SELECT count(*) FROM job WHERE kind = $1 AND state NOT IN ('succeeded', 'failed', 'cancelled')`, kind) == 0
		})
	}

	// The next key, an operator's RSA key beside the generated ECDSA one, imported on the api replica; the creation queued the re-signing.
	secret := openpgptest.NextSecretArmored(t)
	if a := e.st.Do(api, http.MethodPost, mgmt+"/terraform/signing-keys", e.tokAdmin, map[string]any{"privateKey": "not a key"}); a.Status != http.StatusUnprocessableEntity ||
		!strings.Contains(string(a.Body), "terraform_key_unsupported") {
		t.Errorf("the import of what is no key: %d %s", a.Status, a.Body)
	}
	created := e.st.Do(api, http.MethodPost, mgmt+"/terraform/signing-keys", e.tokAdmin, map[string]any{"privateKey": string(secret)})
	var next struct{ Fingerprint, KeyID, State, Origin, PublicKey string }
	if created.Status != http.StatusCreated || json.Unmarshal(created.Body, &next) != nil || next.State != "next" || next.Origin != "imported" {
		t.Fatalf("the import of the next key: %d %s", created.Status, created.Body)
	}
	if a := e.st.Do(api, http.MethodPost, mgmt+"/terraform/signing-keys", e.tokAdmin, map[string]any{"generate": true}); a.Status != http.StatusConflict ||
		!strings.Contains(string(a.Body), "terraform_key_state") {
		t.Errorf("a second next key: %d %s", a.Status, a.Body)
	}
	waitJob("terraform-resign")
	if n := e.st.Number(`SELECT count(*) FROM tf_signatures WHERE fingerprint = $1`, next.Fingerprint); n != 1 {
		t.Fatalf("%d signatures by the next key, want 1", n)
	}
	if id := e.download(t, providerBase, old); id != old {
		t.Errorf("during the rotation the answer names %s, want the primary key", id)
	}
	sig := e.st.Do(e.r, http.MethodGet, providerBase+"v1/providers/"+providerName+"/0.3.0/"+providerRel+"SHA256SUMS."+next.KeyID+".sig", e.tokAdmin, nil)
	sums := e.st.Do(e.r, http.MethodGet, providerBase+"v1/providers/"+providerName+"/0.3.0/"+providerRel+"SHA256SUMS", e.tokAdmin, nil)
	certs, err := openpgp.ParseCertificates([]byte(next.PublicKey), time.Now(), openpgp.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if signer, err := openpgp.VerifyDetached(sums.Body, sig.Body, certs, time.Now(), openpgp.DefaultLimits()); sig.Status != http.StatusOK || err != nil || signer != next.Fingerprint {
		t.Errorf("the next key's signature: %d %q %v", sig.Status, signer, err)
	}

	// Restored during the overlap, after the job ran, a version holds the next key's signature at once: the promotion does not wait for it.
	restore(overlap)
	if n := e.st.Number(`SELECT count(*) FROM tf_signatures s JOIN repositories r ON r.id = s.repo_id WHERE r.key = $1 AND s.name = $2
		AND s.fingerprint = $3`, providerRepo, overlap, next.Fingerprint); n != 1 || reindexes() != 0 {
		t.Errorf("restored during the overlap: %d signatures by the next key, %d reindexes; want 1 and none", n, reindexes())
	}

	// The promotion.
	if a := e.st.Do(api, http.MethodPost, mgmt+"/terraform/signing-keys/promote", e.tokAdmin, nil); a.Status != http.StatusOK ||
		!strings.Contains(string(a.Body), `"state":"primary"`) {
		t.Fatalf("the promotion: %d %s", a.Status, a.Body)
	}
	if row := e.st.Text(`SELECT state || ' ' || (private_key IS NULL)::text FROM tf_signing_keys WHERE fingerprint = $1`, old); row != "retired true" {
		t.Errorf("the old key after the promotion: %q, want retired without its private key", row)
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'terraform.signing_key.promoted' AND details->>'newFingerprint' = $1
		AND details->>'oldFingerprint' = $2`, next.Fingerprint, old); n != 1 {
		t.Errorf("%d events of the promotion, want 1", n)
	}
	if id := e.download(t, providerBase, next.Fingerprint); id != next.Fingerprint {
		t.Errorf("after the promotion the answer names %s, want the new key", id)
	}
	// Restored after the promotion, a version is served under the new key at once.
	restore(late)
	for _, name := range []string{overlap, late} {
		if id := e.downloadOf(t, providerBase, name, next.Fingerprint); id != next.Fingerprint {
			t.Errorf("%s after the promotion is served under %s, want the new key", name, id)
		}
	}
	if n := reindexes(); n != 0 {
		t.Errorf("%d reindexes after the restores, want none", n)
	}
	if a := e.st.Do(api, http.MethodPost, mgmt+"/terraform/signing-keys", e.tokAdmin, map[string]any{"privateKey": string(secret)}); a.Status != http.StatusConflict ||
		!strings.Contains(string(a.Body), "terraform_key_in_use") {
		t.Errorf("the key imported again: %d %s", a.Status, a.Body)
	}

	// The rows of the version are lost; the reindex rebuilds them and the new key's signature.
	repoID := e.st.Number(`SELECT id FROM repositories WHERE key = $1`, providerRepo)
	rows := func() string {
		return e.st.Text(`SELECT string_agg(v.version || ' ' || v.signed_by || ' ' || array_to_string(v.protocols, ',') || ' ' || f.file || ' ' ||
			encode(f.sha256, 'hex') || ' ' || COALESCE(f.h1, ''), ',' ORDER BY f.file) FROM tf_versions v JOIN tf_files f USING (repo_id, name, version)
			WHERE v.repo_id = $1`, repoID)
	}
	want := rows()
	e.st.Exec(`DELETE FROM tf_versions WHERE repo_id = $1`, repoID)
	if a := e.st.Do(e.r, http.MethodPost, mgmt+"/reindex", e.tokAdmin, nil); a.Status != http.StatusAccepted {
		t.Fatalf("reindex: %d %s", a.Status, a.Body)
	}
	waitJob("terraform-reindex")
	if got := rows(); got != want {
		t.Errorf("the rows after the reindex:\n%s\nwant\n%s", got, want)
	}
	if id := e.download(t, providerBase, next.Fingerprint); id != next.Fingerprint {
		t.Errorf("after the reindex the answer names %s, want the new key", id)
	}
}

// download reads the download answer of acme/inventory 0.3.0 for linux_amd64 in the repository at base, fetches its SHA256SUMS and signature through their grants,
// verifies the signature under the key the answer names and answers that key's fingerprint.
func (e *env) download(t *testing.T, base, want string) string {
	t.Helper()
	return e.downloadOf(t, base, providerName, want)
}

// downloadOf is download of version 0.3.0 of the provider name.
func (e *env) downloadOf(t *testing.T, base, name, want string) string {
	t.Helper()
	d := e.st.Do(e.r, http.MethodGet, base+"v1/providers/"+name+"/0.3.0/download/linux/amd64", e.tokAdmin, nil)
	var doc struct {
		ShasumsURL          string `json:"shasums_url"`
		ShasumsSignatureURL string `json:"shasums_signature_url"`
		SigningKeys         struct {
			GPGPublicKeys []struct {
				KeyID      string `json:"key_id"`
				ASCIIArmor string `json:"ascii_armor"`
			} `json:"gpg_public_keys"`
		} `json:"signing_keys"`
	}
	if d.Status != http.StatusOK || json.Unmarshal(d.Body, &doc) != nil || len(doc.SigningKeys.GPGPublicKeys) != 1 {
		t.Fatalf("the download answer: %d %s", d.Status, d.Body)
	}
	fetch := func(raw string) []byte {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		a := e.st.Do(e.r, http.MethodGet, u.RequestURI(), "", nil)
		if a.Status != http.StatusOK {
			t.Fatalf("%s through its grant: %d %s", u.Path, a.Status, a.Body)
		}
		return a.Body
	}
	certs, err := openpgp.ParseCertificates([]byte(doc.SigningKeys.GPGPublicKeys[0].ASCIIArmor), time.Now(), openpgp.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	signer, err := openpgp.VerifyDetached(fetch(doc.ShasumsURL), fetch(doc.ShasumsSignatureURL), certs, time.Now(), openpgp.DefaultLimits())
	if err != nil || signer[24:] != doc.SigningKeys.GPGPublicKeys[0].KeyID {
		t.Fatalf("the signature at %s does not verify under the key the answer names (%s, want %s): %v", doc.ShasumsSignatureURL, signer, want, err)
	}
	return signer
}
