//go:build integration

package ociremote

import (
	"archive/tar"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ocistub"
)

// TestR_SIG_026_ARemotesSignaturesAreFetchedInTheBackground: a client's pull of acme/signed:1.0 through a remote stores the image;
// the job signature-fetch of the worker then asks the stub for its signatures without a client asking: the referrers API once, the
// .sig and .att tags by HEAD, and stores the referrers and the .sig manifest, whose signatures the commit hook records at the
// repository. Without the referrers API the referrers tag is asked by HEAD; a tag the upstream does not have costs no GET. A remote
// whose detail setting signatures.fetch is false asks nothing, and neither does one that passes artifacts through, which stores no
// signature (R-REPO-044, Q-REPO-616). What the fetch stores queues no fetch of its own. Integration, about 4 s, the stub of R-OCI-035, kilobytes.
func TestR_SIG_026_ARemotesSignaturesAreFetchedInTheBackground(t *testing.T) {
	e := newEnv(t, options{})
	off := map[string]any{"pattern": ocistub.LoopbackRealmHost, "sendCredentials": false}
	cdn := map[string]any{"pattern": ocistub.LoopbackCDNHost, "sendCredentials": false}
	e.repo("oci-nofetch", e.run.URL, "none", 300, off, cdn)
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{signatures}', '{"fetch": false}') WHERE key = 'oci-nofetch'`)
	e.repo("oci-pass", e.run.URL, "none", 300, off, cdn)
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,cache,storeArtifacts}', 'false') WHERE key = 'oci-pass'`)
	subject, ok := e.stub.Digest("acme/signed", "1.0")
	if !ok {
		t.Fatal("the stub has no acme/signed:1.0")
	}
	sigTag := ocistub.FallbackTag(subject) + ".sig"
	sigManifest, _ := e.stub.PutArtifact("acme/signed", sigTag, "application/vnd.oci.image.config.v1+json", []byte(`{}`),
		"application/vnd.dev.cosign.simplesigning.v1+json", []byte(`{"critical":{"image":{"docker-manifest-digest":"`+subject+`"}}}`))
	web := e.start(1)[0]
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-1", Role: "worker", DialOverride: e.dial})

	attachments := func(repo string) int64 {
		return e.st.Number(`SELECT count(*) FROM signature_attachments a JOIN repositories r ON r.id = a.repo_id WHERE r.key = $1`, repo)
	}
	pull := func(repo string) {
		t.Helper()
		if a := e.doAs(web, e.admin, "pull", http.MethodGet, repo, "acme/signed/manifests/1.0"); a.Status != http.StatusOK {
			t.Fatalf("pull through %s: %d %s", repo, a.Status, a.Body)
		}
	}

	if err := e.stub.SetMode(ocistub.Mode{Referrers: true}); err != nil {
		t.Fatal(err)
	}
	e.stub.Reset()
	pull(rAnon)
	// The two referrers (a signature and an SBOM, each an attachment) and the .sig tag's signature.
	eventually(t, 15*time.Second, "the signatures of the pulled image are stored", func() bool { return attachments(rAnon) >= 3 })
	c := e.stub.Counts()
	if n := answeredReferrers(c, "acme/signed"); n != 1 {
		t.Errorf("%d answered requests of the referrers API, want 1", n)
	}
	if h, g := c.ManifestHeads("acme/signed", sigTag), c.ManifestGets("acme/signed", sigTag); h != 1 || g != 1 {
		t.Errorf(".sig: %d HEAD and %d GET, want one each", h, g)
	}
	att := ocistub.FallbackTag(subject) + ".att"
	if h, g := c.ManifestHeads("acme/signed", att), c.ManifestGets("acme/signed", att); h != 1 || g != 0 {
		t.Errorf(".att, which the stub does not have: %d HEAD and %d GET, want one HEAD", h, g)
	}
	if n := c.ManifestHeads("acme/signed", ocistub.FallbackTag(subject)); n != 0 {
		t.Errorf("the referrers tag was asked %d times while the API answers", n)
	}
	if got := e.st.Text(`SELECT count(*)::text FROM oci_manifests m JOIN repositories r ON r.id = m.repo_id
	                     WHERE r.key = $1 AND m.subject IS NOT NULL`, rAnon); got != "2" {
		t.Errorf("%s referrers stored, want 2", got)
	}
	if got := e.st.Text(`SELECT count(*)::text FROM signature_attachments a JOIN repositories r ON r.id = a.repo_id
	                     WHERE r.key = $1 AND a.source = 'cosign_tag'`, rAnon); got != "1" {
		t.Errorf("%s attachments of the .sig tag (manifest %s), want 1", got, sigManifest)
	}
	// The version of the remote's tag lists what its manifest's file view shows, and the version list counts it (Q-SIG-219): the remote
	// holds the tag as a document and no file (R-OCI-036). The tag is listed once the GET of its manifest counted (R-API-081).
	e.fetched(rAnon, subject)
	id, scoped := view.ID("oci", "acme/signed"), "repository="+url.QueryEscape(testenv.DefaultProject+"/"+rAnon)
	var rep struct {
		Repositories []struct {
			State      string            `json:"state"`
			Signatures []json.RawMessage `json:"signatures"`
		} `json:"repositories"`
	}
	if a := e.st.Do(web, http.MethodGet, "/api/v1/packages/"+id+"/versions/1.0/signatures?"+scoped, e.admin, nil); a.Status != http.StatusOK ||
		json.Unmarshal(a.Body, &rep) != nil || len(rep.Repositories) != 1 || len(rep.Repositories[0].Signatures) == 0 || rep.Repositories[0].State == "none" {
		t.Errorf("the remote's version answers %d %s, want the image's signatures and a badge", a.Status, a.Body)
	}
	var list struct {
		Items []struct {
			Version    string `json:"version"`
			Signatures *struct {
				State string `json:"state"`
			} `json:"signatures"`
		} `json:"items"`
	}
	if a := e.st.Do(web, http.MethodGet, "/api/v1/packages/"+id+"/versions?"+scoped, e.admin, nil); a.Status != http.StatusOK ||
		json.Unmarshal(a.Body, &list) != nil || len(list.Items) != 1 || list.Items[0].Signatures == nil || list.Items[0].Signatures.State == "none" {
		t.Errorf("the remote's version list answers %d %s, want the tag with the badge of its manifest's signatures", a.Status, a.Body)
	}
	// An attachment tag is in no version list and no count of a remote (R-OCI-036, R-SIG-024): not once a client fetched the .sig tag
	// through the remote (cosign verify does), and not in a remote whose every stored tag is listed (a mirror).
	listed := func(repo, what string) {
		t.Helper()
		var got struct {
			Items []struct {
				Version string `json:"version"`
			} `json:"items"`
		}
		a := e.st.Do(web, http.MethodGet, "/api/v1/packages/"+id+"/versions?repository="+url.QueryEscape(testenv.DefaultProject+"/"+repo), e.admin, nil)
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &got) != nil || len(got.Items) != 1 || got.Items[0].Version != "1.0" {
			t.Errorf("%s: the version list answers %d %s, want the tag 1.0 alone", what, a.Status, a.Body)
		}
	}
	if a := e.doAs(web, e.admin, "pull", http.MethodGet, rAnon, "acme/signed/manifests/"+sigTag); a.Status != http.StatusOK {
		t.Fatalf("the client's GET of the .sig tag: %d %s", a.Status, a.Body)
	}
	e.fetched(rAnon, sigManifest)
	listed(rAnon, "after a client fetched the .sig tag")
	// The fetch state the gate of stage 3 reads (Q-SIG-106): the image's row is fetched, carries its digest and is due no more; it goes
	// with the manifest's row when the remote's manifest item is removed.
	fetchRow := func() string {
		return e.st.Text(`SELECT COALESCE((SELECT (f.fetched_at IS NOT NULL)::text || ' ' || (f.queued_at IS NULL)::text || ' ' || f.attempts::text || ' ' ||
		                     'sha256:' || encode(f.subject_sha256, 'hex') FROM signature_fetches f JOIN repositories r ON r.id = f.repo_id
		                     WHERE r.key = $1 AND f.target = $2), 'none')`, rAnon, "acme/signed@"+subject)
	}
	eventually(t, 10*time.Second, "the fetch row reads fetched", func() bool { return fetchRow() == "true true 0 "+subject })
	del := e.st.Do(web, http.MethodDelete, "/api/v1/projects/"+testenv.DefaultProject+"/repositories/"+rAnon+"/items?path=acme/signed/_manifests/"+subject, e.admin, nil)
	if del.Status != http.StatusNoContent {
		t.Fatalf("the removal of the cached manifest: %d %s", del.Status, del.Body)
	}
	if got := fetchRow(); got != "none" {
		t.Errorf("the fetch row after the manifest's removal: %s, want none", got)
	}

	// Without the referrers API: the referrers tag is asked by HEAD and its index read.
	if err := e.stub.SetMode(ocistub.Mode{}); err != nil {
		t.Fatal(err)
	}
	e.stub.Reset()
	pull(rBasic)
	eventually(t, 15*time.Second, "the signatures are found through the referrers tag", func() bool { return attachments(rBasic) >= 3 })
	if n := e.stub.Counts().ManifestHeads("acme/signed", ocistub.FallbackTag(subject)); n != 1 {
		t.Errorf("the referrers tag was asked %d times by HEAD, want 1", n)
	}
	// A mirror lists every tag it stores; the referrers tag and the .sig tag the fetch stored are still none of its versions.
	e.st.Exec(`INSERT INTO mirror_state (repo_id) SELECT id FROM repositories WHERE key = $1`, rBasic)
	listed(rBasic, "in a mirror")
	e.st.Exec(`DELETE FROM mirror_state WHERE repo_id = (SELECT id FROM repositories WHERE key = $1)`, rBasic)

	// signatures.fetch false, and a remote that passes artifacts through: the pull is served and nothing more is asked.
	e.stub.Reset()
	pull("oci-nofetch")
	pull("oci-pass")
	// A fetch is queued with the pull that asks for it. The fetch of another image, pulled after these two at a remote whose fetch is on,
	// is done, and no run is left: whatever the two queued has run. The fetch stored a referrer that is an image itself and queued none for
	// it; the client that asks for that image by its digest does.
	other, ok := e.stub.Digest("acme/a", "1.0")
	if !ok {
		t.Fatal("the stub has no acme/a:1.0")
	}
	if err := e.stub.SetMode(ocistub.Mode{Referrers: true}); err != nil {
		t.Fatal(err)
	}
	attached, _ := e.stub.PutImageReferrer("acme/a", other, "application/vnd.example.tool", []byte(`{"architecture":"amd64","os":"linux"}`),
		ocistub.Layer{MediaType: "application/vnd.oci.image.layer.v1.tar", Data: []byte("a layer")})
	if a := e.doAs(web, e.admin, "pull", http.MethodGet, rBasic, "acme/a/manifests/1.0"); a.Status != http.StatusOK {
		t.Fatalf("the pull after them: %d %s", a.Status, a.Body)
	}
	eventually(t, 30*time.Second, "the fetch for the image pulled after them, and the end of every run", func() bool {
		return e.st.Number(`SELECT count(*) FROM signature_fetches f JOIN repositories r ON r.id = f.repo_id
			WHERE r.key = $1 AND f.target LIKE 'acme/a@%' AND f.fetched_at IS NOT NULL`, rBasic) == 1 &&
			e.st.Number(`SELECT count(*) FROM job WHERE kind = 'signature-fetch' AND state IN ('queued', 'running')`) == 0
	})
	if n := e.st.Number(`SELECT count(*) FROM oci_manifests m JOIN repositories r ON r.id = m.repo_id
		WHERE r.key = $1 AND m.image AND m.digest = decode($2, 'hex')`, rBasic, strings.TrimPrefix(attached, "sha256:")); n != 1 {
		t.Errorf("%d rows of the image attached to acme/a:1.0, want the fetch to have stored it", n)
	}
	if a := e.doAs(web, e.admin, "pull", http.MethodGet, rBasic, "acme/a/manifests/"+attached); a.Status != http.StatusOK {
		t.Fatalf("the pull of the attached image: %d %s", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM signature_fetches WHERE target = $1`, "acme/a@"+attached); n != 1 {
		t.Errorf("%d fetches for the attached image once a client asked for it, want 1", n)
	}
	if n := e.stub.Counts().ReferrersRequests("acme/signed") + e.stub.Counts().ManifestHeads("acme/signed", sigTag); n != 0 {
		t.Errorf("a remote whose fetch is off or that passes artifacts through asked %d signature requests", n)
	}
	for _, repo := range []string{"oci-nofetch", "oci-pass"} {
		if got := attachments(repo); got != 0 {
			t.Errorf("%d attachments at %s, want 0", got, repo)
		}
	}
}

// answeredReferrers counts the referrers requests of a name that were not a 401 challenge: the token handshake sends each request twice.
func answeredReferrers(c ocistub.Counts, name string) int {
	n := 0
	for _, e := range c.Entries {
		if e.Kind == ocistub.KindReferrers && e.Name == name {
			n += e.Count - e.Statuses["401"]
		}
	}
	return n
}

// cosignSigner is a key made by a test and what `cosign sign --key` writes with it: a simple-signing layer of an image, its signature in
// the layer's annotation.
type cosignSigner struct{ key *ecdsa.PrivateKey }

func newCosignSigner(t *testing.T) cosignSigner {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return cosignSigner{key: key}
}

// layer is the simple-signing layer of the image name whose manifest is subject, about 300 bytes.
func (s cosignSigner) layer(t *testing.T, name, subject string) ocistub.Layer {
	t.Helper()
	payload := []byte(`{"critical":{"identity":{"docker-reference":"registry.example.com/` + name + `"},"image":{"docker-manifest-digest":"` +
		subject + `"},"type":"cosign container image signature"},"optional":null}`)
	sum := sha256.Sum256(payload)
	sig, err := ecdsa.SignASN1(rand.Reader, s.key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return ocistub.Layer{
		MediaType: "application/vnd.dev.cosign.simplesigning.v1+json", Data: payload,
		Annotations: map[string]string{"dev.cosignproject.cosign/signature": base64.StdEncoding.EncodeToString(sig)},
	}
}

// attestation is a DSSE layer of SLSA provenance of the image name whose manifest is subject, signed with the key as `cosign attest
// --key` signs it: an in-toto statement in an envelope, its predicate type in the layer's annotation, about 600 bytes.
func (s cosignSigner) attestation(t *testing.T, name, subject string) ocistub.Layer {
	t.Helper()
	const payloadType, predicate = "application/vnd.in-toto+json", "https://slsa.dev/provenance/v1"
	statement := []byte(`{"_type":"https://in-toto.io/Statement/v1","subject":[{"name":"registry.example.com/` + name +
		`","digest":{"sha256":"` + strings.TrimPrefix(subject, "sha256:") + `"}}],"predicateType":"` + predicate +
		`","predicate":{"buildDefinition":{"buildType":"https://example.com/build/v1"}}}`)
	// DSSE's pre-authentication encoding, which the signature covers.
	pae := fmt.Appendf(nil, "DSSEv1 %d %s %d %s", len(payloadType), payloadType, len(statement), statement)
	sum := sha256.Sum256(pae)
	sig, err := ecdsa.SignASN1(rand.Reader, s.key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := json.Marshal(map[string]any{
		"payloadType": payloadType, "payload": base64.StdEncoding.EncodeToString(statement),
		"signatures": []map[string]string{{"keyid": "", "sig": base64.StdEncoding.EncodeToString(sig)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ocistub.Layer{MediaType: "application/vnd.dsse.envelope.v1+json", Data: envelope, Annotations: map[string]string{"predicateType": predicate}}
}

// trust makes the key an installation anchor.
func (s cosignSigner) trust(t *testing.T, e *renv, web *testenv.Replica) {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(&s.key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	public := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	anchor, _ := json.Marshal(map[string]any{
		"key": "image-publisher", "title": "Image publisher", "kind": "public-key",
		"publicKey": map[string]any{"keys": []map[string]string{{"pem": public}}},
	})
	if a := e.st.Do(web, http.MethodPost, "/api/v1/signatures/anchors", e.admin, anchor, "Content-Type", "application/json"); a.Status != http.StatusCreated {
		t.Fatalf("the anchor: %d %s", a.Status, a.Body)
	}
}

// noFetchRemote adds the remote oci-nofetch of the stub, whose background fetch of signatures is off and which downloads nothing ahead
// when a client asks about a version (remote.downloadOnProbe off, R-REPO-065): what it stores, a client read. With the download on, a
// client's read of a manifest stores the version's layers, a signature manifest's layer among them, within a second.
func (e *renv) noFetchRemote() {
	off := map[string]any{"pattern": ocistub.LoopbackRealmHost, "sendCredentials": false}
	cdn := map[string]any{"pattern": ocistub.LoopbackCDNHost, "sendCredentials": false}
	e.repo("oci-nofetch", e.run.URL, "none", 300, off, cdn)
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{signatures}', '{"fetch": false}'), '{remote,downloadOnProbe}', 'false')
		WHERE key = 'oci-nofetch'`)
}

// cosignStates is what the cosign signatures of a manifest (signed, the subject) or of one signature manifest (object) read: state, reason
// and attempts of each, in the order they were recorded.
func (e *renv) cosignStates(column, digest string) string {
	return e.st.Text(`SELECT coalesce(string_agg(s.state || ':' || coalesce(s.reason, '') || ':' || s.attempts, ',' ORDER BY s.id), '')
		FROM signatures s JOIN signature_objects o ON o.sha256 = s.object_sha256
		WHERE o.scheme = 'cosign-legacy' AND s.`+column+` = decode($1, 'hex')`, strings.TrimPrefix(digest, "sha256:"))
}

// reads is a client's read of a path through a repository as the administrator, which must answer 200.
func (e *renv) reads(t *testing.T, web *testenv.Replica) func(repo, path string) {
	return func(repo, path string) {
		t.Helper()
		if a := e.doAs(web, e.admin, "pull", http.MethodGet, repo, path); a.Status != http.StatusOK {
			t.Fatalf("%s through %s: %d %s", path, repo, a.Status, a.Body)
		}
	}
}

// TestR_SIG_011_ARemotesSignatureWhoseLayerArrivesLaterIsChecked: a remote stores a cosign signature manifest before its layer (the
// background fetch, and a client that reads the manifest first). At a remote whose fetch is off a client reads acme/held:1.0 and its .sig
// manifest, not the layer: the check finds no layer and could not run (pending, an attempt spent, never malformed); the client's read of
// the layer makes it due at once and valid against an anchor of the signing key, long before the back-off of a minute. At a remote whose
// fetch is on, the fetch stores the .sig manifest and then its layer, and acme/fetched:1.0's signature is valid as soon. Integration,
// about 3 s, the stub of R-OCI-035, a key made in the test, two signature layers of about 300 bytes.
func TestR_SIG_011_ARemotesSignatureWhoseLayerArrivesLaterIsChecked(t *testing.T) {
	env := []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}
	e := newEnv(t, options{env: env})
	e.noFetchRemote()
	s := newCosignSigner(t)
	// signed puts name:1.0 behind the upstream with a cosign .sig tag of one simple-signing layer.
	signed := func(name string) (subject, sigManifest, sigLayer string) {
		subject, _ = e.stub.PutArtifact(name, "1.0", "application/vnd.oci.image.config.v1+json", []byte(`{"os":"linux"}`),
			"application/vnd.oci.image.layer.v1.tar", []byte("the layer of "+name))
		// Under an image's config the read of the manifest would fetch the layer with it (R-SIG-063).
		sigManifest, layers := e.stub.PutLayers(name, ocistub.FallbackTag(subject)+".sig", "application/vnd.oci.empty.v1+json", []byte(`{}`),
			s.layer(t, name, subject))
		return subject, sigManifest, layers[0]
	}
	held, heldSig, heldLayer := signed("acme/held")
	fetched, _, _ := signed("acme/fetched")
	web := e.start(1)[0]
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-1", Role: "worker", DialOverride: e.dial, Env: env})
	s.trust(t, e, web)
	state := func(subject string) string { return e.cosignStates("subject_sha256", subject) }
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("the cosign signatures: held %q, fetched %q", state(held), state(fetched))
		}
	})
	read := e.reads(t, web)

	// A client reads the image and its .sig manifest, not the layer: the check could not run; the layer it reads then makes it valid.
	read("oci-nofetch", "acme/held/manifests/1.0")
	read("oci-nofetch", "acme/held/manifests/"+ocistub.FallbackTag(held)+".sig")
	eventually(t, 15*time.Second, "the check without its layer spends an attempt", func() bool { return state(held) == "pending::1" })
	read("oci-nofetch", "acme/held/blobs/"+heldLayer)
	eventually(t, 20*time.Second, "the stored layer makes the check due and valid", func() bool { return state(held) == "valid::0" })
	if n := e.manifestRows("oci-nofetch", "acme/held"); n != 2 {
		t.Errorf("%d manifest rows of acme/held (the image and its .sig manifest %s), want 2", n, heldSig)
	}

	// The background fetch stores the .sig manifest before its layer: the signature is valid as soon, whichever of the two the check meets.
	read(rAnon, "acme/fetched/manifests/1.0")
	eventually(t, 20*time.Second, "the fetched signature is valid", func() bool { return state(fetched) == "valid::0" })
}

// TestR_SIG_026_ASignatureTheReferrersTagListsIsCheckedOnceItsManifestIsStored: an upstream without the referrers API lists an image's
// signatures in the index of its referrers tag, which a remote stores before the signature's manifest (the background fetch reads the
// index first, and Docker reads the tag after every pull); the detector records each listed manifest as an object by its digest. At a
// remote whose fetch is off a client reads acme/listed:1.0, the layer of its cosign referrer and the referrers tag, not the referrer's
// manifest: the check finds no object and could not run (pending, an attempt spent, never malformed); the client's read of the manifest
// makes it due at once and valid against an anchor of the signing key, long before the back-off of a minute. At a remote whose fetch asks
// for one manifest per image (signatures.remote.max_manifests_per_subject 1), the fetch stores the first of two listed referrers and its
// layer, valid as soon; the second, never stored, could not run and is not malformed. A DSSE attestation the tag lists is named by its
// descriptor as an attachment without a signature (unknown, attestation), which its check reads unsupported; its manifest's commit names
// it by its layer, cosign-legacy with the role of its SLSA predicate, and it is checked anew and valid (signatures.md R-SIG-011,
// R-SIG-023, Q-SIG-497). Integration, about 16 s with its stack and replicas (the attestation's step 1.3 s), the stub of R-OCI-035
// without the referrers API, a key made in the test, three signature layers of about 300 bytes and an attestation layer of about 600.
func TestR_SIG_026_ASignatureTheReferrersTagListsIsCheckedOnceItsManifestIsStored(t *testing.T) {
	env := []string{"QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_SIGNATURES_REMOTE_MAX_MANIFESTS_PER_SUBJECT=1"}
	e := newEnv(t, options{env: env})
	e.noFetchRemote()
	s := newCosignSigner(t)
	// referred puts name:1.0 behind the upstream with n cosign referrers in the layout of cosign's OCI 1.1 mode, which its referrers tag
	// lists (the stub serves no referrers API).
	referred := func(name string, n int) (subject string, refs, layers []string) {
		subject, _ = e.stub.PutArtifact(name, "1.0", "application/vnd.oci.image.config.v1+json", []byte(`{"os":"linux"}`),
			"application/vnd.oci.image.layer.v1.tar", []byte("the layer of "+name))
		for range n {
			ref, ls := e.stub.PutReferrer(name, subject, "application/vnd.dev.cosign.artifact.sig.v1+json", s.layer(t, name, subject))
			refs, layers = append(refs, ref), append(layers, ls[0])
		}
		return subject, refs, layers
	}
	listed, listedRefs, listedLayers := referred("acme/listed", 1)
	fetched, fetchedRefs, _ := referred("acme/fetched", 2)
	attested, _ := e.stub.PutArtifact("acme/attested", "1.0", "application/vnd.oci.image.config.v1+json", []byte(`{"os":"linux"}`),
		"application/vnd.oci.image.layer.v1.tar", []byte("the layer of acme/attested"))
	attRef, attLayers := e.stub.PutReferrer("acme/attested", attested, "application/vnd.in-toto+json", s.attestation(t, "acme/attested", attested))
	web := e.start(1)[0]
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-1", Role: "worker", DialOverride: e.dial, Env: env})
	s.trust(t, e, web)
	state := func(ref string) string { return e.cosignStates("object_sha256", ref) }
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("the cosign signatures: listed %q, fetched %q", e.cosignStates("subject_sha256", listed), e.cosignStates("subject_sha256", fetched))
		}
	})
	read := e.reads(t, web)

	// The layer first, whose commit names no stored manifest; then the referrers tag, whose index names the referrer: the check could not
	// run. The referrer's manifest the client reads then makes it valid.
	read("oci-nofetch", "acme/listed/manifests/1.0")
	read("oci-nofetch", "acme/listed/blobs/"+listedLayers[0])
	read("oci-nofetch", "acme/listed/manifests/"+ocistub.FallbackTag(listed))
	eventually(t, 15*time.Second, "the check without its manifest spends an attempt", func() bool { return state(listedRefs[0]) == "pending::1" })
	read("oci-nofetch", "acme/listed/manifests/"+listedRefs[0])
	eventually(t, 20*time.Second, "the stored manifest makes the check due and valid", func() bool { return state(listedRefs[0]) == "valid::0" })

	// The attestation's layer and the referrers tag first: the tag names the attestation by its descriptor's artifact type, an attachment
	// without a signature. The attestation's manifest then names its scheme and role, and the check runs anew.
	attestation := func() string {
		return e.st.Text(`SELECT coalesce(string_agg(o.scheme || ' ' || s.role || ' ' || s.state || ':' || coalesce(s.reason, ''), ','), '')
			FROM signatures s JOIN signature_objects o ON o.sha256 = s.object_sha256 WHERE s.object_sha256 = decode($1, 'hex')`,
			strings.TrimPrefix(attRef, "sha256:"))
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("the attestation: %q", attestation())
		}
	})
	read("oci-nofetch", "acme/attested/manifests/1.0")
	read("oci-nofetch", "acme/attested/blobs/"+attLayers[0])
	read("oci-nofetch", "acme/attested/manifests/"+ocistub.FallbackTag(attested))
	eventually(t, 15*time.Second, "the tag's record of the attestation is checked", func() bool {
		return attestation() == "unknown attestation unsupported:scheme_unknown"
	})
	read("oci-nofetch", "acme/attested/manifests/"+attRef)
	eventually(t, 20*time.Second, "the attestation's manifest names it and it is valid provenance", func() bool {
		return attestation() == "cosign-legacy provenance valid:"
	})

	// The background fetch stores the referrers tag, then the one manifest its bound allows and that manifest's layer.
	read(rAnon, "acme/fetched/manifests/1.0")
	eventually(t, 20*time.Second, "the fetched signature is valid", func() bool { return state(fetchedRefs[0]) == "valid::0" })
	eventually(t, 15*time.Second, "the signature beyond the fetch's bound could not run", func() bool { return state(fetchedRefs[1]) == "pending::1" })
	if n := e.stub.Counts().ManifestGets("acme/fetched", fetchedRefs[1]); n != 0 {
		t.Errorf("the manifest beyond the fetch's bound was asked %d times, want 0", n)
	}
}

// TestR_SIG_063_ARemotesSignatureObjectIsReadBeforeItIsAnswered: a remote whose gate is on has never seen four manifests of the older cosign
// layout, each an image config over one layer of the simple-signing type. The two whose layer is a payload are answered at the first
// request, one by its .sig tag and one by its digest, and the layer was fetched from the upstream for it, once; the two whose layer is an
// archive are refused. At a remote whose signatures are fetched in the background, no client asks for the .sig manifest: the job reads the
// layer the fetch stored after it, and its row is an attachment. Integration, about 3 s, five layers of at most 2 KiB.
func TestR_SIG_063_ARemotesSignatureObjectIsReadBeforeItIsAnswered(t *testing.T) {
	env := []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}
	e := newEnv(t, options{env: env})
	const gated = "oci-gated"
	e.repo(gated, e.run.URL, "none", 300, map[string]any{"pattern": ocistub.LoopbackRealmHost, "sendCredentials": false},
		map[string]any{"pattern": ocistub.LoopbackCDNHost, "sendCredentials": false})
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{signatures}', '{"onlyVerified": true, "fetch": false}'), '{remote,downloadOnProbe}', 'false')
		WHERE key = $1`, gated)
	gina := e.st.User("gina")
	e.st.Policy("gated-readers", []string{"read"}, []string{gated}, gina)
	reader := e.st.Token(gina, scope.Default())

	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	if err := tw.WriteHeader(&tar.Header{Name: "file", Mode: 0o644, Size: 4}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write([]byte("text"))
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	put := func(name, tag string, layer []byte) (manifest, layerDigest string) {
		return e.stub.PutArtifact(name, tag, "application/vnd.oci.image.config.v1+json", []byte(`{"config":{"Labels":{"of":"`+name+tag+`"}}}`),
			"application/vnd.dev.cosign.simplesigning.v1+json", layer)
	}
	sigTag := "sha256-" + strings.Repeat("ab", 32) + ".sig"
	payload := func(name string) []byte {
		return []byte(`{"critical":{"identity":{"docker-reference":"` + name + `"},"type":"cosign container image signature"},"optional":null}`)
	}
	_, byTag := put("acme/bytag", sigTag, payload("bytag"))
	signature, byDigest := put("acme/bydigest", sigTag, payload("bydigest"))
	put("acme/archive", "1.0", archive.Bytes())
	image, _ := put("acme/archive", "2.0", archive.Bytes())
	subject, ok := e.stub.Digest("acme/signed", "1.0")
	if !ok {
		t.Fatal("the stub has no acme/signed:1.0")
	}
	fetched, _ := put("acme/signed", ocistub.FallbackTag(subject)+".sig", payload("signed"))

	web := e.start(1)[0]
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-1", Role: "worker", DialOverride: e.dial, Env: env})
	e.stub.Reset()
	for _, c := range []struct{ path, layer string }{
		{"acme/bytag/manifests/" + sigTag, byTag}, {"acme/bydigest/manifests/" + signature, byDigest},
	} {
		for range 2 {
			if a := e.doAs(web, reader, "pull", http.MethodGet, gated, c.path); a.Status != http.StatusOK {
				t.Fatalf("the signature manifest %s: %d %s", c.path, a.Status, a.Body)
			}
			if n := e.stub.Counts().BlobFetches(c.layer); n != 1 {
				t.Fatalf("the layer of %s was fetched %d times once it was answered, want 1", c.path, n)
			}
		}
	}
	for _, ref := range []string{"1.0", image} {
		if a := e.doAs(web, reader, "pull", http.MethodGet, gated, "acme/archive/manifests/"+ref); a.Status != http.StatusForbidden {
			t.Errorf("an archive under a signature's type by %s: %d %s, want 403", ref, a.Status, a.Body)
		}
	}

	if a := e.doAs(web, e.admin, "pull", http.MethodGet, rAnon, "acme/signed/manifests/1.0"); a.Status != http.StatusOK {
		t.Fatalf("the pull whose signatures are fetched: %d %s", a.Status, a.Body)
	}
	row := func() string {
		return e.st.Text(`SELECT COALESCE((SELECT format('attachment %s, image %s, unread %s', m.attachment, m.image, m.layers_unread)
			FROM oci_manifests m JOIN repositories r ON r.id = m.repo_id WHERE r.key = $1 AND m.digest = decode($2, 'hex')), 'none')`,
			rAnon, strings.TrimPrefix(fetched, "sha256:"))
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("the fetched signature manifest's row: %s", row())
		}
	})
	eventually(t, 20*time.Second, "the job has read the layer the background fetch stored", func() bool {
		return row() == "attachment t, image f, unread f"
	})
}
