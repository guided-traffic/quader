package oci

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
)

// TestR_OCI_053_ABuildCacheIsNoImage: BuildKit's cache in its image-manifest form names an image layer, which made it an image to scan,
// so the image scanning read a build's intermediate layers and a finding could block a `--cache-from`. Its config's bytes make it no image
// (Q-OCI-311, Q-OCI-5740): while they are not read, the row is an image's and names the config it waits for; under any other config it is an
// image for good. Unit, milliseconds, the fixtures of manifest/testdata/buildcache, one of them recorded.
func TestR_OCI_053_ABuildCacheIsNoImage(t *testing.T) {
	for _, dir := range []string{"", "recorded"} {
		m := parsed(t, cacheFixture(t, filepath.Join(dir, "manifest.json")), ctImage)
		config := cacheFixture(t, filepath.Join(dir, "cache-config.json"))
		if sha(config) != m.Config.Digest {
			t.Fatalf("%q: the manifest names the config %s, the file is %s", dir, m.Config.Digest, sha(config))
		}
		sum := blobOf(config)
		for _, tc := range []struct {
			name   string
			cache  manifest.CacheConfig
			image  bool
			unread *[32]byte
			kind   string
		}{
			{"read", manifest.ReadCacheConfig(config), false, nil, kindBuildCache},
			{"not read yet", manifest.CacheConfigUnread, true, &sum, "image"},
			{"another blob", manifest.CacheConfigOther, true, nil, "image"},
		} {
			in := manifestInput(1, "app", m, nil, tc.cache, manifest.LayersUnread)
			if in.Image != tc.image || !reflect.DeepEqual(in.CacheConfigUnread, tc.unread) {
				t.Errorf("%q, %s: an image %v, waits for %x; want %v, %x", dir, tc.name, in.Image, in.CacheConfigUnread, tc.image, tc.unread)
			}
			if kind := artifactKind(m.MediaType, in.ArtifactType, m.Config.MediaType, in.Image); kind != tc.kind {
				t.Errorf("%q, %s: kind %q, want %q", dir, tc.name, kind, tc.kind)
			}
		}
	}
	// Without a layer a runtime unpacks nothing waits: the manifest is no image whatever its config holds.
	bare := manifestInput(1, "app", parsed(t, signatureManifest("", descOf(manifest.MediaTypeBuildCacheConfig, seedConfig), nil, nil,
		descOf("application/vnd.example.note", seedLayer)), ctImage), nil, manifest.CacheConfigUnread, manifest.LayersUnread)
	if bare.Image || bare.CacheConfigUnread != nil {
		t.Errorf("a cache config over a layer no runtime reads: an image %v, waits for %x", bare.Image, bare.CacheConfigUnread)
	}
}

