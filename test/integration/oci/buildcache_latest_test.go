//go:build integration

package oci

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_OCI_053_ABuildCacheIsNeverTheLatestOfItsImage: an image tagged `main` and, a moment later, BuildKit's cache of its build under
// `buildcache`, two tags no order ranks, so the newer would be the latest: the package list names `main`, the format's statement over the
// listing passing over the cache (OCIBuildCacheLatest); a package that holds only a cache keeps it as its latest. The cache's row is no
// image. One replica and one of the role api; three pushes of a few hundred bytes; about 1 s.
func TestR_OCI_053_ABuildCacheIsNeverTheLatestOfItsImage(t *testing.T) {
	p := newProto(t, protoOptions{replicas: 1})
	layer := modelLayer{mediaType: "application/vnd.oci.image.layer.v1.tar+gzip", body: []byte("a layer of a few bytes")}
	img := modelImage(t, "", "application/vnd.oci.image.config.v1+json", []byte(`{"architecture":"amd64","os":"linux"}`), layer)
	cache := modelImage(t, "", "application/vnd.buildkit.cacheconfig.v0", []byte(`{"layers":[{"blob":"sha256:0"}],"records":[]}`), layer)
	want(t, p.pushImage(p.as("admin"), repoLocal, "builds/app", "main", img), http.StatusCreated, "")
	time.Sleep(10 * time.Millisecond) // the cache's tag is the newer
	want(t, p.pushImage(p.as("admin"), repoLocal, "builds/app", "buildcache", cache), http.StatusCreated, "")
	want(t, p.pushImage(p.as("admin"), repoLocal, "builds/only-cache", "buildcache", cache), http.StatusCreated, "")

	if n := p.st.Number(`SELECT count(*) FROM oci_manifests WHERE image AND artifact_type = 'application/vnd.buildkit.cacheconfig.v0'`); n != 0 {
		t.Errorf("%d build caches are recorded as images", n)
	}
	apiRep := p.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	a := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages?repository="+url.QueryEscape(project+"/"+repoLocal), p.admin, nil)
	if a.Status != http.StatusOK {
		t.Fatalf("the package list: %d %s", a.Status, a.Body)
	}
	latest := map[any]any{}
	items, _ := a.JSON(t)["items"].([]any)
	for _, it := range items {
		pkg := it.(map[string]any)
		latest[pkg["name"]] = pkg["latestVersion"]
	}
	if latest["builds/app"] != "main" || latest["builds/only-cache"] != "buildcache" {
		t.Errorf("the latest versions: %v, want main for builds/app and buildcache for builds/only-cache", latest)
	}
}
