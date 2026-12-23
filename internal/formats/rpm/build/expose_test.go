package build_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_RPM_029_AnEndpointsGenerationListsWhatItExposes: Expose cuts a published generation of three packages to the ones the view keeps
// (R-RPM-029, Q-RPM-93): its primary, filelists and other name the kept packages, every element as published, and none of the hidden
// one; ExposedRepoMD names the three files by digest, size and the revision given, and no attached document; the same generation and
// view give the same files, and a view that keeps nothing gives three files of no package. Microseconds; three packages of a few hundred
// bytes.
func TestR_RPM_029_AnEndpointsGenerationListsWhatItExposes(t *testing.T) {
	published, err := build.Render(exposeFrames(t,
		rpmtest.Spec{Name: "quader-hello", Version: "1.0", Release: "1"},
		rpmtest.Spec{Name: "quader-hello", Version: "2.0", Release: "1"},
		rpmtest.Spec{Name: "quader-tool", Version: "0.5", Release: "3", Epoch: 2, HasEpoch: true},
	), []build.Attached{{Name: repodata.NameComps, Body: []byte(`<comps><group><id>quader-hello</id></group></comps>`)}}, time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	below2 := func(p repodata.PackageRow) bool {
		return p.Name != "quader-hello" || rpmver.CompareEVR(p.EVR, rpmver.EVR{Version: "2.0"}) < 0
	}
	files, err := build.Expose(sourceOf(t, published), below2)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Fatalf("the endpoint's generation has %d files, want primary, filelists and other alone", len(files))
	}
	for i, k := range []repodata.Kind{repodata.Primary, repodata.Filelists, repodata.Other} {
		f := files[i]
		if !strings.HasSuffix(f.Path, "-"+k.Type()+".xml.zst") || f.Media != build.MediaZstd {
			t.Fatalf("file %d is %s (%s)", i, f.Path, f.Media)
		}
		text := unzstd(t, f.Body)
		if !strings.Contains(text, `packages="2"`) || !strings.Contains(text, `ver="1.0"`) || !strings.Contains(text, `epoch="2" ver="0.5"`) {
			t.Errorf("the %s lists other than quader-hello 1.0 and quader-tool: %s", k.Type(), text)
		}
		if strings.Contains(text, `ver="2.0"`) {
			t.Errorf("the %s lists the hidden quader-hello 2.0", k.Type())
		}
	}
	at := time.Unix(1_700_000_100, 0)
	md, err := build.ExposedRepoMD(files, nil, at)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(md), "<revision>1700000100</revision>") || strings.Contains(string(md), "group") || strings.Count(string(md), "<data ") != 3 {
		t.Fatalf("repomd.xml = %s", md)
	}
	read, err := repodata.ReadRepoMD(md, untrusted.Limits{})
	if err != nil {
		t.Fatalf("the endpoint's repomd.xml does not read: %v", err)
	}
	for i, k := range []repodata.Kind{repodata.Primary, repodata.Filelists, repodata.Other} {
		d, ok := read.Find(k.Type())
		sum := sha256.Sum256(files[i].Body)
		if !ok || d.Location != files[i].Path || d.Checksum != hex.EncodeToString(sum[:]) || d.Size != int64(len(files[i].Body)) || d.Timestamp != at.Unix() {
			t.Errorf("repomd.xml names %s as %+v", k.Type(), d)
		}
	}
	again, err := build.Expose(sourceOf(t, published), below2)
	if err != nil {
		t.Fatal(err)
	}
	for i := range files {
		if again[i].Path != files[i].Path || !bytes.Equal(again[i].Body, files[i].Body) {
			t.Fatalf("the same generation and view name other files: %s and %s", files[i].Path, again[i].Path)
		}
	}
	none, err := build.Expose(sourceOf(t, published), func(repodata.PackageRow) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	if text := unzstd(t, none[0].Body); !strings.Contains(text, `packages="0"`) || strings.Contains(text, "<package") {
		t.Fatalf("a view that keeps nothing: %s", text)
	}
}

// exposeFrames renders the stored frames of packages of the specs, noarch, under their file names.
func exposeFrames(t *testing.T, specs ...rpmtest.Spec) []build.Frames {
	t.Helper()
	var out []build.Frames
	for _, s := range specs {
		s.Arch, s.Summary = "noarch", "s"
		data := rpmtest.Build(s)
		p, err := rpmfile.Read(t.Context(), bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		href := s.Name + "-" + s.Version + "-" + s.Release + ".noarch.rpm"
		e, err := repodata.Render(p, repodata.Facts{PkgID: hex.EncodeToString(sum[:]), Size: int64(len(data)), FileTime: 1, Href: href})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, e.Compress())
	}
	return out
}

// sourceOf opens the metadata files of a generation by the locations its repomd.xml names, as the serving side opens the stored ones.
func sourceOf(t *testing.T, g build.Generation) build.Source {
	t.Helper()
	md, err := repodata.ReadRepoMD(g.RepoMD, untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return func(k repodata.Kind) (io.ReadCloser, string, error) {
		d, ok := md.Find(k.Type())
		if !ok {
			t.Fatalf("repomd.xml names no %s", k.Type())
		}
		for _, f := range g.Files {
			if f.Path == d.Location {
				return io.NopCloser(bytes.NewReader(f.Body)), d.Location, nil
			}
		}
		t.Fatalf("the generation holds no %s", d.Location)
		return nil, "", nil
	}
}
