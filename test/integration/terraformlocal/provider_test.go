//go:build integration

package terraformlocal

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

const (
	providerRepo = "tf-providers"
	providerBase = "/api/terraform/" + project + "/" + providerRepo + "/"
	providerName = "acme/inventory"
	providerRel  = "terraform-provider-inventory_0.3.0_"
	manifestJSON = `{"version":1,"metadata":{"protocol_versions":["6.0"]}}`
)

// providerPart is one file of a provider publish.
type providerPart struct {
	name string
	body []byte
}

// providerParts are the files of a publish of acme/inventory 0.3.0: the two fixture zips of the format's unit tests (a few hundred
// bytes each), the manifest and, with sums, the publisher's SHA256SUMS over the zips and its signature by the fixture key. zips
// overrides a platform's bytes ("linux_amd64").
func providerParts(t *testing.T, sums bool, zips map[string][]byte) []providerPart {
	t.Helper()
	var out []providerPart
	digests := map[string][32]byte{}
	for _, platform := range []string{"darwin_arm64", "linux_amd64"} {
		b, ok := zips[platform]
		if !ok {
			b = fixture(t, filepath.Join("provider", providerRel+platform+".zip"))
		}
		name := providerRel + platform + ".zip"
		out = append(out, providerPart{name, b})
		digests[name] = sha256.Sum256(b)
	}
	out = append(out, providerPart{providerRel + "manifest.json", []byte(manifestJSON)})
	if !sums {
		return out
	}
	names := make([]string, 0, len(digests))
	for n := range digests {
		names = append(names, n)
	}
	sort.Strings(names)
	var text bytes.Buffer
	for _, n := range names {
		fmt.Fprintf(&text, "%x  %s\n", digests[n], n)
	}
	sig, err := openpgp.DetachSignBinary(text.Bytes(), []*openpgp.Key{openpgptest.RSAKey(t)}, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return append(out, providerPart{providerRel + "SHA256SUMS", text.Bytes()}, providerPart{providerRel + "SHA256SUMS.sig", sig})
}

// publishProvider sends the parts as one multipart publish of acme/inventory 0.3.0.
func (e *env) publishProvider(token string, parts []providerPart) testenv.Answer {
	e.t.Helper()
	return e.publishProviderAs(token, providerName, parts)
}

// publishProviderAs sends the parts as one multipart publish of version 0.3.0 of the provider name, a namespace beside acme whose type
// is inventory, as the parts' names say.
func (e *env) publishProviderAs(token, name string, parts []providerPart) testenv.Answer {
	e.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for i, p := range parts {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="f%d"; filename=%q`, i, p.name))
		pw, err := w.CreatePart(h)
		if err != nil {
			e.t.Fatal(err)
		}
		if _, err := pw.Write(p.body); err != nil {
			e.t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		e.t.Fatal(err)
	}
	return e.st.Do(e.r, http.MethodPut, providerBase+"upload/providers/"+name+"/0.3.0", token, buf.Bytes(),
		"Content-Type", w.FormDataContentType())
}

// TestR_TF_006_AProviderIsPublishedSignedAndFetchedThroughItsGrants: a local Terraform repository created through the management API
// gets its signing key in the creation's transaction, sealed, with its audit event, and the management API's read on a replica of role
// api shows it (R-TF-008). A publish stores the version, signs Quader's SHA256SUMS with that key and keeps the publisher's signature
// below publisher/, where no route serves it; the same request again answers 200, other bytes 409, a bad zip and a SHA256SUMS that does
// not match 422 (R-TF-006). The download answer's three URLs carry a grant, read without a credential for a PAT and for a CI token, and
// are refused without it; SHA256SUMS.sig verifies with the key the answer names (R-TF-007).
//
// Integration, area terraformlocal: the two fixture zips of a few hundred bytes, an ECDSA key generated at the creation; 11.9 s
// measured with the two replicas' start and the CI exchange.
func TestR_TF_006_AProviderIsPublishedSignedAndFetchedThroughItsGrants(t *testing.T) {
	const audience, issuer = "http://" + testenv.DefaultHost, "gitlab-main"
	stub, err := oidcstub.New(oidcstub.Config{Audience: audience})
	if err != nil {
		t.Fatal(err)
	}
	run, ca, err := stub.StartSelfSigned()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	bundle := filepath.Join(t.TempDir(), "gitlab-ca.crt")
	if err := os.WriteFile(bundle, ca.CAPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	var tokD string
	// dave publishes as a developer of the project, which reaches the repository the test creates after the start. The issuer double
	// listens on the loopback address, which the egress policy denies by default.
	e := newEnvWith(t, envOptions{
		env: []string{`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.0/8","::1/128"]`},
		seed: func(st *testenv.Stack) {
			dave := st.User("dave")
			st.Member(project, dave, "developer")
			tokD = st.Token(dave, scope.Default())
		},
	})
	api := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})

	// The creation writes the key, sealed, and its event.
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories", e.tokAdmin,
		map[string]any{"key": providerRepo, "class": "local", "format": "terraform"}); a.Status != http.StatusCreated {
		t.Fatalf("the creation of the repository: %d %s", a.Status, a.Body)
	}
	// Sealed is the secrets envelope "v1:<key id>:<base64>" without the armor's header line, which no base64 can hold. The three letters
	// PGP alone are no test: they turn up by chance in the base64 of about one sealed key in seventy-five (1.35 % of 20,000 envelopes
	// of a generated key's size), which failed this test on a key that was sealed.
	row := e.st.Text(`SELECT k.fingerprint || ' ' || k.state || ' ' || k.algorithm || '/' || k.bits || ' ' ||
		(k.private_key LIKE 'v1:%:%' AND k.private_key NOT LIKE '%-----BEGIN PGP%')::text || ' ' ||
		(k.public_key LIKE '-----BEGIN PGP PUBLIC KEY BLOCK-----%')::text FROM tf_signing_keys k JOIN repositories r ON r.id = k.repo_id
		WHERE r.key = $1`, providerRepo)
	f := strings.Fields(row)
	if len(f) != 5 || f[1] != "primary" || f[2] != "19/256" || f[3] != "true" || f[4] != "true" {
		t.Fatalf("the key row %q, want one primary ECDSA P-256 key, sealed, with its armored public key", row)
	}
	fp := f[0]
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'terraform.signing_key.created' AND details->>'fingerprint' = $1
		AND details->>'state' = 'primary' AND details->>'algorithm' = 'ecdsa-p256'`, fp); n != 1 {
		t.Errorf("%d events of the key's creation, want 1", n)
	}
	keys := e.st.Do(api, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+providerRepo+"/terraform/signing-keys", tokD, nil)
	var list struct {
		Keys []struct{ Fingerprint, KeyID, State, PublicKey string }
	}
	if keys.Status != http.StatusOK || json.Unmarshal(keys.Body, &list) != nil || len(list.Keys) != 1 || list.Keys[0].Fingerprint != fp ||
		list.Keys[0].KeyID != fp[24:] || list.Keys[0].State != "primary" {
		t.Fatalf("the management read of the key on the api replica: %d %s", keys.Status, keys.Body)
	}
	certs, err := openpgp.ParseCertificates([]byte(list.Keys[0].PublicKey), time.Now(), openpgp.DefaultLimits())
	if err != nil || len(certs) != 1 {
		t.Fatalf("the public key of the read: %v", err)
	}

	// The publish, the same again, other bytes, a bad zip, a SHA256SUMS that does not match.
	pub := e.publishProvider(tokD, providerParts(t, true, nil))
	var answer struct{ KeyID string }
	if pub.Status != http.StatusCreated || json.Unmarshal(pub.Body, &answer) != nil || answer.KeyID != fp[24:] {
		t.Fatalf("the publish: %d %s", pub.Status, pub.Body)
	}
	if a := e.publishProvider(tokD, providerParts(t, false, nil)); a.Status != http.StatusOK {
		t.Errorf("the same zips again: %d %s", a.Status, a.Body)
	}
	// The version's details on the api replica (R-TF-013): the protocols, the key's ID and each platform's zh: and h1: as the publish
	// answered them, read from the format's rows.
	type platform struct{ OS, Arch, ZH, H1 string }
	ver := e.st.Do(api, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("terraform", providerName))+"/versions/0.3.0", tokD, nil)
	var details struct {
		Metadata struct {
			Protocols []string
			KeyID     string
			Platforms []platform
		}
	}
	var published struct{ Platforms []platform }
	if ver.Status != http.StatusOK || json.Unmarshal(ver.Body, &details) != nil || json.Unmarshal(pub.Body, &published) != nil {
		t.Fatalf("the version's details: %d %s", ver.Status, ver.Body)
	}
	if md := details.Metadata; len(md.Protocols) == 0 || md.KeyID != fp[24:] || len(md.Platforms) != 2 || len(published.Platforms) != 2 ||
		!slices.Contains(published.Platforms, md.Platforms[0]) || !slices.Contains(published.Platforms, md.Platforms[1]) {
		t.Errorf("the version's details %+v, want the protocols, the key %s and the platforms the publish answered %+v", md, fp[24:], published.Platforms)
	}
	darwin := fixture(t, filepath.Join("provider", providerRel+"darwin_arm64.zip"))
	if a := e.publishProvider(tokD, providerParts(t, false, map[string][]byte{"linux_amd64": darwin})); a.Status != http.StatusConflict ||
		!strings.Contains(string(a.Body), "terraform_version_exists") {
		t.Errorf("other bytes under the published version: %d %s", a.Status, a.Body)
	}
	if a := e.publishProvider(tokD, providerParts(t, false, map[string][]byte{"linux_amd64": []byte("not a zip")})); a.Status != http.StatusUnprocessableEntity ||
		!strings.Contains(string(a.Body), "terraform_invalid_archive") {
		t.Errorf("a bad zip: %d %s", a.Status, a.Body)
	}
	parts := providerParts(t, true, nil)
	parts[len(parts)-2].body = bytes.Replace(parts[len(parts)-2].body, []byte("  "), []byte("0  "), 1)
	if a := e.publishProvider(tokD, parts); a.Status != http.StatusUnprocessableEntity || !strings.Contains(string(a.Body), "terraform_checksums_mismatch") {
		t.Errorf("a SHA256SUMS that does not match: %d %s", a.Status, a.Body)
	}

	// The publisher's files are kept below publisher/ and never served.
	files := e.st.VersionFiles(providerRepo, providerName, "0.3.0")
	want := []string{"providers/acme/inventory/0.3.0/publisher/" + providerRel + "SHA256SUMS.sig"}
	for _, w := range append(want, "providers/acme/inventory/0.3.0/"+providerRel+"SHA256SUMS.sig") {
		if !slices.Contains(files, w) {
			t.Errorf("the version's files %v lack %s", files, w)
		}
	}
	if a := e.st.Do(e.r, http.MethodGet, providerBase+"v1/providers/"+providerName+"/0.3.0/publisher/"+providerRel+"SHA256SUMS.sig", tokD, nil); a.Status != http.StatusNotFound {
		t.Errorf("the publisher's signature through the protocol: %d, want 404", a.Status)
	}

	// The download answer's URLs, for a PAT and for a CI token.
	cit := e.ciToken(t, stub, issuer, bundle)
	for _, c := range []struct{ who, token string }{{"a PAT", tokD}, {"a CI token", cit}} {
		d := e.st.Do(e.r, http.MethodGet, providerBase+"v1/providers/"+providerName+"/0.3.0/download/linux/amd64", c.token, nil)
		var doc struct {
			DownloadURL         string `json:"download_url"`
			ShasumsURL          string `json:"shasums_url"`
			ShasumsSignatureURL string `json:"shasums_signature_url"`
			SigningKeys         struct {
				GPGPublicKeys []struct {
					KeyID      string `json:"key_id"`
					ASCIIArmor string `json:"ascii_armor"`
				} `json:"gpg_public_keys"`
			} `json:"signing_keys"`
		}
		if d.Status != http.StatusOK || json.Unmarshal(d.Body, &doc) != nil || len(doc.SigningKeys.GPGPublicKeys) != 1 ||
			doc.SigningKeys.GPGPublicKeys[0].KeyID != fp[24:] {
			t.Errorf("the download answer for %s: %d %s", c.who, d.Status, d.Body)
			continue
		}
		got := map[string][]byte{}
		for _, raw := range []string{doc.DownloadURL, doc.ShasumsURL, doc.ShasumsSignatureURL} {
			u, err := url.Parse(raw)
			if err != nil || !u.IsAbs() || u.Query().Get("qdr_sig") == "" {
				t.Errorf("a URL of the answer for %s: %q, want an absolute URL with a grant", c.who, raw)
				continue
			}
			a := e.st.Do(e.r, http.MethodGet, u.RequestURI(), "", nil)
			if a.Status != http.StatusOK {
				t.Errorf("%s through the grant of %s: %d %s", u.Path, c.who, a.Status, a.Body)
			}
			got[raw] = a.Body
			if a := e.st.Do(e.r, http.MethodGet, u.Path, "", nil); a.Status != http.StatusUnauthorized {
				t.Errorf("%s without the grant: %d, want 401", u.Path, a.Status)
			}
		}
		certs, err := openpgp.ParseCertificates([]byte(doc.SigningKeys.GPGPublicKeys[0].ASCIIArmor), time.Now(), openpgp.DefaultLimits())
		if err != nil {
			t.Fatalf("the key of the answer: %v", err)
		}
		if signer, err := openpgp.VerifyDetached(got[doc.ShasumsURL], got[doc.ShasumsSignatureURL], certs, time.Now(), openpgp.DefaultLimits()); err != nil || signer != fp {
			t.Errorf("SHA256SUMS.sig for %s: signer %q, %v; want %s", c.who, signer, err, fp)
		}
		linux := sha256.Sum256(fixture(t, filepath.Join("provider", providerRel+"linux_amd64.zip")))
		if !bytes.Equal(got[doc.DownloadURL], fixture(t, filepath.Join("provider", providerRel+"linux_amd64.zip"))) ||
			!strings.Contains(string(got[doc.ShasumsURL]), fmt.Sprintf("%x  %slinux_amd64.zip\n", linux, providerRel)) {
			t.Errorf("the zip or SHA256SUMS for %s differ from the published", c.who)
		}
	}

	// The repository's public keys, for whoever reads the repository.
	if a := e.st.Do(e.r, http.MethodGet, providerBase+"signing-key.asc", tokD, nil); a.Status != http.StatusOK ||
		!strings.HasPrefix(string(a.Body), "-----BEGIN PGP PUBLIC KEY BLOCK-----") {
		t.Errorf("signing-key.asc: %d %.80s", a.Status, a.Body)
	}
	if a := e.st.Do(e.r, http.MethodGet, providerBase+"signing-key.asc", "", nil); a.Status != http.StatusUnauthorized {
		t.Errorf("signing-key.asc without a credential: %d, want 401", a.Status)
	}
}

// ciToken exchanges a GitLab job's ID token of the issuer double for a CI token whose mapping grants read on acme/inventory in the
// provider repository (R-CI-007).
func (e *env) ciToken(t *testing.T, stub *oidcstub.Server, issuer, bundle string) string {
	t.Helper()
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/ci/issuers", e.tokAdmin, map[string]any{
		"name": issuer, "kind": "gitlab", "issuer": stub.Issuer(), "publicIssuer": false, "caBundleRef": "file:" + bundle,
	}); a.Status != http.StatusCreated {
		t.Fatalf("the issuer: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/ci/issuers/"+issuer+"/mappings", e.tokAdmin, map[string]any{
		"name": "providers", "priority": 10, "match": map[string]any{"claim": "namespace_id", "equals": "4711"},
		"grants": map[string]any{"inline": []any{map[string]any{
			"repositories": []string{project + "/" + providerRepo}, "packages": map[string]any{"include": []string{providerName}},
			"actions": []string{"read"},
		}}},
	}); a.Status != http.StatusCreated {
		t.Fatalf("the mapping: %d %s", a.Status, a.Body)
	}
	want := e.st.Number(`SELECT epoch FROM cluster_epoch WHERE area = $1`, cluster.AreaAuthz)
	idx, _ := e.r.App.Authorizer().(*authz.Engine)
	if idx == nil {
		t.Fatal("the replica has no grant index")
	}
	waitFor(t, "the replica's grant index at the mapping's epoch", 10*time.Second, func() bool { return idx.Epoch() >= want })
	subject, err := stub.Mint(oidcstub.MintOptions{}) // namespace_id 4711
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"grant_type": {ci.GrantTypeTokenExchange}, "subject_token_type": {ci.TokenTypeIDToken}, "subject_token": {subject}}
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/auth/oidc/token", "", []byte(form.Encode()), "Content-Type", "application/x-www-form-urlencoded")
	token, _ := a.JSON(t)["access_token"].(string)
	if a.Status != http.StatusOK || token == "" {
		t.Fatalf("the exchange: %d %s", a.Status, a.Body)
	}
	return token
}