// TestR_VULN_059_AConfigLeavesAManifestOutByItsBytes: the media type of the empty config or of BuildKit's cache config leaves nothing out of
// the scanning by itself (Q-OCI-5740): over an image's configuration, a manifest under either type is an image and reads as one. The empty
// config is the blob {}, as an ORAS artifact names it. Unit, milliseconds, a recorded manifest and manifests of a few hundred bytes.
func TestR_VULN_059_AConfigLeavesAManifestOutByItsBytes(t *testing.T) {
	oras, err := os.ReadFile(filepath.Join("manifest", "testdata", "oras", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if sha([]byte(emptyConfigJSON)) != emptyConfigDigest {
		t.Fatalf("the digest of the empty config is %s", sha([]byte(emptyConfigJSON)))
	}
	configuration := []byte(`{"architecture":"amd64","os":"linux","rootfs":{"type":"layers","diff_ids":["` + sha(seedLayer) + `"]}}`)
	other := manifest.ReadCacheConfig(configuration)
	layer := descOf("application/vnd.oci.image.layer.v1.tar", seedLayer)
	for _, tc := range []struct {
		name  string
		body  []byte
		cache manifest.CacheConfig
		image bool
	}{
		{"an ORAS artifact", oras, manifest.CacheConfigUnread, false},
		{"the empty type over an image's configuration", signatureManifest("", descOf(mediaTypeEmpty, configuration), nil, nil, layer), manifest.CacheConfigUnread, true},
		{"the empty type in another case over the empty config", signatureManifest("", descOf("Application/Vnd.OCI.Empty.v1+json", seedConfig), nil, nil, layer), manifest.CacheConfigUnread, false},
		{"the empty type over other bytes and no layer of a runtime's", signatureManifest("", descOf(mediaTypeEmpty, configuration), nil, nil,
			descOf("application/vnd.example.note", seedLayer)), manifest.CacheConfigUnread, false},
		{"the cache type over an image's configuration", signatureManifest("", descOf(manifest.MediaTypeBuildCacheConfig, configuration), nil, nil, layer), other, true},
		{"another type, whatever was read of a cache", signatureManifest("", descOf("application/vnd.example.config+json", configuration), nil, nil, layer), manifest.CacheConfigCache, true},
	} {
		m := parsed(t, tc.body, ctImage)
		in := manifestInput(1, "app", m, nil, tc.cache, manifest.LayersUnread)
		if in.Image != tc.image || in.CacheConfigUnread != nil {
			t.Errorf("%s: an image %v, waits for %x; want %v and no wait", tc.name, in.Image, in.CacheConfigUnread, tc.image)
		}
		if kind := artifactKind(m.MediaType, in.ArtifactType, m.Config.MediaType, in.Image); (kind == "image") != tc.image {
			t.Errorf("%s: kind %q", tc.name, kind)
		}
	}
}

// TestR_VULN_059_OnlyAnOCIManifestIsLeftOutByItsConfig: in an OCI image manifest the blob {} under any config type but an image's leaves the
// manifest out of the scanning, an artifact of the older layout among them, also where the document names no media type; under Docker's
// manifest type no config does, since its type says nothing there of what the manifest is, and nothing waits for a cache config to be read.
// Unit, milliseconds, a recorded manifest of 521 bytes and manifests of a few hundred.
func TestR_VULN_059_OnlyAnOCIManifestIsLeftOutByItsConfig(t *testing.T) {
	const unknown, fileLayer = "application/vnd.unknown.config.v1+json", "application/vnd.oci.image.layer.v1.tar"
	older, err := os.ReadFile(filepath.Join("manifest", "testdata", "oras", "older-layout.json"))
	if err != nil {
		t.Fatal(err)
	}
	named := func(manifestType string, config sigDesc, layerType string) []byte {
		b, err := json.Marshal(map[string]any{
			"schemaVersion": 2, "mediaType": manifestType, "config": config, "layers": []sigDesc{descOf(layerType, seedLayer)},
		})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	empty, other := []byte(emptyConfigJSON), []byte(`{"example":1}`)
	docker := manifest.MediaTypeDockerManifest
	type row struct {
		name, contentType string
		body              []byte
		cache             manifest.CacheConfig
		image             bool
	}
	rows := []row{
		{"an artifact of the older layout", ctImage, older, manifest.CacheConfigUnread, false},
		{"the empty object under an artifact's type", ctImage, named(ctImage, descOf("application/vnd.example.report", empty), fileLayer), manifest.CacheConfigUnread, false},
		{"the empty object under the cache config's type", ctImage, named(ctImage, descOf(manifest.MediaTypeBuildCacheConfig, empty), fileLayer), manifest.CacheConfigUnread, false},
		{"the empty object in a document that names no media type", ctImage, bytes.Replace(named(ctImage, descOf(mediaTypeEmpty, empty), fileLayer),
			[]byte(`,"mediaType":"`+ctImage+`"`), nil, 1), manifest.CacheConfigUnread, false},
		{"another object under the unknown type", ctImage, named(ctImage, descOf(unknown, other), fileLayer), manifest.CacheConfigUnread, true},
	}
	for _, imageType := range []string{
		manifest.MediaTypeImageConfig, manifest.MediaTypeDockerConfig, "application/octet-stream", "application/json", "text/html",
	} {
		rows = append(rows, row{"the empty object under " + imageType, ctImage, named(ctImage, descOf(imageType, empty), fileLayer), manifest.CacheConfigUnread, true})
	}
	const rootfs = "application/vnd.docker.image.rootfs.diff.tar.gzip"
	for _, configType := range []string{mediaTypeEmpty, unknown, manifest.MediaTypeDockerConfig} {
		rows = append(rows, row{"Docker's manifest type, the empty object under " + configType, docker, named(docker, descOf(configType, empty), rootfs), manifest.CacheConfigUnread, true})
	}
	for name, cache := range map[string]manifest.CacheConfig{"unread": manifest.CacheConfigUnread, "read": manifest.CacheConfigCache} {
		rows = append(rows, row{"Docker's manifest type under a cache config, " + name, docker, named(docker, descOf(manifest.MediaTypeBuildCacheConfig, other), rootfs), cache, true})
	}
	rows = append(rows,
		row{"Docker's manifest type under a model's config", docker, named(docker, descOf(manifest.MediaTypeDockerModelConfigV01, other), "application/vnd.docker.ai.gguf.v3"), manifest.CacheConfigUnread, true},
		row{"Docker's manifest type over a chart's config and layer", docker, named(docker, descOf(manifest.MediaTypeHelmConfig, other), manifest.MediaTypeHelmContent), manifest.CacheConfigUnread, false},
	)
	for _, tc := range rows {
		m := parsed(t, tc.body, tc.contentType)
		in := manifestInput(1, "app", m, nil, tc.cache, manifest.LayersUnread)
		if in.Image != tc.image || in.CacheConfigUnread != nil {
			t.Errorf("%s: an image %v, waits for %x; want %v and no wait", tc.name, in.Image, in.CacheConfigUnread, tc.image)
		}
		if kind := artifactKind(m.MediaType, in.ArtifactType, m.Config.MediaType, in.Image); (kind == "image") != tc.image {
			t.Errorf("%s: kind %q", tc.name, kind)
		}
	}
}

// TestR_OCI_053_BothFormsOfABuildCacheAreKindBuildCache: the image-manifest form is known by its config, the index form by its cache
// config entry, whose media type the row records as its artifact type (manifest.RowArtifactType), so that a list, which reads the row
// alone, names both "Build cache" (and the index's Docker spelling); none is an image to scan. Unit, milliseconds, the three fixtures.
func TestR_OCI_053_BothFormsOfABuildCacheAreKindBuildCache(t *testing.T) {
	for _, fx := range []struct{ file, contentType string }{{"manifest.json", ctImage}, {"index.json", ctIndex}, {"list.json", manifest.MediaTypeDockerList}} {
		m := parsed(t, cacheFixture(t, fx.file), fx.contentType)
		cache := manifest.ReadCacheConfig(cacheFixture(t, "cache-config.json"))
		if !manifest.BuildCache(m) || IsImage(m, cache, manifest.LayersUnread) {
			t.Errorf("%s: a build cache %v, an image %v", fx.file, manifest.BuildCache(m), IsImage(m, cache, manifest.LayersUnread))
		}
		in := manifestInput(1, "app", m, nil, cache, manifest.LayersUnread)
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
