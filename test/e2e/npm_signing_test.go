//go:build e2e

package e2e

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1" //nolint:gosec // npm's dist.shasum is SHA-1
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/signatures/shipped"
	"github.com/guided-traffic/quader/internal/signing/signingtest"
)

// The keys of signatures.md R-SIG-050's end-to-end case: a remote of the counting test upstream that announces the registry key of
// registry.npmjs.org which signed left-pad's recorded versions, and a virtual repository over npm-local and that remote. Both are the
// case's own, so that no keys document another test stored of npm-remote stands in its way.
const (
	npmSignedRemoteKey = "npm-signed-remote"
	npmSignedKey       = "npm-signed"
	// npmjsLeftPadKeyID is the key of registry.npmjs.org that signed left-pad's recorded versions, from the release's snapshot of npm's keys.
	npmjsLeftPadKeyID = "SHA256:jl3bwswu80PjjokCgh0o2w5c2U4LhQAE57gj9cz1kzA"
)

// TestNPMSignatures_R_SIG_050_NpmAuditSignaturesVerifiesALocalAndAnUpstreamPackage: with a signing identity of the installation, a
// package npm publishes to npm-local through the virtual repository carries Quader's registry signature, and `npm audit signatures` in
// a project that installed it and left-pad of the test upstream through that virtual repository exits 0 with both verified: Quader's
// key and the upstream's in the union of the virtual repository's keys (R-SIG-050, H-1176). The identity is imported by the test and
// removed at its end, so the other cases see an installation without one. npm reads a registry's keys from the public Sigstore TUF
// repository first (H-1184): the client pod reaches it. End to end, about 6 s beside the publish and the install, a package of a few
// hundred bytes and left-pad's recorded tarball.
func TestNPMSignatures_R_SIG_050_NpmAuditSignaturesVerifiesALocalAndAnUpstreamPackage(t *testing.T) {
	fx := npmFx(t)
	adm := fx.adm
	sc := stub(t)
	start := time.Now() // the fixture and the scatter profile are the set's; what follows is the case's own cost
	defer func() {
		t.Logf("the case took %s beside the set's fixture", time.Since(start).Round(100*time.Millisecond))
	}()

	keys := npmjsKeysDocument(t)
	sc.send(t, http.MethodPost, "/-/stub/keys", keys)
	t.Cleanup(func() { sc.send(t, http.MethodPost, "/-/stub/keys", nil) })

	for _, body := range []map[string]any{
		{"key": npmSignedRemoteKey, "class": "remote", "format": "npm", "remote": map[string]any{"url": "https://" + fx.stubHost + "/"}},
		{
			"key": npmSignedKey, "class": "virtual", "format": "npm",
			"virtual": map[string]any{"members": []string{npmLocalKey, npmSignedRemoteKey}, "deployTarget": npmLocalKey},
		},
	} {
		r, err := adm.send(http.MethodPost, reposRoute, body)
		if err != nil {
			t.Fatal(err)
		}
		r.want(t, "create "+body["key"].(string), 201, 409)
	}
	ensurePolicy(t, adm, npmPublisher+"-signed", []string{npmSignedRemoteKey, npmSignedKey}, [2]any{"sa:" + npmPublisher, []string{"read"}})

	ca := signingtest.NewCA(t, "Quader end-to-end")
	leaf, key := ca.Issue(t, signingtest.Leaf{})
	var installed struct {
		ID       int64  `json:"id"`
		State    string `json:"state"`
		NpmKeyID string `json:"npmKeyId"`
	}
	adm.do(http.MethodPost, "/api/v1/signing/identity/import", map[string]any{
		"key": string(signingtest.KeyPEM(t, key)), "chain": string(ca.ChainPEM(leaf)), "ca": string(ca.RootPEM()),
	}).want(t, "import the signing identity", 201).JSON(t, &installed)
	t.Cleanup(func() {
		adm.do(http.MethodDelete, "/api/v1/signing/identity", nil).want(t, "remove the signing identity", 204, 404)
	})
	if installed.State != "current" {
		t.Fatalf("the imported identity is %s; another identity is current on this installation", installed.State)
	}

	c := newNPMClient(t, fx, "npm12", 0)
	c.registryKey = npmSignedKey
	name := c.pkg("signed", true)
	c.publish(name, "1.0.0")
	deadline := time.Now().Add(30 * time.Second)
	for {
		var d struct {
			Versions map[string]struct {
				Dist struct {
					Signatures []struct {
						KeyID string `json:"keyid"`
					} `json:"signatures"`
				} `json:"dist"`
			} `json:"versions"`
		}
		r := fx.publisherGet(t, npmAddr(npmSignedKey)+"/"+url.PathEscape(name))
		if r.Status == http.StatusOK && json.Unmarshal(r.Body, &d) == nil {
			if s := d.Versions["1.0.0"].Dist.Signatures; len(s) == 1 && s[0].KeyID == installed.NpmKeyID {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s@1.0.0 carries no signature of the identity %s after 30 s: %s", name, installed.NpmKeyID, r)
		}
		time.Sleep(250 * time.Millisecond)
	}

	dir := c.project("audit-signatures", map[string]any{"dependencies": map[string]string{name: "1.0.0", "left-pad": "1.3.0"}})
	c.configure(dir)
	c.must(dir, "install", "--no-audit")
	r := c.run(dir, "audit", "signatures")
	t.Logf("npm audit signatures exited %d in %s:\n%s", r.Code, r.Dur.Round(10*time.Millisecond), tailLines(r.Out, 20))
	if r.Code != 0 || !strings.Contains(r.Out, "2 packages have verified registry signatures") {
		t.Fatalf("npm audit signatures exited %d:\n%s", r.Code, tailLines(r.Out, 40))
	}
}

// TestNPMSignatures_R_SIG_028_NpmAuditSignaturesVerifiesALocalProvenance: a package published to npm-local with its provenance bundle,
// which the signature job verifies under the shipped anchor sigstore-public, is named with dist.attestations in npm-local's document, and
// `npm audit signatures` in a project that installed it from npm-local fetches the bundle from npm-local's attestations endpoint, checks
// it against the public Sigstore and exits 0 with "1 package has a verified attestation" (R-SIG-028, Q-SIG-103 revised). npm verifies a
// provenance only against the public Sigstore's root from its TUF repository, so the package is a real one: abbrev@3.0.1 of
// registry.npmjs.org (ISC), its tarball and the provenance bundle its attestations endpoint answers (testdata/npm-provenance; the
// statement's subject names the package, so its name stays). A rerun on the same installation finds the version published (409) and
// audits it again. End to end, one client run, about 3 s beside the set's fixture, a tarball of 2.4 KB and a bundle of 10 KB.
func TestNPMSignatures_R_SIG_028_NpmAuditSignaturesVerifiesALocalProvenance(t *testing.T) {
	fx := npmFx(t)
	start := time.Now() // the fixture and the scatter profile are the set's; what follows is the case's own cost
	defer func() {
		t.Logf("the case took %s beside the set's fixture", time.Since(start).Round(100*time.Millisecond))
	}()
	const name, version = "abbrev", "3.0.1"
	read := func(file string) []byte {
		t.Helper()
		b, err := os.ReadFile("testdata/npm-provenance/" + file)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	tgz, bundle := read(name+"-"+version+".tgz"), read(name+"-"+version+".sigstore")
	manifest := npmPackageJSON(t, tgz)
	sum512, sum1 := sha512.Sum512(tgz), sha1.Sum(tgz) //nolint:gosec // npm's dist.shasum is SHA-1
	manifest["_id"] = name + "@" + version
	manifest["dist"] = map[string]any{
		"integrity": "sha512-" + base64.StdEncoding.EncodeToString(sum512[:]), "shasum": hex.EncodeToString(sum1[:]),
		"tarball": "http://x/" + name + "/-/" + name + "-" + version + ".tgz",
	}
	pub := map[string]any{
		"_id": name, "name": name, "dist-tags": map[string]string{"latest": version}, "versions": map[string]any{version: manifest},
		"_attachments": map[string]any{
			name + "-" + version + ".tgz": map[string]any{
				"content_type": "application/octet-stream", "data": base64.StdEncoding.EncodeToString(tgz), "length": len(tgz),
			},
			name + "-" + version + ".sigstore": map[string]any{
				"content_type": "application/vnd.dev.sigstore.bundle.v0.3+json", "data": base64.StdEncoding.EncodeToString(bundle),
				"length": len(bundle),
			},
		},
	}
	r, err := fx.adm.withToken(fx.token).send(http.MethodPut, npmAddr(npmLocalKey)+"/"+name, pub)
	if err != nil {
		t.Fatal(err)
	}
	r.want(t, "publish "+name+"@"+version+" with its provenance", 201, 409)

	// The document names the provenance once the job's verdict raised the package's revision.
	deadline := time.Now().Add(30 * time.Second)
	for {
		var d struct {
			Versions map[string]struct {
				Dist struct {
					Attestations struct {
						URL string `json:"url"`
					} `json:"attestations"`
				} `json:"dist"`
			} `json:"versions"`
		}
		r := fx.publisherGet(t, npmAddr(npmLocalKey)+"/"+name)
		if r.Status == http.StatusOK && json.Unmarshal(r.Body, &d) == nil &&
			strings.HasSuffix(d.Versions[version].Dist.Attestations.URL, "/-/npm/v1/attestations/"+name+"@"+version) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("npm-local's document names no dist.attestations of %s@%s after 30 s: %s", name, version, r)
		}
		time.Sleep(250 * time.Millisecond)
	}

	c := newNPMClient(t, fx, "npm12", 0)
	c.registryKey = npmLocalKey
	dir := c.project("audit-provenance", map[string]any{"dependencies": map[string]string{name: version}})
	c.configure(dir)
	c.must(dir, "install", "--no-audit")
	a := c.run(dir, "audit", "signatures")
	t.Logf("npm audit signatures exited %d in %s:\n%s", a.Code, a.Dur.Round(10*time.Millisecond), tailLines(a.Out, 20))
	if a.Code != 0 || !strings.Contains(a.Out, "1 package has a verified attestation") {
		t.Fatalf("npm audit signatures exited %d:\n%s", a.Code, tailLines(a.Out, 40))
	}
}

// npmPackageJSON is the package.json of an npm tarball, the manifest a publish sends beside it.
func npmPackageJSON(t testing.TB, tgz []byte) map[string]any {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(tgz))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err != nil {
			t.Fatalf("the tarball holds no package/package.json: %v", err)
		}
		if h.Name != "package/package.json" {
			continue
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
}

// npmjsKeysDocument is the keys document of registry.npmjs.org's key that signed left-pad's recorded versions, as a registry answers
// -/npm/v1/keys, from the release's snapshot of npm's keys; announced without its expiry, as R-SIG-028's integration case does.
func npmjsKeysDocument(t testing.TB) map[string]any {
	t.Helper()
	keys, err := shipped.NPMKeys(shipped.Release().NPMKeys)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range keys.Keys {
		if k.KeyID != npmjsLeftPadKeyID {
			continue
		}
		b, _ := pem.Decode([]byte(k.PEM))
		if b == nil {
			t.Fatal("the shipped key does not decode")
		}
		return map[string]any{"keys": []map[string]any{{
			"expires": nil, "keyid": k.KeyID, "keytype": "ecdsa-sha2-nistp256", "scheme": "ecdsa-sha2-nistp256",
			"key": base64.StdEncoding.EncodeToString(b.Bytes),
		}}}
	}
	t.Fatalf("the release's npm keys hold no %s", npmjsLeftPadKeyID)
	return nil
}
