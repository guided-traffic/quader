package oci

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/qname"
)

// portsOfTwin are data ports that hold the twin alone.
type portsOfTwin struct{ *twin }

func (p portsOfTwin) FormatData(formats.ID) any { return p.twin }

// TestR_UI_283_AManifestIsNamedByTheTagsTheCallerIsListed: the file of a manifest, whose name is its digest, is named by its tags, the
// newest first and at most three; the manifest of a platform by the newest tag of an index that lists it with the platform; one tagged
// itself by its own tags. A tag the caller is not listed names nothing, and a manifest whose every tag is kept has no words; so have one
// that only a commit's tag or an attachment tag names, two an index lists for one platform, a build's attestation, a layer, a tag, a file
// outside the layout and one of no tag. The caller is asked once for all, and a page without a manifest reads nothing. Unit, a dozen
// digests, under a millisecond.
func TestR_UI_283_AManifestIsNamedByTheTagsTheCallerIsListed(t *testing.T) {
	const name = "web/app"
	repo := qname.Repo{Project: "platform", Key: "images"}
	st := newMemStore()
	index := func(n byte, children ...rows.Reference) {
		st.putManifest(rows.Manifest{Name: name, Digest: digestN(n)}, children...)
	}
	child := func(n byte, platform string) rows.Reference {
		return rows.Reference{Target: digestN(n), Kind: rows.KindManifest, Platform: platform}
	}
	index(1)
	index(2, child(3, "linux/arm64"), child(4, "linux/amd64"), child(5, "linux/amd64"), child(6, rows.AttestationPlatform))
	index(7, child(3, "linux/arm64"), child(1, "linux/amd64"))
	index(8)
	index(9)
	for tag, n := range map[string]byte{
		"1.4.0": 1, "latest": 1, "1.4": 1, "1": 1, "sha-0a1b2c3": 1, "2.0.0-rc1": 2, "1.9.0": 7, "9fceb02d0ae598e95dc970b74767f19372d61af8": 8,
	} {
		st.putTag(name, tag, digestN(n))
	}
	st.putTag(name, "sha256-"+strings.TrimPrefix(digestText(digestN(1)), "sha256:")+".sig", digestN(9))

	file := func(p string) formats.FileRef { return formats.FileRef{Repo: repo, Path: p} }
	man := func(n byte) formats.FileRef { return file(ManifestPath(name, digestText(digestN(n)))) }
	others := []formats.FileRef{
		file(BlobPath(name, digestText(digestN(1)))), file(TagPath(name, "1.4.0")), file(name + "/" + dirManifests), file(name + "/_manifests/notes"),
		file("notes/" + digestText(digestN(1))),
	}
	page := others
	for n := byte(1); n < 11; n++ {
		page = append(page, man(n))
	}
	asked := 0
	// without is a caller who is listed every tag but those named.
	without := func(kept ...string) formats.Shown {
		return func(_ context.Context, of []formats.FileRef) ([]bool, error) {
			asked++
			out := make([]bool, len(of))
			for i, f := range of {
				tag, ok := strings.CutPrefix(f.Path, name+"/"+dirTags+"/")
				if !ok || f.Repo != repo {
					t.Errorf("the caller is asked for %v, want the tags' files", f)
				}
				out[i] = !slices.Contains(kept, tag)
			}
			return out, nil
		}
	}
	for _, tc := range []struct {
		name  string
		shown formats.Shown
		want  map[formats.FileRef]string
	}{
		{"every tag", nil, map[formats.FileRef]string{man(1): "1.4.0, 1.4, 1", man(2): "2.0.0-rc1", man(3): "2.0.0-rc1, linux/arm64", man(7): "1.9.0"}},
		{"a caller listed every tag", without(), map[formats.FileRef]string{man(1): "1.4.0, 1.4, 1", man(2): "2.0.0-rc1", man(3): "2.0.0-rc1, linux/arm64", man(7): "1.9.0"}},
		{"two of a manifest's tags kept", without("1.4.0", "1"), map[formats.FileRef]string{man(1): "1.4, latest", man(2): "2.0.0-rc1", man(3): "2.0.0-rc1, linux/arm64", man(7): "1.9.0"}},
		{"its own tags kept, an index's shown", without("1.4.0", "1.4", "1", "latest"), map[formats.FileRef]string{
			man(1): "1.9.0, linux/amd64", man(2): "2.0.0-rc1", man(3): "2.0.0-rc1, linux/arm64", man(7): "1.9.0",
		}},
		{"the newest index's tag kept", without("2.0.0-rc1"), map[formats.FileRef]string{man(1): "1.4.0, 1.4, 1", man(3): "1.9.0, linux/arm64", man(7): "1.9.0"}},
		{"every tag kept", without("1.4.0", "1.4", "1", "latest", "2.0.0-rc1", "1.9.0"), map[formats.FileRef]string{}},
	} {
		asked = 0
		got, err := New().FileNames(context.Background(), portsOfTwin{st}, page, tc.shown)
		if err != nil || !maps.Equal(got, tc.want) {
			t.Errorf("%s: names = %v, %v\nwant %v", tc.name, got, err, tc.want)
		}
		if tc.shown != nil && asked != 1 {
			t.Errorf("%s: the caller was asked %d times, want once", tc.name, asked)
		}
	}
	reads := st.calls["ManifestTags"]
	if got, err := New().FileNames(context.Background(), portsOfTwin{st}, others, without()); err != nil || len(got) != 0 || st.calls["ManifestTags"] != reads {
		t.Errorf("files without a manifest = %v, %v after %d reads", got, err, st.calls["ManifestTags"]-reads)
	}
}

