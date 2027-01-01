//go:build integration

package ocilocal

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/vuln/imagescan"
)

// TestR_SIG_025_AnImagesDeletionTakesItsSignatures: an image with a referrer and a cosign .sig tag, as a push leaves them; the delete of
// the image's manifest takes the referrer, the .sig tag and the manifest it points at, and with them their attachments in the signature
// store; a .sig manifest a second tag names stays. The image scanning's selection names the image and no signature manifest
// (R-SIG-024). Integration, about 2 s, bytes.
func TestR_SIG_025_AnImagesDeletionTakesItsSignatures(t *testing.T) {
	e := newEnv(t)
	e.trashOff() // the attachments' rows go with a permanent removal; the trash keeps them for the restore
	repo := e.repoID(repoLocal)
	layer := e.put(repoLocal, "app/_blobs/"+dg(sha256Of("layer")), "layer", "application/octet-stream")
	img := e.manifestOf(repoLocal, "app", `{"schemaVersion":2,"mediaType":"`+manifest+`","config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":"`+dg(layer)+`","size":5},"layers":[]}`, manifest, nil, "", ref{layer, "blob"})
	referrer := e.manifestOf(repoLocal, "app", `{"schemaVersion":2,"mediaType":"`+manifest+`","artifactType":"application/vnd.cncf.notary.signature","config":{"mediaType":"application/vnd.oci.empty.v1+json","digest":"`+dg(layer)+`","size":5},"layers":[{"mediaType":"application/jose+json","digest":"`+dg(layer)+`","size":5}],"subject":{"mediaType":"`+manifest+`","digest":"`+dg(img.digest)+`","size":10}}`,
		manifest, &img.digest, "application/vnd.cncf.notary.signature")
	sigBody := `{"schemaVersion":2,"mediaType":"` + manifest + `","config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":"` + dg(layer) + `","size":5},"layers":[{"mediaType":"application/vnd.dev.cosign.simplesigning.v1+json","digest":"` + dg(layer) + `","size":5}]}`
	sig := e.manifestOf(repoLocal, "app", sigBody, manifest, nil, "application/vnd.oci.image.config.v1+json", ref{layer, "blob"})
	sigTag := "sha256-" + hex.EncodeToString(img.digest[:]) + ".sig"
	e.put(repoLocal, "app/_tags/"+sigTag, sigBody, manifest)
	e.tag(repoLocal, "app", "1.0", `{"schemaVersion":2,"mediaType":"`+manifest+`","config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":"`+dg(layer)+`","size":5},"layers":[]}`)

	attachments := func() int64 {
		return e.st.Number(`SELECT count(*) FROM signature_attachments WHERE repo_id = $1`, repo)
	}
	if n := attachments(); n != 2 {
		t.Fatalf("%d attachments after the push, want the referrer's and the .sig tag's", n)
	}

	// The image scanning's selection: the image only (R-SIG-024).
	ctx := context.Background()
	if err := e.db.InTx(ctx, func(tx meta.Tx) error {
		ptx, _ := postgres.Unwrap(tx)
		_, err := q.New(ptx).VulnImageDiscover(ctx, q.VulnImageDiscoverParams{MaxRows: 100, Tool: imagescan.ToolGrype})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := e.strings(`SELECT encode(digest, 'hex') FROM vuln_image_scan WHERE repo_id = $1 ORDER BY 1`, repo); len(got) != 1 || got[0] != hex.EncodeToString(img.digest[:]) {
		t.Errorf("the image scanning selected %v, want the image %x alone", got, img.digest)
	}

	if a := e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+repoLocal+"/"+img.path(), e.tokAdmin, nil); a.Status/100 != 2 {
		t.Fatalf("DELETE: %d %s", a.Status, a.Body)
	}
	for _, p := range []string{img.path(), referrer.path(), sig.path(), "app/_tags/" + sigTag} {
		if e.itemCount(repoLocal, p) != 0 {
			t.Errorf("%s stayed", p)
		}
	}
	if n := attachments(); n != 0 {
		t.Errorf("%d attachments stayed", n)
	}
}

// TestR_SIG_025_ASignatureManifestASecondTagNamesStays: the .sig tag goes with its image, and the manifest it points at stays while a
// second tag names it. Integration, about 1 s, bytes.
func TestR_SIG_025_ASignatureManifestASecondTagNamesStays(t *testing.T) {
	e := newEnv(t)
	layer := e.put(repoLocal, "app/_blobs/"+dg(sha256Of("layer")), "layer", "application/octet-stream")
	img := e.manifestOf(repoLocal, "app", `{"image":1}`, manifest, nil, "", ref{layer, "blob"})
	sigBody := `{"cosign":1}`
	sig := e.manifestOf(repoLocal, "app", sigBody, manifest, nil, "")
	sigTag := "sha256-" + hex.EncodeToString(img.digest[:]) + ".sig"
	e.put(repoLocal, "app/_tags/"+sigTag, sigBody, manifest)
	e.tag(repoLocal, "app", "keep", sigBody)
	if a := e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+repoLocal+"/"+img.path(), e.tokAdmin, nil); a.Status/100 != 2 {
		t.Fatalf("DELETE: %d %s", a.Status, a.Body)
	}
	if e.itemCount(repoLocal, "app/_tags/"+sigTag) != 0 {
		t.Error("the .sig tag stayed")
	}
	if e.itemCount(repoLocal, sig.path()) != 1 || e.itemCount(repoLocal, "app/_tags/keep") != 1 {
		t.Error("the manifest a second tag names went")
	}
}

