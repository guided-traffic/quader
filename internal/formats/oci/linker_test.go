package oci

import (
	"context"
	"net/http"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// The journal names one file per push (Q-OCI-358): the tag of a push by tag, the manifest of a push by digest, never a blob and never what
// a commit's lead names; a tag points at its manifest; and a tag's or an index's files are everything below it, each once, children and
// layers included, without the subject of a referrer. Unit, microseconds, no bytes.
func TestR_OCI_033_ATagNamesEveryFileOfItsImage(t *testing.T) {
	f := New()
	for _, c := range []struct {
		path string
		lead bool
		want bool
	}{
		{TagPath("team/app", "1"), true, true},
		{mpath(1), true, true},
		{mpath(1), false, false},
		{BlobPath("app", digestText(digestN(20))), true, false},
		{"app/other", true, false},
	} {
		if got := f.JournalsStored(c.path, c.lead); got != c.want {
			t.Errorf("JournalsStored(%s, lead %t) = %t", c.path, c.lead, got)
		}
	}
	file := func(path string, d [32]byte) formats.NamedFile {
		return formats.NamedFile{Path: path, SHA256: strings.TrimPrefix(digestText(d), "sha256:")}
	}
	if to, ok := f.PointsAt(file(TagPath("app", "latest"), digestN(1))); !ok || to != (formats.PointedFile{NamedFile: file(mpath(1), digestN(1))}) {
		t.Errorf("a tag points at %+v, %t", to, ok)
	}
	if to, ok := f.PointsAt(file(mpath(1), digestN(1))); ok {
		t.Errorf("a manifest points at %+v", to)
	}
	for name, c := range map[string]struct {
		from formats.NamedFile
		want []string
	}{
		"a tag on an index": {file(TagPath("app", "latest"), digestN(1)), []string{
			mpath(1), mpath(2), mpath(3), mpath(4), mpath(6),
			BlobPath("app", digestText(digestN(20))), BlobPath("app", digestText(digestN(30))), BlobPath("app", digestText(digestN(40))), BlobPath("app", digestText(digestN(60))),
		}},
		"a referrer, without its subject": {file(mpath(7), digestN(7)), nil},
		"a blob":                          {file(BlobPath("app", digestText(digestN(20))), digestN(20)), nil},
	} {
		got, err := f.NamedBy(context.Background(), nil, graph(), formats.RepoRef{ID: 0}, []formats.NamedFile{c.from})
		if err != nil {
			t.Fatal(err)
		}
		var paths []string
		for _, x := range got {
			paths = append(paths, x.Path)
		}
		sort.Strings(paths)
		sort.Strings(c.want)
		if !slices.Equal(paths, c.want) {
			t.Errorf("%s names\n%q\nwant\n%q", name, paths, c.want)
		}
	}
}

// What a backup's replay removes is refused by nothing and takes only what the restored database holds above it (Q-OCI-359): a blob the
// manifests that name it, a manifest the indexes that list it, its tags and the layers no live manifest names any more (Q-OCI-278); never its
// children or its referrers, which the journal names when the source removed them. Unit, microseconds, no bytes.
func TestR_OCI_033_AReplayedRemovalTakesWhatNamesTheFileAndTheLayersItLeavesUnnamed(t *testing.T) {
	for name, c := range map[string]struct {
		remove string
		want   []string
	}{
		"an index":                 {mpath(1), []string{TagPath("app", "latest"), TagPath("app", "v1")}},
		"a child two indexes list": {mpath(4), []string{mpath(1), mpath(5), BlobPath("app", digestText(digestN(40)))}},
		"a tagged manifest whose layer a second one names": {mpath(6), []string{mpath(1), TagPath("app", "linux")}},
		"a blob a platform's manifest names":               {BlobPath("app", digestText(digestN(20))), []string{mpath(2)}},
		"a blob nothing names":                             {BlobPath("app", digestText(digestN(99))), nil},
	} {
		st := graph()
		st.putManifest(rows.Manifest{Name: "app", Digest: digestN(8)}, rows.Reference{Target: digestN(60), Kind: rows.KindBlob})
		h := listHost(t, st)
		var got []string
		err := h.Write(context.Background(), nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return New().OnItemsRemoved(context.Background(), tx, formats.ItemsEvent{
				Repo: h.Ref(), Items: []formats.RemovedItem{{Item: formats.ItemRef{Repo: h.Ref(), Path: c.remove}}}, Reason: "trash", Replay: true,
				Packages: w, Data: st, Cascade: func(_ context.Context, p ...string) error { got = append(got, p...); return nil },
			})
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		sort.Strings(got)
		sort.Strings(c.want)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s takes\n%q\nwant\n%q", name, got, c.want)
		}
	}
}

// A replayed tag gets its version again and points where the source pointed it, and nothing else happens (Q-OCI-358): the push claimed and
// published when it ran. A tag whose manifest is not stored is refused. Unit, milliseconds, an image of a few bytes.
func TestR_OCI_033_AReplayedTagGetsItsVersionAndPublishesNothing(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	m := imageManifestBytes(fx.blob("app", []byte("{}")))
	fx.wantStatus(fx.put("app/manifests/"+sha(m), m, ctImage), http.StatusCreated, "")
	published := len(fx.twin.published)
	d := hexOf(sha(m))
	replay := func(name, tag string, digest [32]byte) error {
		item := fx.h.PutItem(TagPath(name, tag), ctImage, m)
		return fx.h.Write(t.Context(), nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return fx.f.OnCommit(t.Context(), tx, formats.CommitEvent{
				Origin: formats.OriginUpload, Repo: fx.h.Ref(), Item: item, Path: formats.Path{Path: TagPath(name, tag)}, Digests: formats.Digests{SHA256: digest[:]},
				Replay: true, Packages: w, Data: fx.twin,
			})
		})
	}
	for range 2 { // the second replay finds the version
		if err := replay("app", "1", d); err != nil {
			t.Fatal(err)
		}
	}
	vs, _, _ := fx.h.Packages().Versions(t.Context(), fx.h.Ref(), "app")
	if len(vs) != 1 || vs[0].Version != "1" || len(fx.twin.published) != published {
		t.Errorf("versions %+v, %d published, want the version 1 and nothing published", vs, len(fx.twin.published)-published)
	}
	if err := replay("app", "2", digestN(9)); err == nil {
		t.Error("a tag on a manifest that is not stored was linked")
	}
}
