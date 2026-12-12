package oci

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// cacheFixture reads a file of BuildKit's cache forms (manifest/testdata/buildcache, a few hundred bytes each).
func cacheFixture(t *testing.T, file string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("manifest", "testdata", "buildcache", file))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// cacheBlobs are the paths of the cache index's entries under name: the two layers and the cache config.
func cacheBlobs(t *testing.T, name string) []string {
	t.Helper()
	out := []string{}
	for _, f := range []string{"layer-1.tar.gz", "layer-2.tar.gz", "cache-config.json"} {
		out = append(out, BlobPath(name, sha(cacheFixture(t, f))))
	}
	sort.Strings(out)
	return out
}

// TestR_OCI_053_TheMirrorAndTheProbeReadACacheIndexsEntriesAsBlobs: a mirror plan and a probe of the tag of a cache index (the OCI index
// and the Docker list form) name its entries as blobs, whatever the repository's platforms, and read none of them as a manifest
// (Q-OCI-310).
func TestR_OCI_053_TheMirrorAndTheProbeReadACacheIndexsEntriesAsBlobs(t *testing.T) {
	for _, file := range []string{"index.json", "list.json"} {
		doc := cacheFixture(t, file)
		t.Run(file+": the mirror plan", func(t *testing.T) {
			f := newFake(t, "https://registry.example.com/", `{"mirror":{"tags":["buildcache"]},"platforms":["linux/amd64"]}`)
			f.get = func(*url.URL) *discover.Response { return tagsAnswer("buildcache") }
			f.docs[TagPath("app", "buildcache")] = doc
			plan, err := adapter().MirrorPlan(context.Background(), f, "app")
			if err != nil {
				t.Fatal(err)
			}
			got := pathsOf(plan.Items)
			sort.Strings(got)
			if want := cacheBlobs(t, "app"); !reflect.DeepEqual(got, want) {
				t.Errorf("items %v, want %v", got, want)
			}
			for _, a := range f.asked {
				if strings.HasPrefix(a, "artifact ") {
					t.Errorf("an entry was read as a manifest: %s", a)
				}
			}
		})
		t.Run(file+": the probe's content", func(t *testing.T) {
			u := newFake(t, "https://registry.example.com/", `{"platforms":["linux/amd64"]}`)
			u.artifacts[ManifestPath("app", sha(doc))] = doc
			items, err := adapter().ProbeContent(context.Background(), u, formats.Probe{
				Name: "app", Version: "buildcache",
				Files: []formats.Path{{Path: ManifestPath("app", sha(doc))}},
			})
			if err != nil {
				t.Fatal(err)
			}
			got := pathsOf(items)[1:]
			sort.Strings(got)
			if want := cacheBlobs(t, "app"); !reflect.DeepEqual(got, want) {
				t.Errorf("content %v, want the index and %v", pathsOf(items), want)
			}
			if len(u.asked) != 1 {
				t.Errorf("reads %v, want the index's alone", u.asked)
			}
		})
	}
	t.Run("the probe of a pull by tag", func(t *testing.T) {
		doc := cacheFixture(t, "index.json")
		fx, mem := remoteFixture(t, map[string][]byte{TagPath("app", "buildcache"): doc}, nil, nil)
		fx.wantStatus(fx.get("app/manifests/buildcache"), http.StatusOK, "")
		got := mem.ProbesSeen()
		if len(got) != 1 {
			t.Fatalf("%d probes", len(got))
		}
		paths := probePathsOf(got[0])
		sort.Strings(paths)
		want := append(cacheBlobs(t, "app"), ManifestPath("app", sha(doc)))
		sort.Strings(want)
		if !reflect.DeepEqual(paths, want) {
			t.Errorf("files %v, want %v", paths, want)
		}
	})
}

// TestR_OCI_056_AMirrorPlanAndAProbeHoldADistributableLayerWithURLsAndFetchNoURL: a layer of a distributable type with urls is planned and
// probed as every layer; a layer of a foreign type is neither; no request goes to a URL a descriptor names (Q-OCI-315).
func TestR_OCI_056_AMirrorPlanAndAProbeHoldADistributableLayerWithURLsAndFetchNoURL(t *testing.T) {
	doc := fmt.Appendf(nil, `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json",`+
		`"config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":10},"layers":[`+
		`{"mediaType":"application/vnd.oci.image.layer.v1.tar+gzip","digest":%q,"size":20,"urls":["https://layers.example.net/l"]},`+
		`{"mediaType":"application/vnd.docker.image.rootfs.foreign.diff.tar.gzip","digest":%q,"size":30,"urls":["https://layers.example.net/f"]}]}`,
		digestOfString("c"), digestOfString("l"), digestOfString("f"))
	want := []string{BlobPath("app", digestOfString("c")), BlobPath("app", digestOfString("l"))}

	f := newFake(t, "https://registry.example.com/", `{"mirror":{"tags":["1"]}}`)
	f.get = func(*url.URL) *discover.Response { return tagsAnswer("1") }
	f.docs[TagPath("app", "1")] = doc
	plan, err := adapter().MirrorPlan(context.Background(), f, "app")
	if err != nil {
		t.Fatal(err)
	}
	if got := pathsOf(plan.Items); !reflect.DeepEqual(got, want) {
		t.Errorf("planned %v, want %v", got, want)
	}
	u := newFake(t, "https://registry.example.com/", `{}`)
	u.artifacts[ManifestPath("app", sha(doc))] = doc
	items, err := adapter().ProbeContent(context.Background(), u, formats.Probe{
		Name: "app", Version: "1",
		Files: []formats.Path{{Path: ManifestPath("app", sha(doc))}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := pathsOf(items)[1:]; !reflect.DeepEqual(got, want) {
		t.Errorf("probed %v, want %v", got, want)
	}
	for _, r := range append(append(f.gets, f.asked...), u.asked...) {
		if strings.Contains(r, "layers.example.net") || strings.HasSuffix(r, "/l") || strings.HasSuffix(r, "/f") {
			t.Errorf("a URL of a descriptor was asked for: %s", r)
		}
	}
	if len(f.gets) != 1 {
		t.Errorf("upstream requests %v, want the tags list alone", f.gets)
	}
}
