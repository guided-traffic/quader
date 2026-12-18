//go:build integration

package ocivirtual

import (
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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ocistub"
)

// TestR_SIG_027_AVirtualRepositoryShowsAndGatesTheAttachmentsOfEveryMemberTheCallerReads: acme/signed:1.0 of hub-a's upstream, pulled
// through the virtual repository docker with the two referrers a verifier reads; then `cosign sign --key` through docker: its signature
// of the image's digest lands in docker-local, which holds the signature and not the image, and the key is an installation anchor. With
// docker's gate on, for the reader, who reads every member, the referrers through docker are the union of both members' (R-OCI-027), docker's
// entry of the version lists docker-local's signature beside hub-a's referrers, its gate passes by that signature, and the pull of the tag
// through docker is served. For the guest, who reads docker and hub-a and not docker-local, all three leave the signature out: the
// referrers hold hub-a's alone, the entry lists none of docker-local, its gate refuses, and the pull is refused (R-SIG-008, R-SIG-065,
// R-SIG-073, Q-SIG-500). hub-a's background fetch of the image's signatures is on, as a user has it: it ends within seconds of the pull,
// whose own blob requests took the probe's background download over without holding hub-a's other background fetches back (R-REPO-078,
// Q-REPO-604; before, for 30 s), so the guest's gate is a refusal, not pending. Integration, about 4 s, the stub's image of 12 KiB and a
// signature of a few hundred bytes, a key made in the test.
func TestR_SIG_027_AVirtualRepositoryShowsAndGatesTheAttachmentsOfEveryMemberTheCallerReads(t *testing.T) {
	e := newEnv(t, options{jobs: true})
	subject := e.stubDigest("acme/signed", "1.0")
	if err := e.stubA.SetMode(ocistub.Mode{Referrers: true}); err != nil {
		t.Fatal(err)
	}

	// hub-a: a client's pull through docker stores the image, then the referrers a verifier reads, each by its digest.
	pulled := e.pull(rVirtual, "acme/signed", "1.0")
	// hub-a's fetch of the image's signatures ends within seconds of the pull, not 30 s after its last blob request (Q-REPO-604, Q-SIG-501).
	testenv.WaitFor(t, "hub-a's fetch of the signatures of acme/signed:1.0", 5*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM signature_fetches f JOIN repositories r ON r.id = f.repo_id
			WHERE r.key = $1 AND f.subject_sha256 = decode($2, 'hex') AND f.fetched_at IS NOT NULL`, rHubA, strings.TrimPrefix(subject, "sha256:")) > 0
	})
	// A remote's tag is a version once the GET of its manifest is counted (R-API-081).
	testenv.WaitFor(t, "the download of acme/signed:1.0 to be counted", 10*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM item_download_stats s JOIN items i ON i.id = s.item_id JOIN repositories r ON r.id = i.repo_id
			WHERE r.key = $1 AND i.path LIKE $2 AND s.downloads > 0`, rHubA, "%/_manifests/"+subject) > 0
	})
	a := e.get(rVirtual, "acme/signed/referrers/"+subject)
	if a.Status != http.StatusOK {
		t.Fatalf("the referrers through %s: %d %s", rVirtual, a.Status, a.Body)
	}
	remote := referrers(t, a.Body)
	for d := range remote {
		if a := e.get(rVirtual, "acme/signed/manifests/"+d); a.Status != http.StatusOK {
			t.Fatalf("the referrer %s through %s: %d %s", d, rVirtual, a.Status, a.Body)
		}
	}

	// `cosign sign --key` through docker: the payload and the empty config by digest, then the signature manifest with the image as its
	// subject, which docker's deploy target docker-local stores. docker-local never holds the image.
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	e.trustKey(key)
	payload := []byte(`{"critical":{"identity":{"docker-reference":"acme/signed"},"image":{"docker-manifest-digest":"` + subject +
		`"},"type":"cosign container image signature"},"optional":null}`)
	sum := sha256.Sum256(payload)
	signed, err := ecdsa.SignASN1(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	empty := []byte("{}")
	e.uploadBlob(rVirtual, "acme/signed", empty)
	e.uploadBlob(rVirtual, "acme/signed", payload)
	sig := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"artifactType":"application/vnd.dev.cosign.artifact.sig.v1+json",`+
		`"config":{"mediaType":"application/vnd.oci.empty.v1+json","digest":%q,"size":%d},`+
		`"layers":[{"mediaType":"application/vnd.dev.cosign.simplesigning.v1+json","digest":%q,"size":%d,`+
		`"annotations":{"dev.cosignproject.cosign/signature":%q}}],"subject":{"mediaType":%q,"digest":%q,"size":%d}}`,
		ctManifest, digestOf(empty), len(empty), digestOf(payload), len(payload), base64.StdEncoding.EncodeToString(signed),
		ctManifest, subject, len(pulled.Body)))
	if a := e.putManifest(rVirtual, "acme/signed", digestOf(sig), sig); a.Status != http.StatusCreated {
		t.Fatalf("push the signature through %s: %d %s", rVirtual, a.Status, a.Body)
	}
	if n := e.items(rLocal, "acme/signed/_manifests/"+subject); n != 0 {
		t.Fatalf("docker-local holds the image: %d items", n)
	}
	testenv.WaitForExplained(t, "docker-local's signature to be trusted", 15*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM signatures s JOIN signature_trust t ON t.signature_id = s.id
			WHERE s.object_sha256 = decode($1, 'hex') AND t.state = 'internal'`, strings.TrimPrefix(digestOf(sig), "sha256:")) > 0
	}, func() string {
		return e.st.SignatureDiagnosisOf(`s.subject_sha256 = decode($1, 'hex')`, strings.TrimPrefix(subject, "sha256:"))
	})
	e.signatures(rVirtual, `{"onlyVerified":true}`)

	local, hub := testenv.DefaultProject+"/"+rLocal, testenv.DefaultProject+"/"+rHubA
	for _, c := range []struct {
		who, token string
		reads      bool // reads docker-local
		referrers  int  // the referrers through docker
		pull       int  // the status of the pull of the tag through docker
	}{
		{"the reader", e.reader, true, len(remote) + 1, http.StatusOK},
		{"the guest", e.guest, false, len(remote), http.StatusForbidden},
	} {
		// The referrers through docker are the union of the members the caller reads.
		a = e.do(c.token, "pull", http.MethodGet, rVirtual, "acme/signed/referrers/"+subject, nil)
		union := referrers(t, a.Body)
		if a.Status != http.StatusOK || len(union) != c.referrers || (union[digestOf(sig)] != "") != c.reads {
			t.Errorf("%s: the referrers through %s: %d %v, want hub-a's %v and docker-local's %s: %v", c.who, rVirtual, a.Status, union, remote,
				digestOf(sig), c.reads)
		}

		// docker's entry of the version: the members that hold it, the attachments of every member the caller reads, and the gate.
		v := e.virtualEntry(c.token)
		held := map[string]int{}
		var sigID int64
		for _, en := range slices.Concat(v.Signatures, v.Attestations) {
			for _, at := range en.Attachments {
				held[at.Repository]++
				if at.Repository == local {
					sigID = en.ID
				}
			}
		}
		if v.Class != "virtual" || !slices.Equal(v.Members, []string{hub}) || held[hub] != len(remote) || (held[local] == 1) != c.reads || held[local] > 1 {
			t.Errorf("%s: the entry of %s: class %s, members %v, attachments per member %v; want the holder hub-a, its %d and docker-local's: %v",
				c.who, rVirtual, v.Class, v.Members, held, len(remote), c.reads)
		}
		switch g := v.Gate; {
		case g == nil:
			t.Errorf("%s: the entry of %s carries no gate", c.who, rVirtual)
		case c.reads && (g.Decision != "pass" || g.PassedBy == nil || g.PassedBy.Kind != "signature" || g.PassedBy.Signature != sigID):
			t.Errorf("%s: the gate of %s: %+v, want a pass by docker-local's signature %d", c.who, rVirtual, g, sigID)
		case !c.reads && g.Decision != "refused":
			t.Errorf("%s: the gate of %s: %+v, want refused", c.who, rVirtual, g)
		}

		// The pull of the tag through docker: the download's gate decides as the entry's.
		a = e.do(c.token, "pull", http.MethodGet, rVirtual, "acme/signed/manifests/1.0", nil)
		if a.Status != c.pull {
			t.Errorf("%s: the pull of acme/signed:1.0 through %s: %d %s, want %d", c.who, rVirtual, a.Status, a.Body, c.pull)
		}
	}
}

