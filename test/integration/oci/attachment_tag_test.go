//go:build integration

package oci

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// attachmentTagMoves: R-OCI-055. A person with deploy and without overwrite signs an image twice by cosign's tag scheme: the second
// signature appends a layer to the manifest the .sig tag names, with a new config, and the tag moves (201); a push that drops the first
// signature is refused (403 DENIED) and the tag stays. Payloads of bytes on the installation of TestProtocol.
func attachmentTagMoves(t *testing.T, p *proto) {
	pusher := p.as("pusher")
	const name = "sig/app"
	img := newImage("signed")
	want(t, p.pushImage(pusher, repoLocal, name, "1", img), http.StatusCreated, "")
	sig := "sha256-" + strings.TrimPrefix(img.digest(), "sha256:") + ".sig"
	cfg1, cfg2 := []byte(`{"rootfs":{"diff_ids":["one"]}}`), []byte(`{"rootfs":{"diff_ids":["one","two"]}}`)
	first, second := []byte(`{"critical":{"signer":"one"}}`), []byte(`{"critical":{"signer":"two"}}`)
	for _, b := range [][]byte{cfg1, cfg2, first, second} {
		want(t, p.uploadBlob(0, pusher, repoLocal, name, b), http.StatusCreated, "")
	}
	layer := func(payload []byte, signature string) string {
		return fmt.Sprintf(`{"mediaType":"application/vnd.dev.cosign.simplesigning.v1+json","digest":%q,"size":%d,`+
			`"annotations":{"dev.cosignproject.cosign/signature":%q}}`, digestOf(payload), len(payload), signature)
	}
	doc := func(cfg []byte, layers ...string) []byte {
		return fmt.Appendf(nil, `{"schemaVersion":2,"mediaType":%q,"config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":%d},"layers":[%s]}`,
			manifestType, digestOf(cfg), len(cfg), strings.Join(layers, ","))
	}
	one, two := doc(cfg1, layer(first, "MEUC-one")), doc(cfg2, layer(first, "MEUC-one"), layer(second, "MEUC-two"))
	tagIs := func(want []byte) {
		t.Helper()
		if got := hdr(p.as1("reader", http.MethodGet, repo(repoLocal, name)+"/manifests/"+sig, nil), "Docker-Content-Digest"); got != digestOf(want) {
			t.Fatalf("the .sig tag points at %s, want %s", got, digestOf(want))
		}
	}
	want(t, p.putManifest(1, pusher, repoLocal, name, sig, manifestType, one), http.StatusCreated, "")
	want(t, p.putManifest(2, pusher, repoLocal, name, sig, manifestType, two), http.StatusCreated, "")
	tagIs(two)
	want(t, p.putManifest(0, pusher, repoLocal, name, sig, manifestType, doc(cfg2, layer(second, "MEUC-two"))), http.StatusForbidden, "DENIED")
	tagIs(two)
}