// TestR_SIG_063_AnArchiveUnderASignaturesTypeIsJudgedByTheGate: the gate is on, and two manifests of the older cosign layout are pushed, one
// under an image's .sig tag and one under a tag of its own, both with an image config and a layer of the simple-signing type. The one whose
// layer is a payload is an attachment: a reader pulls it by tag and by digest without a signature. The one whose layer is an archive is
// an artifact: both pulls are refused. Integration, about 1 s, two layers of at most 2 KiB.
func TestR_SIG_063_AnArchiveUnderASignaturesTypeIsJudgedByTheGate(t *testing.T) {
	e := newEnv(t)
	path := "/api/v1/projects/" + project + "/repositories/" + repoLocal
	cur := e.st.Do(e.r, http.MethodGet, path, e.tokAdmin, nil)
	if a := e.st.Do(e.r, http.MethodPatch, path, e.tokAdmin, []byte(`{"signatures":{"onlyVerified":true}}`),
		"Content-Type", "application/merge-patch+json", "If-Match", cur.Header.Get("ETag")); a.Status != http.StatusOK {
		t.Fatalf("the gate: %d %s", a.Status, a.Body)
	}
	push := func(tag, layer string) (digest string) {
		t.Helper()
		cfg := `{"architecture":"","os":"","config":{},"rootfs":{"type":"layers","diff_ids":["` + dg(sha256Of(layer)) + `"]}}`
		for _, b := range []string{cfg, layer} {
			if a := e.v2(http.MethodPost, "app", "blobs/uploads/?digest="+url.QueryEscape(dg(sha256Of(b))), b, "application/octet-stream"); a.Status != http.StatusCreated {
				t.Fatalf("a blob of %s: %d %s", tag, a.Status, a.Body)
			}
		}
		body := fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":%d},`+
			`"layers":[{"mediaType":"application/vnd.dev.cosign.simplesigning.v1+json","digest":%q,"size":%d}]}`,
			manifest, dg(sha256Of(cfg)), len(cfg), dg(sha256Of(layer)), len(layer))
		if a := e.v2(http.MethodPut, "app", "manifests/"+tag, body, manifest); a.Status != http.StatusCreated {
			t.Fatalf("the push of %s: %d %s", tag, a.Status, a.Body)
		}
		return dg(sha256Of(body))
	}
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	if err := tw.WriteHeader(&tar.Header{Name: "file", Mode: 0o644, Size: 4}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write([]byte("text"))
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	sigTag := "sha256-" + strings.Repeat("ab", 32) + ".sig"
	signature := push(sigTag, `{"critical":{"type":"cosign container image signature"},"optional":null}`)
	image := push("1.0", archive.String())
	for _, ref := range []string{sigTag, signature} {
		if a := e.v2As(e.tokRead, http.MethodGet, "app", "manifests/"+ref, "", ""); a.Status != http.StatusOK {
			t.Errorf("the signature manifest by %s: %d %s", ref, a.Status, a.Body)
		}
	}
	for _, ref := range []string{"1.0", image} {
		if a := e.v2As(e.tokRead, http.MethodGet, "app", "manifests/"+ref, "", ""); a.Status != http.StatusForbidden {
			t.Errorf("an archive under a signature's type by %s: %d %s, want 403", ref, a.Status, a.Body)
		}
	}
}
