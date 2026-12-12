//go:build integration

package oci

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// foreignLayers: R-OCI-056, urls make no layer foreign. A manifest whose distributable layer carries urls and
// was not uploaded, and an index whose entry carries urls and was not pushed, answer 400 MANIFEST_BLOB_UNKNOWN; the same layer uploaded
// is accepted, and so is a manifest whose Docker foreign layer was never uploaded. Every URL names a listener of the test, which sees no
// request through the pushes and the pull. Payloads of bytes on the installation of TestProtocol.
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

	want(t, p.putManifest(0, pusher, repoLocal, name, "foreign", manifestType, image("application/vnd.docker.image.rootfs.foreign.diff.tar.gzip")),
		http.StatusCreated, "")
	want(t, p.as1("reader", http.MethodGet, repo(repoLocal, name)+"/manifests/foreign", nil, "Accept", manifestType), http.StatusOK, "")

	want(t, p.uploadBlob(0, pusher, repoLocal, name, layer), http.StatusCreated, "")
	want(t, p.putManifest(0, pusher, repoLocal, name, "urls", manifestType, distributable), http.StatusCreated, "")
	if n := fetched.Load(); n != 0 {
		t.Errorf("the URLs of the descriptors saw %d requests", n)
	}
}
