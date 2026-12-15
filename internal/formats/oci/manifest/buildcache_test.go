package manifest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// buildCacheFixture parses one of the fixtures of BuildKit's two cache forms (testdata/buildcache, a few hundred bytes each).
func buildCacheFixture(t *testing.T, file, contentType string) *Manifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "buildcache", file))
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(data, contentType, limits())
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return m
}

// fixtureSize is the length of a fixture file: the size its descriptor must declare.
func fixtureSize(t *testing.T, file string) int64 {
	t.Helper()
	fi, err := os.Stat(filepath.Join("testdata", "buildcache", file))
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}

// TestR_OCI_053_ABuildCacheNamesItsLayersAndConfigAsBlobs: both forms of BuildKit's cache name the cache config and the layers as
// blobs the repository must hold, without a platform; the index form (OCI index and Docker list) the same as the image-manifest form
// (Q-OCI-310). The content size of either form is the sum of its blobs.
func TestR_OCI_053_ABuildCacheNamesItsLayersAndConfigAsBlobs(t *testing.T) {
	want := fixtureSize(t, "layer-1.tar.gz") + fixtureSize(t, "layer-2.tar.gz") + fixtureSize(t, "cache-config.json")
	for _, tc := range []struct{ file, contentType string }{
		{"index.json", MediaTypeImageIndex},
		{"list.json", MediaTypeDockerList},
		{"manifest.json", MediaTypeImageManifest},
	} {
		t.Run(tc.file, func(t *testing.T) {
			m := buildCacheFixture(t, tc.file, tc.contentType)
			refs := m.References()
			if len(refs) != 3 {
				t.Fatalf("references %+v, want the two layers and the cache config", refs)
			}
			for _, r := range refs {
				if r.Kind != KindBlob || r.Platform != "" {
					t.Errorf("reference %+v: want a blob without a platform", r)
				}
			}
			if got := m.ContentSize(); got != want {
				t.Errorf("content size %d, want %d", got, want)
			}
		})
	}
}

// TestR_OCI_053_AnIndexEntryIsWhatItsMediaTypeSays: in one index, an entry of a manifest type is a child manifest with its platform and an
// entry of any other type a blob, whose platform, when it names one, is dropped; only the blob entries count in the index's own content
// size.
func TestR_OCI_053_AnIndexEntryIsWhatItsMediaTypeSays(t *testing.T) {
	doc := fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"manifests":[`+
		`{"mediaType":%q,"digest":%q,"size":500,"platform":{"os":"linux","architecture":"amd64"}},`+
		`{"mediaType":%q,"digest":%q,"size":600},`+
		`{"mediaType":"application/vnd.buildkit.cacheconfig.v0","digest":%q,"size":70,"platform":{"os":"linux","architecture":"arm64"}},`+
		`{"mediaType":"application/vnd.oci.image.layer.v1.tar+gzip","digest":%q,"size":30}]}`,
		MediaTypeImageIndex, MediaTypeImageManifest, dg("child"), MediaTypeImageIndex, dg("inner"), dg("cfg"), dg("layer"))
	m, err := Parse([]byte(doc), MediaTypeImageIndex, limits())
	if err != nil {
		t.Fatal(err)
	}
	want := []Reference{
		{Digest: dg("child"), Kind: KindManifest, Platform: "linux/amd64", Size: 500},
		{Digest: dg("inner"), Kind: KindManifest, Size: 600},
		{Digest: dg("cfg"), Kind: KindBlob, Size: 70},
		{Digest: dg("layer"), Kind: KindBlob, Size: 30},
	}
	refs := m.References()
	if fmt.Sprint(refs) != fmt.Sprint(want) {
		t.Errorf("references\n %+v\nwant\n %+v", refs, want)
	}
	if m.ContentSize() != 100 {
		t.Errorf("content size %d, want the blob entries' 100", m.ContentSize())
	}
	for _, mt := range []string{MediaTypeImageManifest, MediaTypeImageIndex, MediaTypeDockerManifest, MediaTypeDockerList} {
		if !IsManifestType(mt) {
			t.Errorf("%s is a manifest type", mt)
		}
	}
	if IsManifestType("application/vnd.oci.artifact.manifest.v1+json") {
		t.Error("the withdrawn artifact manifest is no type the registry accepts")
	}
}
