//go:build integration

package oci

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// foreignLayers: R-OCI-056. A manifest whose layer is of a foreign media type is refused, 400 MANIFEST_INVALID naming the layer, and
// nothing of it is stored; one stored before the refusal (its row's layer given the foreign type, as such a push recorded it) is
// answered the same, by tag and by digest. urls make no layer foreign: a manifest whose distributable layer carries urls and was not
// uploaded, and an index whose entry carries urls and was not pushed, answer 400 MANIFEST_BLOB_UNKNOWN; the same layer uploaded is
// accepted. Every URL names a listener of the test, which sees no request. Payloads of bytes on the installation of TestProtocol.
func foreignLayers(t *testing.T, p *proto) {
	var fetched atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fetched.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	pusher := p.as("pusher")
	const name = "fl/app"
	cfg, layer := []byte(`{"architecture":"amd64","os":"windows"}`), []byte("a layer that is held by a registry")
	want(t, p.uploadBlob(0, pusher, repoLocal, name, cfg), http.StatusCreated, "")
	image := func(layerType string) []byte {
		return fmt.Appendf(nil, `{"schemaVersion":2,"mediaType":%q,"config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":%d},`+
			`"layers":[{"mediaType":%q,"digest":%q,"size":%d,"urls":[%q]}]}`,
			manifestType, digestOf(cfg), len(cfg), layerType, digestOf(layer), len(layer), srv.URL+"/layer")
	}

	distributable := image("application/vnd.oci.image.layer.v1.tar+gzip")
	want(t, p.putManifest(0, pusher, repoLocal, name, "urls", manifestType, distributable), http.StatusBadRequest, "MANIFEST_BLOB_UNKNOWN")
	idx := fmt.Appendf(nil, `{"schemaVersion":2,"mediaType":%q,"manifests":[{"mediaType":%q,"digest":%q,"size":%d,"urls":[%q],`+
		`"platform":{"os":"windows","architecture":"amd64"}}]}`, indexType, manifestType, digestOf(distributable), len(distributable), srv.URL+"/child")
	want(t, p.putManifest(0, pusher, repoLocal, name, "index", indexType, idx), http.StatusBadRequest, "MANIFEST_BLOB_UNKNOWN")

	for _, mt := range []string{"application/vnd.docker.image.rootfs.foreign.diff.tar.gzip", "application/vnd.oci.image.layer.nondistributable.v1.tar+gzip"} {
		a := p.putManifest(0, pusher, repoLocal, name, "foreign", manifestType, image(mt))
		want(t, a, http.StatusBadRequest, "MANIFEST_INVALID")
		if !strings.Contains(string(a.Body), digestOf(layer)) || !strings.Contains(string(a.Body), "outside the registry") {
			t.Errorf("the refusal of a layer of %s names neither the layer nor why: %s", mt, a.Body)
		}
	}
	want(t, p.as1("reader", http.MethodGet, repo(repoLocal, name)+"/manifests/foreign", nil, "Accept", manifestType), http.StatusNotFound, "MANIFEST_UNKNOWN")

	want(t, p.uploadBlob(0, pusher, repoLocal, name, layer), http.StatusCreated, "")
	want(t, p.putManifest(0, pusher, repoLocal, name, "urls", manifestType, distributable), http.StatusCreated, "")
	want(t, p.as1("reader", http.MethodGet, repo(repoLocal, name)+"/manifests/urls", nil, "Accept", manifestType), http.StatusOK, "")

	// The image stored before the refusal: the row records its layer with the foreign type.
	p.st.Exec(`UPDATE oci_manifests SET blobs = jsonb_set(blobs, '{layers,0,mediaType}', '"application/vnd.docker.image.rootfs.foreign.diff.tar.gzip"')
		WHERE name = $1 AND digest = $2`, name, sumBytes(string(distributable)))
	for _, ref := range []string{"urls", digestOf(distributable)} {
		a := p.as1("reader", http.MethodGet, repo(repoLocal, name)+"/manifests/"+ref, nil, "Accept", manifestType)
		want(t, a, http.StatusBadRequest, "MANIFEST_INVALID")
		if !strings.Contains(string(a.Body), digestOf(layer)) {
			t.Errorf("the pull of %s does not name the foreign layer: %s", ref, a.Body)
		}
	}
	if n := fetched.Load(); n != 0 {
		t.Errorf("the URLs of the descriptors saw %d requests", n)
	}
}
