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

// TestR_OCI_056_AMirrorPlanAndAProbeLeaveAForeignImageOutAndFetchNoURL: a layer of a distributable type with urls is planned and probed
// as every layer (Q-OCI-315); a tag whose image has a foreign layer is skipped with the refusal as its reason, and an index's platform
// that has one is left out with its blobs while the index and its other platform stay (Q-OCI-345); the probe names nothing below a
// foreign image; no request goes to a URL a descriptor names.
func TestR_OCI_056_AMirrorPlanAndAProbeLeaveAForeignImageOutAndFetchNoURL(t *testing.T) {
	image := func(seed, layerType string) []byte {
		return fmt.Appendf(nil, `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json",`+
			`"config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":10},"layers":[`+
			`{"mediaType":%q,"digest":%q,"size":20,"urls":["https://layers.example.net/%s"]}]}`,
			digestOfString("c"+seed), layerType, digestOfString("l"+seed), seed)
	}
	plain := image("1", "application/vnd.oci.image.layer.v1.tar+gzip")
	foreign := image("2", "application/vnd.docker.image.rootfs.foreign.diff.tar.gzip")
	foreignChild := image("3", "application/vnd.oci.image.layer.nondistributable.v1.tar+gzip")
	refusedChild := image("4", "application/vnd.oci.image.layer.nondistributable.v1.tar")
	index := imageIndex(
		indexEntry{digest: sha(plain), platform: "linux/amd64"},
		indexEntry{digest: sha(foreignChild), platform: "linux/arm64"},
		indexEntry{digest: sha(refusedChild), platform: "linux/arm/v7"},
	)

	f := newFake(t, "https://registry.example.com/", `{"mirror":{"tags":["1","2","3"],"platforms":[]}}`)
	f.get = func(*url.URL) *discover.Response { return tagsAnswer("1", "2", "3") }
	f.docs[TagPath("app", "1")] = plain
	f.docs[TagPath("app", "2")] = foreign
	f.docs[TagPath("app", "3")] = index
	f.artifacts[ManifestPath("app", sha(plain))] = plain
	f.artifacts[ManifestPath("app", sha(foreignChild))] = foreignChild
	// The engine's fill of a manifest by digest runs the parser before it stores (InspectFill) and answers its refusal.
	f.refused = map[string]bool{ManifestPath("app", sha(refusedChild)): true}
	plan, err := adapter().MirrorPlan(context.Background(), f, "app")
	if err != nil {
		t.Fatal(err)
	}
	// The tag 1, and the tag 3 with its platform: an item is listed once per tag.
	want := []string{
		BlobPath("app", digestOfString("c1")), BlobPath("app", digestOfString("l1")),
		BlobPath("app", digestOfString("c1")), BlobPath("app", digestOfString("l1")), ManifestPath("app", sha(plain)),
	}
	sort.Strings(want)
	got := pathsOf(plan.Items)
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("planned %v, want the image with urls and the index's platform without a foreign layer: %v", got, want)
	}
	if len(plan.Skipped) != 1 || plan.Skipped[0].Version != "2" || plan.Skipped[0].Why != discover.SkipForeignLayer || !strings.Contains(plan.Skipped[0].Reason, digestOfString("l2")) {
		t.Errorf("skipped %+v, want the tag 2 with the refusal that names its foreign layer", plan.Skipped)
	}

	u := newFake(t, "https://registry.example.com/", `{}`)
	u.artifacts[ManifestPath("app", sha(plain))] = plain
	u.artifacts[ManifestPath("app", sha(foreign))] = foreign
	for doc, want := range map[string][]string{
		string(plain):   {BlobPath("app", digestOfString("c1")), BlobPath("app", digestOfString("l1"))},
		string(foreign): {},
	} {
		items, err := adapter().ProbeContent(context.Background(), u, formats.Probe{
			Name: "app", Version: "1",
			Files: []formats.Path{{Path: ManifestPath("app", sha([]byte(doc)))}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := pathsOf(items)[1:]; !reflect.DeepEqual(got, want) {
			t.Errorf("probed %v, want %v", got, want)
		}
	}
	for _, r := range append(append(f.gets, f.asked...), u.asked...) {
		if strings.Contains(r, "layers.example.net") {
			t.Errorf("a URL of a descriptor was asked for: %s", r)
		}
	}
	if len(f.gets) != 1 {
		t.Errorf("upstream requests %v, want the tags list alone", f.gets)
	}
}