// TestR_UI_283_ATagBehindOnesTheCallerIsNotListedNamesTheManifest: a manifest is named by a tag its caller is listed, its own or an index's,
// however many tags come before it that are kept from the caller or are commits. Unit, some sixty tags in memory, milliseconds.
func TestR_UI_283_ATagBehindOnesTheCallerIsNotListedNamesTheManifest(t *testing.T) {
	const name = "web/app"
	repo := qname.Repo{Project: "platform", Key: "images"}
	st := newMemStore()
	st.putManifest(rows.Manifest{Name: name, Digest: digestN(1)})
	st.putManifest(rows.Manifest{Name: name, Digest: digestN(2)}, rows.Reference{Target: digestN(3), Kind: rows.KindManifest, Platform: "linux/arm64"})
	st.putManifest(rows.Manifest{Name: name, Digest: digestN(4)})
	for i := range 20 {
		st.putTag(name, fmt.Sprintf("draft-%02d", i), digestN(1))
		st.putTag(name, fmt.Sprintf("draft-i%02d", i), digestN(2))
		st.putTag(name, fmt.Sprintf("a%039x", i), digestN(4))
	}
	st.putTag(name, "stable", digestN(1))
	st.putTag(name, "testing", digestN(2))
	st.putTag(name, "weekly", digestN(4))
	man := func(n byte) formats.FileRef {
		return formats.FileRef{Repo: repo, Path: ManifestPath(name, digestText(digestN(n)))}
	}
	got, err := New().FileNames(t.Context(), portsOfTwin{st}, []formats.FileRef{man(1), man(2), man(3), man(4)}, func(_ context.Context, of []formats.FileRef) ([]bool, error) {
		out := make([]bool, len(of))
		for i, f := range of {
			out[i] = !strings.Contains(f.Path, "/draft-")
		}
		return out, nil
	})
	want := map[formats.FileRef]string{man(1): "stable", man(2): "testing", man(3): "testing, linux/arm64", man(4): "weekly"}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("names = %v, %v, want %v", got, err, want)
	}
	if n := st.calls["ManifestTags"]; n != 2 {
		t.Errorf("%d reads, want two", n)
	}
}
