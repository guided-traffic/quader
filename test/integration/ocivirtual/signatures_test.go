//go:build integration

package ocivirtual

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ocistub"
)

// TestR_SIG_027_AVirtualRepositoryShowsTheAttachmentsOfEveryMemberThatServesTheImage: acme/signed:1.0 of hub-a's upstream, pulled
// through the virtual repository docker with the two referrers a verifier reads; docker-local then holds the same image and a cosign
// signature of its digest. The referrers through docker are the union of both members' (R-OCI-027), and docker's entry in the
// signatures answer of the version lists the attachments of both members, each naming the member that holds it (R-SIG-008).
// Integration, about 4 s, the stub's image of 12 KiB and a signature of a few hundred bytes.
func TestR_SIG_027_AVirtualRepositoryShowsTheAttachmentsOfEveryMemberThatServesTheImage(t *testing.T) {
	e := newEnv(t, options{})
	subject := e.stubDigest("acme/signed", "1.0")
	if err := e.stubA.SetMode(ocistub.Mode{Referrers: true}); err != nil {
		t.Fatal(err)
	}

	// hub-a: a client's pull through docker stores the image, then the referrers a verifier reads, each by its digest.
	pulled := e.pull(rVirtual, "acme/signed", "1.0")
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

	// docker-local: the same image, pushed as its owner copies it, and a cosign signature of its digest, pushed by digest as cosign does.
	im := image{manifest: pulled.Body}
	for i, d := range manifestBlobs(t, pulled.Body) {
		b := e.get(rHubA, "acme/signed/blobs/"+d)
		if b.Status != http.StatusOK {
			t.Fatalf("blob %s: %d", d, b.Status)
		}
		if i == 0 {
			im.config = b.Body
		} else {
			im.layers = append(im.layers, b.Body)
		}
	}
	e.local("acme/signed", "1.0", im)
	payload := []byte(`{"critical":{"identity":{"docker-reference":"acme/signed"},"image":{"docker-manifest-digest":"` + subject +
		`"},"type":"cosign container image signature"},"optional":null}`)
	empty := []byte("{}")
	e.uploadBlob(rLocal, "acme/signed", empty)
	e.uploadBlob(rLocal, "acme/signed", payload)
	sig := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"artifactType":"application/vnd.dev.cosign.artifact.sig.v1+json",`+
		`"config":{"mediaType":"application/vnd.oci.empty.v1+json","digest":%q,"size":%d},`+
		`"layers":[{"mediaType":"application/vnd.dev.cosign.simplesigning.v1+json","digest":%q,"size":%d,`+
		`"annotations":{"dev.cosignproject.cosign/signature":"MEUCIQ=="}}],"subject":{"mediaType":%q,"digest":%q,"size":%d}}`,
		ctManifest, digestOf(empty), len(empty), digestOf(payload), len(payload), ctManifest, subject, len(pulled.Body)))
	if a := e.putManifest(rLocal, "acme/signed", digestOf(sig), sig); a.Status != http.StatusCreated {
		t.Fatalf("push the signature to %s: %d %s", rLocal, a.Status, a.Body)
	}

	// The referrers through docker are the union of its members'.
	a = e.get(rVirtual, "acme/signed/referrers/"+subject)
	if union := referrers(t, a.Body); a.Status != http.StatusOK || len(union) != len(remote)+1 || union[digestOf(sig)] == "" {
		t.Errorf("the referrers through %s: %d %v, want hub-a's %v and docker-local's %s", rVirtual, a.Status, union, remote, digestOf(sig))
	}

	// docker's entry of the version lists the attachments of both members.
	var rep struct {
		Repositories []struct {
			Class        string   `json:"class"`
			Members      []string `json:"members"`
			Signatures   []entry  `json:"signatures"`
			Attestations []entry  `json:"attestations"`
		} `json:"repositories"`
	}
	scoped := "repository=" + url.QueryEscape(testenv.DefaultProject+"/"+rVirtual)
	a = e.st.Do(e.rep, http.MethodGet, "/api/v1/packages/"+view.ID("oci", "acme/signed")+"/versions/1.0/signatures?"+scoped, e.reader, nil)
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &rep) != nil || len(rep.Repositories) != 1 {
		t.Fatalf("the signatures of 1.0 through %s: %d %s", rVirtual, a.Status, a.Body)
	}
	v := rep.Repositories[0]
	held := map[string]int{}
	for _, en := range slices.Concat(v.Signatures, v.Attestations) {
		for _, at := range en.Attachments {
			held[at.Repository]++
		}
	}
	local, hub := testenv.DefaultProject+"/"+rLocal, testenv.DefaultProject+"/"+rHubA
	if v.Class != "virtual" || !slices.Equal(v.Members, []string{local, hub}) || len(v.Signatures) != 1 || held[local] != 1 || held[hub] != len(remote) {
		t.Errorf("the entry of %s: class %s, members %v, %d signatures, attachments per member %v; want docker-local's signature and hub-a's %d:\n%s",
			rVirtual, v.Class, v.Members, len(v.Signatures), held, len(remote), a.Body)
	}
}

// entry is what the case reads of one signature or attestation of the answer: the repositories that hold it.
type entry struct {
	Attachments []struct {
		Repository string `json:"repository"`
	} `json:"attachments"`
}
