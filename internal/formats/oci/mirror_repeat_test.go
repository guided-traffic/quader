package oci

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// repeatedIndex is an index of three entries of one child index, which lists one image three times: without a seen-set a walk reads
// the child index three times and the image nine.
func repeatedIndex() (outer, inner, img []byte, outerD, innerD, imgD string) {
	img, imgD = imageManifest("repeat", "base")
	entry := indexEntry{digest: imgD, platform: "linux/amd64"}
	inner = imageIndex(entry, entry, entry)
	innerD = digestOfString(string(inner))
	outerEntry := indexEntry{digest: innerD, platform: "linux/amd64"}
	outer = imageIndex(outerEntry, outerEntry, outerEntry)
	return outer, inner, img, digestOfString(string(outer)), innerD, imgD
}

// readsOnce fails for every path the fake upstream was asked for other than once.
func readsOnce(t *testing.T, f *fakeUpstream, paths ...string) {
	t.Helper()
	reads := map[string]int{}
	for _, a := range f.asked {
		if p, ok := strings.CutPrefix(a, "artifact "); ok {
			reads[p]++
		}
	}
	for _, p := range paths {
		if reads[p] != 1 {
			t.Errorf("%s was read %d times, want once", p, reads[p])
		}
	}
}

// A walk of an index keeps a seen-set: an index that lists one child several times, and a child index that lists one image several
// times, are read once each when a mirror plans the tag. Without it the reads grow with the product of the entries per level: an
// upstream whose tag names an index of 1,000 entries of one child index of 1,000 entries of one image would make a pass read that image
// a million times through the cache, within maxIndexChildren and maxIndexDepth.
func TestAMirrorPlanReadsAChildThatAnIndexListsSeveralTimesOnce(t *testing.T) {
	outer, inner, img, _, innerD, imgD := repeatedIndex()
	f := newFake(t, "https://registry.example.com/", `{"mirror":{"tags":["1.0"]}}`)
	f.get = func(*url.URL) *discover.Response { return tagsAnswer("1.0") }
	f.docs[TagPath("acme/r", "1.0")] = outer
	f.artifacts[ManifestPath("acme/r", innerD)] = inner
	f.artifacts[ManifestPath("acme/r", imgD)] = img

	plan, err := adapter().MirrorPlan(context.Background(), f, "acme/r")
	if err != nil {
		t.Fatal(err)
	}
	readsOnce(t, f, ManifestPath("acme/r", innerD), ManifestPath("acme/r", imgD))
	// What the plan lists is unchanged: the child index, the image, its config and its layer, once each.
	if len(plan.Items) != 4 {
		t.Errorf("plan lists %d items, want 4: %+v", len(plan.Items), plan.Items)
	}
}

// The content of a probe walks the same shape once per distinct manifest: it iterates its own item list, which lists a path once.
func TestAProbesContentReadsAChildThatAnIndexListsSeveralTimesOnce(t *testing.T) {
	outer, inner, img, outerD, innerD, imgD := repeatedIndex()
	f := newFake(t, "https://registry.example.com/", `{}`)
	f.artifacts[ManifestPath("acme/r", outerD)] = outer
	f.artifacts[ManifestPath("acme/r", innerD)] = inner
	f.artifacts[ManifestPath("acme/r", imgD)] = img

	p := formats.Probe{Name: "acme/r", Version: "1.0", Files: []formats.Path{{Path: ManifestPath("acme/r", outerD)}}}
	if _, err := adapter().ProbeContent(context.Background(), f, p); err != nil {
		t.Fatal(err)
	}
	readsOnce(t, f, ManifestPath("acme/r", outerD), ManifestPath("acme/r", innerD), ManifestPath("acme/r", imgD))
}

// The link step of a push through a virtual repository walks a manifest's References, which name a repeated child once: the walk
// links each child once, and stops at a child the target already holds.
func TestAManifestsReferencesNameARepeatedChildOnce(t *testing.T) {
	_, inner, _, _, _, imgD := repeatedIndex()
	m, err := manifest.Parse(inner, manifest.MediaTypeImageIndex, untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if refs := m.References(); len(refs) != 1 || refs[0].Digest != imgD {
		t.Fatalf("references = %+v, want the image once", refs)
	}
}
