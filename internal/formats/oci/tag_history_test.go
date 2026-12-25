package oci

import (
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// TestR_OCI_058_AMovedTagRecordsTheImageItNamed: the push that moves a tag records the manifest the tag named, once, with the pusher; a
// push of the digest the tag names records nothing; a tag that returns to a digest and leaves it again renews that digest's record
// instead of adding one; an attachment tag records none; and the removal of a tag records the manifest it named. The in-memory host and
// the twin of the data port, manifests of bytes; milliseconds.
func TestR_OCI_058_AMovedTagRecordsTheImageItNamed(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{Subject: authz.Subject{ID: "0b0e4d4e-6a5b-4a43-9a43-7a1d2d9a7e01", Name: "pusher"}})
	records := func() map[historyKey]rows.TagReplaced {
		fx.twin.mu.Lock()
		defer fx.twin.mu.Unlock()
		out := map[historyKey]rows.TagReplaced{}
		for k, v := range fx.twin.history {
			out[k] = v
		}
		return out
	}
	digest := func(d string) [32]byte {
		x, ok := digestFromText(d)
		if !ok {
			t.Fatalf("no digest: %s", d)
		}
		return x
	}

	_, a := fx.image("app", "1", "first build")
	if n := len(records()); n != 0 {
		t.Fatalf("a new tag recorded %d earlier images", n)
	}
	mb, b := fx.image("app", "1", "second build")
	got := records()
	if r, ok := got[historyKey{"app", "1", digest(a)}]; len(got) != 1 || !ok || r.Actor != "0b0e4d4e-6a5b-4a43-9a43-7a1d2d9a7e01" {
		t.Fatalf("after the move: %+v, want the first build replaced by the pusher", got)
	}
	fx.wantStatus(fx.put("app/manifests/1", mb, ctImage), http.StatusCreated, "")
	if n := len(records()); n != 1 {
		t.Fatalf("a push of the digest the tag names recorded: %d records", n)
	}

	// Back to the first build and forth again: the first build's record is renewed, the second build's is new.
	fx.image("app", "1", "first build")
	fx.image("app", "1", "second build")
	if got := records(); len(got) != 2 || got[historyKey{"app", "1", digest(b)}].Tag != "1" {
		t.Fatalf("after the return: %+v, want one record per digest", got)
	}

	// An attachment tag is no tag a person sets back: its moves record nothing.
	sig := "sha256-" + b[len("sha256:"):] + ".sig"
	fx.image("app", sig, "signature one")
	fx.image("app", sig, "signature two")
	if n := len(records()); n != 2 {
		t.Fatalf("an attachment tag's move recorded: %d records", n)
	}

	// The removal of a tag records the manifest it named.
	fx.image("app", "2", "third build")
	fx.wantStatus(fx.request(http.MethodDelete, "app/manifests/2", nil, ""), http.StatusAccepted, "")
	if got := records(); len(got) != 3 {
		t.Fatalf("after the removal of the tag 2: %+v", got)
	}
}

// TestR_OCI_058_AVersionPageListsTheTagsEarlierImages: the version page's data carry the earlier images the port read, newest first, with
// the pusher's name, the image's size, its platforms and the day the retention keeps it until; an image a tag still names carries no
// day, a replacement without a principal no name, and a tag never moved carries neither member. The list of a caller who is not told who
// uploaded names no pusher (signatures.md Q-SIG-2240). Microseconds.
func TestR_OCI_058_AVersionPageListsTheTagsEarlierImages(t *testing.T) {
	tw := newTwin()
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	until := at.Add(90 * 24 * time.Hour)
	tw.earlier = map[int64]rows.EarlierImages{7: {Total: 150, Images: []rows.EarlierImage{
		{Digest: digestN(1), ReplacedAt: at, ReplacedBy: "pusher", Size: rows.TagSize{ContentSize: 2048}, Platforms: []string{"linux/amd64"}, KeptUntil: &until},
		{Digest: digestN(2), ReplacedAt: at.Add(-time.Hour), Size: rows.TagSize{Children: 2}},
	}}}
	out := map[formats.VersionID]formats.ViewData{7: {Metadata: map[string]any{}}, 8: {Metadata: map[string]any{}}}
	if err := earlierImages(t.Context(), tw, []int64{7, 8}, out); err != nil {
		t.Fatal(err)
	}
	md := out[7].Metadata
	list, _ := md["earlier"].([]map[string]any)
	if len(list) != 2 || md["earlierCount"] != 150 {
		t.Fatalf("earlier %v, count %v", md["earlier"], md["earlierCount"])
	}
	if e := list[0]; e["replacedAt"] != "2026-12-01T10:00:00Z" || e["replacedBy"] != "pusher" || e["digest"] != digestText(digestN(1)) ||
		e["size"] != int64(2048) || !slices.Equal(e["platforms"].([]string), []string{"linux/amd64"}) || e["keptUntil"] != "2027-03-01T10:00:00Z" {
		t.Errorf("the newest earlier image: %v", e)
	}
	for _, k := range []string{"replacedBy", "size", "keptUntil"} {
		if _, ok := list[1][k]; ok {
			t.Errorf("the second earlier image carries %s: %v", k, list[1])
		}
	}
	if _, ok := out[8].Metadata["earlier"]; ok {
		t.Error("a tag never moved lists earlier images")
	}
	// A caller who is not told who uploaded reads the same images without the pusher of the one that replaced each.
	outside, _ := out[7].OutsideMetadata["earlier"].([]map[string]any)
	if len(outside) != 2 {
		t.Fatalf("the list for an outside caller: %v", out[7].OutsideMetadata)
	}
	for i, e := range outside {
		want := maps.Clone(list[i])
		delete(want, "replacedBy")
		if !reflect.DeepEqual(e, want) {
			t.Errorf("earlier image %d for an outside caller: %v, want %v", i, e, want)
		}
	}
}

// TestR_OCI_058_TheGuideNamesHowToSetATagBack: the part "Set a tag back" of a local repository gives ORAS its `oras tag` and the Docker
// CLI its `docker buildx imagetools create`, each by the digest the earlier images list, and Helm, whose charts are no images, neither.
// Milliseconds.
func TestR_OCI_058_TheGuideNamesHowToSetATagBack(t *testing.T) {
	for client, want := range map[string]string{
		ClientORAS:   "oras tag <name>@<digest> <tag>",
		ClientDocker: "docker buildx imagetools create --tag <name>:<tag> <name>@<digest>",
		ClientHelm:   "",
	} {
		var got string
		for _, s := range New().Guide() {
			if s.ID != "oci.set-back" || !s.AppliesTo(formats.Local, client) {
				continue
			}
			out, err := formats.ExecuteGuide(s, formats.GuideData{SetupData: setupData(true), Class: formats.Local, Client: client})
			if err != nil {
				t.Fatalf("%s: %v", client, err)
			}
			got = out
		}
		if want == "" {
			if got != "" {
				t.Errorf("%s: the guide sets a tag back for a client of charts", client)
			}
			continue
		}
		if !strings.Contains(got, want) || !strings.Contains(got, "Earlier images of this tag") {
			t.Errorf("%s: the part says %q, want %q and the block's name", client, got, want)
		}
	}
}