// virtualEntry is docker's entry in the signatures answer of acme/signed 1.0 for the token's holder.
func (e *venv) virtualEntry(token string) sigEntry {
	e.t.Helper()
	var rep struct {
		Repositories []sigEntry `json:"repositories"`
	}
	scoped := "repository=" + url.QueryEscape(testenv.DefaultProject+"/"+rVirtual)
	a := e.st.Do(e.rep, http.MethodGet, "/api/v1/packages/"+view.ID("oci", "acme/signed")+"/versions/1.0/signatures?"+scoped, token, nil)
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &rep) != nil || len(rep.Repositories) != 1 {
		e.t.Fatalf("the signatures of 1.0 through %s: %d %s", rVirtual, a.Status, a.Body)
	}
	return rep.Repositories[0]
}

// sigEntry is what the case reads of one repository's entry of the answer.
type sigEntry struct {
	Class        string   `json:"class"`
	Members      []string `json:"members"`
	Signatures   []entry  `json:"signatures"`
	Attestations []entry  `json:"attestations"`
	Gate         *struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
		PassedBy *struct {
			Kind      string `json:"kind"`
			Signature int64  `json:"signature"`
		} `json:"passedBy"`
	} `json:"gate"`
}

// entry is what the case reads of one signature or attestation of the answer: its id and the repositories that hold it.
type entry struct {
	ID          int64 `json:"id"`
	Attachments []struct {
		Repository string `json:"repository"`
	} `json:"attachments"`
}

// trustKey makes the public key an anchor of the installation (R-SIG-015).
func (e *venv) trustKey(key *ecdsa.PrivateKey) {
	e.t.Helper()
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		e.t.Fatal(err)
	}
	anchor, _ := json.Marshal(map[string]any{
		"key": "image-publisher", "title": "Image publisher", "kind": "public-key",
		"publicKey": map[string]any{"keys": []map[string]string{{"pem": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))}}},
	})
	if a := e.st.Do(e.rep, http.MethodPost, "/api/v1/signatures/anchors", e.admin, anchor, "Content-Type", "application/json"); a.Status != http.StatusCreated {
		e.t.Fatalf("the anchor: %d %s", a.Status, a.Body)
	}
}

// signatures sets the member signatures of a repository as the administrator (R-SIG-040, R-SIG-061).
func (e *venv) signatures(repo, member string) {
	e.t.Helper()
	path := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + repo
	cur := e.st.Do(e.rep, http.MethodGet, path, e.admin, nil)
	a := e.st.Do(e.rep, http.MethodPatch, path, e.admin, `{"signatures":`+member+`}`,
		"Content-Type", "application/merge-patch+json", "If-Match", cur.Header.Get("ETag"))
	if a.Status != http.StatusOK {
		e.t.Fatalf("the member signatures of %s: %d %s", repo, a.Status, a.Body)
	}
}
