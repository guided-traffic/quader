//go:build integration

package oci

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cacheFile reads a fixture of BuildKit's two cache forms, written once from BuildKit's sources (its README names where each shape comes
// from); a few hundred bytes each.
func cacheFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "internal", "formats", "oci", "manifest", "testdata", "buildcache", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// buildCaches: R-OCI-053, the requests `docker buildx build --cache-to type=registry` sends, in process: the layers and the cache
// config uploaded, then the cache under a tag in each of its forms (the OCI index and the Docker list of
// image-manifest=false, the image manifest of BuildKit's default). Each is stored and pulled back by its tag byte for byte. The index
// holds its entries as blobs without a platform, as an image manifest holds its config and layers: the reference rows the untagged sweep
// reads, so a blob it names cannot be deleted while it exists; its size is its blobs'. An index naming a blob that was not uploaded is
// refused. Six documents and blobs of a few hundred bytes on the installation of TestProtocol.
func buildCaches(t *testing.T, p *proto) {
	pusher := p.as("pusher")
	const name = "bc/cache"
	var blobBytes int64
	for _, f := range []string{"layer-1.tar.gz", "layer-2.tar.gz", "cache-config.json"} {
		b := cacheFile(t, f)
		blobBytes += int64(len(b))
		want(t, p.uploadBlob(0, pusher, repoLocal, name, b), http.StatusCreated, "")
	}
	index := cacheFile(t, "index.json")
	want(t, p.putManifest(0, pusher, repoLocal, name, "buildcache-index", indexType, index), http.StatusCreated, "")

	refs := p.st.Text(`SELECT string_agg(kind || ':' || COALESCE(platform, ''), ',') FROM oci_references WHERE name = $1 AND manifest = decode($2, 'hex')`,
		name, strings.TrimPrefix(digestOf(index), "sha256:"))
	if refs != "blob:,blob:,blob:" {
		t.Errorf("the index's references %q, want three blobs without a platform", refs)
	}
	if size := p.count(`SELECT content_size FROM oci_manifests WHERE name = $1 AND digest = decode($2, 'hex')`,
		name, strings.TrimPrefix(digestOf(index), "sha256:")); size != blobBytes {
		t.Errorf("the index's content size %d, want its blobs' %d", size, blobBytes)
	}
	config := digestOf(cacheFile(t, "cache-config.json"))
	want(t, p.as1("deleter", http.MethodDelete, repo(repoLocal, name)+"/blobs/"+config, nil), http.StatusConflict, "DENIED")

	for _, form := range []struct{ tag, file, mediaType string }{
		{"buildcache-list", "list.json", "application/vnd.docker.distribution.manifest.list.v2+json"},
		{"buildcache", "manifest.json", manifestType},
	} {
		want(t, p.putManifest(0, pusher, repoLocal, name, form.tag, form.mediaType, cacheFile(t, form.file)), http.StatusCreated, "")
	}
	for _, form := range []struct{ tag, file, mediaType string }{
		{"buildcache-index", "index.json", indexType},
		{"buildcache-list", "list.json", "application/vnd.docker.distribution.manifest.list.v2+json"},
		{"buildcache", "manifest.json", manifestType},
	} {
		got := p.as1("reader", http.MethodGet, repo(repoLocal, name)+"/manifests/"+form.tag, nil, "Accept", form.mediaType)
		if got.Status != http.StatusOK || !bytes.Equal(got.Body, cacheFile(t, form.file)) || hdr(got, "Content-Type") != form.mediaType {
			t.Errorf("%s: %d %s %q", form.tag, got.Status, hdr(got, "Content-Type"), got.Body)
		}
	}
	got := p.as1("reader", http.MethodGet, repo(repoLocal, name)+"/blobs/"+config, nil)
	if got.Status != http.StatusOK || !bytes.Equal(got.Body, cacheFile(t, "cache-config.json")) {
		t.Errorf("the cache config: %d", got.Status)
	}

	missing := bytes.Replace(index, []byte(config), []byte(digestOf([]byte("never uploaded"))), 1)
	want(t, p.putManifest(0, pusher, repoLocal, name, "buildcache-broken", indexType, missing), http.StatusBadRequest, "MANIFEST_BLOB_UNKNOWN")
}
