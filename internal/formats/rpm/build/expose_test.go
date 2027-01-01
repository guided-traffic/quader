package build_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest/rpmtree"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_RPM_029_AnEndpointsGenerationListsWhatItExposes: Expose cuts a published generation of three packages to the ones the view keeps
// (R-RPM-029, Q-RPM-93): its primary, filelists and other name the kept packages, every element as published, and none of the hidden
// one; ExposedRepoMD names the three files by digest, size and the revision given, and no attached document; the same generation and
// view give the same files, and a view that keeps nothing gives three files of no package. Microseconds; three packages of a few hundred
// bytes.
func TestR_RPM_029_AnEndpointsGenerationListsWhatItExposes(t *testing.T) {
	published, err := rpmtree.Render(exposeFrames(t,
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
	files, err := build.Expose(t.Context(), sourceOf(t, published), below2)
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
	again, err := build.Expose(t.Context(), sourceOf(t, published), below2)
	if err != nil {
		t.Fatal(err)
	}
	for i := range files {
		if again[i].Path != files[i].Path || !bytes.Equal(again[i].Body, files[i].Body) {
			t.Fatalf("the same generation and view name other files: %s and %s", files[i].Path, again[i].Path)
		}
	}
	none, err := build.Expose(t.Context(), sourceOf(t, published), func(repodata.PackageRow) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	if text := unzstd(t, none[0].Body); !strings.Contains(text, `packages="0"`) || strings.Contains(text, "<package") {
		t.Fatalf("a view that keeps nothing: %s", text)
	}
}

// TestR_RPM_029_MetadataAVirtualPublishedReadBack: a package with the longest values a virtual repository lists, an architecture of 64
// bytes at a location that has 1,024 with its member path (Q-RPM-209), reads through the bounds a member's primary is held to; moved to its
// member path, as a virtual repository publishes it, Expose still reads and lists it. One package of 2 KB, microseconds.
func TestR_RPM_029_MetadataAVirtualPublishedReadBack(t *testing.T) {
	data := rpmtest.Build(rpmtest.Spec{Name: "a", Version: "1", Release: "1", Arch: strings.Repeat("a", repodata.MaxArchBytes), Summary: "s"})
	p, err := rpmfile.Read(t.Context(), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	e, err := repodata.Render(p, repodata.Facts{
		PkgID: hex.EncodeToString(sum[:]), Size: int64(len(data)), FileTime: 1, Href: strings.Repeat("b", repodata.MaxLocationBytes-repodata.MemberPathBytes-len(".rpm")) + ".rpm",
	})
	if err != nil {
		t.Fatal(err)
	}
	local, err := rpmtree.Render([]build.Frames{e.Frames}, nil, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	var primary []byte
	body, location, err := sourceOf(t, local)(repodata.Primary)
	if err != nil {
		t.Fatal(err)
	}
	r, err := repodata.Decompress(t.Context(), body, location, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := repodata.ReadPrimary(r, repodata.DefaultLimits(), nil, func(p repodata.PackageRow) error {
		primary = append(repodata.Relocate(p.Raw, p.LocationSpan, "members/"+membertag.Of(2)+"/"+p.Location), '\n')
		return nil
	}); err != nil || n != 1 {
		t.Fatalf("a member with the longest values: %d packages, %v", n, err)
	}
	virtual, err := rpmtree.Render([]build.Frames{{Primary: repodata.Frame(primary), Filelists: e.Filelists, Other: e.Other}}, nil, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	files, err := build.Expose(t.Context(), sourceOf(t, virtual), func(p repodata.PackageRow) bool {
		return len(p.Location) == repodata.MaxLocationBytes
	})
	if err != nil {
		t.Fatal(err)
	}
	if text := unzstd(t, files[0].Body); !strings.Contains(text, `packages="1"`) {
		t.Errorf("the cut of the virtual's metadata does not list the package: %s", text)
	}
}

// TestR_RPM_029_AMembersLargestElementIsStillCut (Q-RPM-2900): an element of a remote member that takes the whole bound of its reader
// grows where a virtual repository writes its location anew, by the member path and by the escapes the upstream did not need; Expose
// still reads and lists it. The bound is lowered to 4 KiB, one package. Microseconds.
func TestR_RPM_029_AMembersLargestElementIsStillCut(t *testing.T) {
	lim := repodata.DefaultLimits()
	lim.ElementBytes = 4 << 10
	id := strings.Repeat("0", 64)
	element := `<package type="rpm"><name>a</name><arch>noarch</arch><version epoch="0" ver="1" rel="1"/><checksum type="sha256" pkgid="YES">` +
		id + `</checksum><location href='` + strings.Repeat(`"`, repodata.MaxLocationBytes-repodata.MemberPathBytes) + `'/><description></description></package>`
	element = strings.Replace(element, "<description>", "<description>"+strings.Repeat("a", lim.ElementBytes-len(element)), 1)
	var primary []byte
	n, err := repodata.ReadPrimary(strings.NewReader(string(repodata.Primary.Head(1))+element+string(repodata.Primary.Tail())), lim, nil, func(p repodata.PackageRow) error {
		primary = append(repodata.Relocate(p.Raw, p.LocationSpan, "members/"+membertag.Of(2)+"/"+p.Location), '\n')
		return nil
	})
	if err != nil || n != 1 {
		t.Fatalf("a member's element of the whole bound: %d packages, %v", n, err)
	}
	other := repodata.Frame([]byte(`<package pkgid="` + id + `"/>`))
	virtual, err := rpmtree.Render([]build.Frames{{Primary: repodata.Frame(primary), Filelists: other, Other: other}}, nil, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	files, err := build.ExposeWithin(t.Context(), sourceOf(t, virtual), func(repodata.PackageRow) bool { return true }, lim)
	if err != nil {
		t.Fatal(err)
	}
	if text := unzstd(t, files[0].Body); !strings.Contains(text, `packages="1"`) {
		t.Error("the cut of the virtual's metadata does not list the package")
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
		out = append(out, e.Frames)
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

// TestR_ARCH_028_AListIsCutAsLongAsItsRequestLasts: the cut of a request that ended does not read the published list to its end.
func TestR_ARCH_028_AListIsCutAsLongAsItsRequestLasts(t *testing.T) {
	entry := `<package type="rpm"><name>a</name><arch>noarch</arch><version epoch="0" ver="1" rel="1"/><checksum type="sha256" pkgid="YES">` +
		strings.Repeat("a", 64) + `</checksum><size package="1"/><location href="a.rpm"/></package>`
	broken := `<metadata xmlns="http://linux.duke.edu/metadata/common" packages="1">` + strings.Repeat(entry, 2000) + "<package"
	open := func(repodata.Kind) (io.ReadCloser, string, error) {
		return io.NopCloser(strings.NewReader(broken)), "primary.xml", nil
	}
	for _, ends := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		_, err := build.Expose(ctx, open, func(repodata.PackageRow) bool {
			if ends {
				cancel()
			}
			return true
		})
		cancel()
		if err == nil || errors.Is(err, context.Canceled) != ends {
			t.Errorf("a request that ends %v: %v", ends, err)
		}
	}
}
