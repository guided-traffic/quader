package oci

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
)

// TestR_OCI_053_ABuildCacheIsNoImage: BuildKit's cache in its image-manifest form names an image layer, which made it an image to scan,
// so the image scanning read a build's intermediate layers and a finding could block a `--cache-from`. Its config
// `application/vnd.buildkit.cacheconfig.v0` makes it no image (Q-OCI-311). Unit, milliseconds, the fixture of manifest/testdata/buildcache.
func TestR_OCI_053_ABuildCacheIsNoImage(t *testing.T) {
	m := parsed(t, cacheFixture(t, "manifest.json"), ctImage)
	if IsImage(m) {
		t.Error("a build cache in the image-manifest form is an image to scan")
	}
	if in := manifestInput(1, "app", m, nil); in.Image {
		t.Error("the row of a build cache is recorded as an image")
	}
}

// TestR_OCI_053_BothFormsOfABuildCacheAreKindBuildCache: the image-manifest form is known by its config, the index form by its cache
// config entry, whose media type the row records as its artifact type (manifest.RowArtifactType), so that a list, which reads the row
// alone, names both "Build cache" (and the index's Docker spelling); none is an image to scan. Unit, milliseconds, the three fixtures.
func TestR_OCI_053_BothFormsOfABuildCacheAreKindBuildCache(t *testing.T) {
	for _, fx := range []struct{ file, contentType string }{{"manifest.json", ctImage}, {"index.json", ctIndex}, {"list.json", manifest.MediaTypeDockerList}} {
		m := parsed(t, cacheFixture(t, fx.file), fx.contentType)
		if !manifest.BuildCache(m) || IsImage(m) {
			t.Errorf("%s: a build cache %v, an image %v", fx.file, manifest.BuildCache(m), IsImage(m))
		}
		in := manifestInput(1, "app", m, nil)
		if in.ArtifactType != manifest.MediaTypeBuildCacheConfig {
			t.Errorf("%s: the row's artifact type is %q", fx.file, in.ArtifactType)
		}
		if got := artifactKind(m.MediaType, in.ArtifactType, "", in.Image); got != kindBuildCache {
			t.Errorf("%s: kind %q, want %q", fx.file, got, kindBuildCache)
		}
	}
	// An index of images is no cache, and keeps no artifact type of its own.
	if m := parsed(t, indexOf(seedDigest+" linux/amd64"), ctIndex); manifest.BuildCache(m) || manifest.RowArtifactType(m) != "" {
		t.Error("an index of images is read as a build cache")
	}
}

// TestR_OCI_053_ABuildCacheIsNeverTheLatest: BuildKit's cache pushed as Buildx pushes it (the fixture's manifest, config and layer) under
// `buildcache`, beside `latest` of an image, a release `1.0` and a pre-release `2.0-rc.1`: where the order picks the cache, the format
// names the image's other tags, the release first, then the pre-release, then the tags no order ranks; for a tag that is no cache it names
// nothing and the order's choice stands. Unit, milliseconds, the fixture's four files and three images of a few bytes.
func TestR_OCI_053_ABuildCacheIsNeverTheLatest(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	fx.image("app", "latest", "latest layer")
	fx.image("app", "1.0", "release layer")
	fx.image("app", "2.0-rc.1", "pre-release layer")
	for _, f := range []string{"cache-config.json", "layer-1.tar.gz", "layer-2.tar.gz"} {
		fx.blob("app", cacheFixture(t, f))
	}
	fx.wantStatus(fx.put("app/manifests/buildcache", cacheFixture(t, "manifest.json"), ctImage), http.StatusCreated, "")

	ctx := context.Background()
	vs, _, err := fx.h.Packages().Versions(ctx, fx.h.Ref(), "app")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]formats.VersionID{}
	asked := make([]formats.ViewVersion, 0, len(vs))
	for _, v := range vs {
		ids[v.Version] = v.ID
		asked = append(asked, formats.ViewVersion{ID: v.ID, Repo: fx.h.Ref(), Package: "app", Version: v.Version})
	}
	got, err := New().ViewLatest(ctx, fx.h, asked)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !slices.Equal(got[ids["buildcache"]], []string{"1.0", "2.0-rc.1", "latest"}) {
		t.Errorf("ViewLatest = %v, want the cache's id alone, naming 1.0, 2.0-rc.1 and latest", got)
	}
	cache := []formats.ViewVersion{{ID: ids["buildcache"], Repo: fx.h.Ref(), Package: "app", Version: "buildcache"}}
	data, err := New().View().Describe(ctx, fx.h, cache, formats.ViewDetails, nil)
	if err != nil || data[ids["buildcache"]].Metadata["kind"] != kindBuildCache {
		t.Errorf("the cache's details = %v, %v, want the kind %s", data, err, kindBuildCache)
	}
	if m, ok := fx.twin.manifests[mkey{fx.h.Ref().ID, "app", hexOf(sha(cacheFixture(t, "manifest.json")))}]; !ok || m.Image {
		t.Errorf("the cache's row: recorded %v, an image %v", ok, m.Image)
	}
}
